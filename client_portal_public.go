package main

import (
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"
)

// ClientPortalShare — постоянная ссылка для просмотра рассрочек у продавца без регистрации.
type ClientPortalShare struct {
	ID         string    `json:"id"`
	ClientID   string    `json:"client_id"`
	MerchantID string    `json:"merchant_id"`
	SellerID   string    `json:"seller_id"`
	Active     bool      `json:"active"`
	CreatedAt  time.Time `json:"created_at"`
}

// SellerReview — отзыв покупателя о продавце (только в ЛК после регистрации).
type SellerReview struct {
	ID         string    `json:"id"`
	ClientID   string    `json:"client_id"`
	MerchantID string    `json:"merchant_id"`
	SellerID   string    `json:"seller_id"`
	Rating     int       `json:"rating"`
	Text       string    `json:"text"`
	CreatedAt  time.Time `json:"created_at"`
}

func (s *Store) ensurePortalMaps() {
	if s.ClientPortalShares == nil {
		s.ClientPortalShares = map[string]*ClientPortalShare{}
	}
	if s.SellerReviews == nil {
		s.SellerReviews = map[string]*SellerReview{}
	}
}

func (s *Store) portalShareForSellerClientLocked(sellerID, clientID string) *ClientPortalShare {
	for _, share := range s.ClientPortalShares {
		if share.SellerID == sellerID && share.ClientID == clientID && share.Active {
			return share
		}
	}
	return nil
}

func (s *Store) getOrCreatePortalShareLocked(sellerID, clientID, merchantID string) *ClientPortalShare {
	s.ensurePortalMaps()
	if existing := s.portalShareForSellerClientLocked(sellerID, clientID); existing != nil {
		return existing
	}
	share := &ClientPortalShare{
		ID:         newID(),
		ClientID:   clientID,
		MerchantID: merchantID,
		SellerID:   sellerID,
		Active:     true,
		CreatedAt:  time.Now().UTC(),
	}
	s.ClientPortalShares[share.ID] = share
	return share
}

func (s *Store) contractsForMerchantClientLocked(merchantID, clientID string) []*Contract {
	out := make([]*Contract, 0)
	for _, contract := range s.Contracts {
		if contract.MerchantID == merchantID && contract.ClientID == clientID {
			out = append(out, contract)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	return out
}

func (s *Store) buildPublicInstallmentViewLocked(share *ClientPortalShare) (map[string]any, error) {
	if share == nil || !share.Active {
		return nil, errors.New("link not found")
	}
	client := s.Users[share.ClientID]
	merchant := s.Merchants[share.MerchantID]
	if client == nil || merchant == nil {
		return nil, errors.New("link not found")
	}
	for contractID := range s.Contracts {
		c := s.Contracts[contractID]
		if c.MerchantID == share.MerchantID && c.ClientID == share.ClientID {
			s.refreshOverdueLocked(contractID)
		}
	}
	contracts := make([]map[string]any, 0)
	var totalRemaining, totalPaid Money
	for _, contract := range s.contractsForMerchantClientLocked(share.MerchantID, share.ClientID) {
		product := s.Products[contract.ProductID]
		totalRemaining += contract.Remaining
		totalPaid += contract.TotalPaid
		contracts = append(contracts, map[string]any{
			"contract": contract,
			"product":  product,
			"schedule": s.scheduleByContractLocked(contract.ID),
		})
	}
	return map[string]any{
		"merchant":          merchantPublic(merchant),
		"client_first_name": client.FirstName,
		"client_last_name":  client.LastName,
		"contracts":         contracts,
		"summary": map[string]any{
			"contracts_count":  len(contracts),
			"total_remaining": totalRemaining,
			"total_paid":        totalPaid,
			"currency":          "RUB",
		},
		"register_hint": "Чтобы видеть рассрочки у всех продавцов и оставлять отзывы — зарегистрируйтесь в личном кабинете.",
	}, nil
}

func (a *App) handlePublic(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) < 3 {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	switch parts[2] {
	case "installments":
		if len(parts) != 4 || r.Method != http.MethodGet {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		token := strings.TrimSpace(parts[3])
		a.store.mu.Lock()
		defer a.store.mu.Unlock()
		share := a.store.ClientPortalShares[token]
		payload, err := a.store.buildPublicInstallmentViewLocked(share)
		if err != nil {
			writeError(w, http.StatusNotFound, err.Error())
			return
		}
		_ = a.store.saveLocked()
		writeJSON(w, http.StatusOK, payload)
	default:
		writeError(w, http.StatusNotFound, "not found")
	}
}

func (a *App) handleClientPortalShare(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if len(parts) != 4 || parts[3] != "share-link" || r.Method != http.MethodPost {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	clientID := parts[2]
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	client := a.store.Users[clientID]
	if client == nil || client.Role != "buyer" {
		writeError(w, http.StatusNotFound, "client not found")
		return
	}
	if !a.store.sellerCanAccessClientLocked(user, clientID) {
		writeError(w, http.StatusForbidden, "forbidden")
		return
	}
	merchant := a.store.merchantForUserLocked(user.ID)
	if merchant == nil {
		writeError(w, http.StatusBadRequest, "merchant not found")
		return
	}
	share := a.store.getOrCreatePortalShareLocked(user.ID, clientID, merchant.ID)
	if err := a.store.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	base := strings.TrimRight(appBaseURL(), "/")
	writeJSON(w, http.StatusOK, map[string]any{
		"token": share.ID,
		"url":   base + "/#/public/" + share.ID,
	})
}

func (a *App) handleClientSellerReviews(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if user.Role != "buyer" {
		writeError(w, http.StatusForbidden, "buyer only")
		return
	}
	if len(parts) == 3 && parts[2] == "seller-reviews" && r.Method == http.MethodGet {
		a.store.mu.RLock()
		defer a.store.mu.RUnlock()
		reviews := make([]*SellerReview, 0)
		for _, review := range a.store.SellerReviews {
			if review.ClientID == user.ID {
				reviews = append(reviews, review)
			}
		}
		sort.Slice(reviews, func(i, j int) bool { return reviews[i].CreatedAt.After(reviews[j].CreatedAt) })
		writeJSON(w, http.StatusOK, reviews)
		return
	}
	if len(parts) == 3 && parts[2] == "seller-reviews" && r.Method == http.MethodPost {
		var req struct {
			MerchantID string `json:"merchant_id"`
			Rating     int    `json:"rating"`
			Text       string `json:"text"`
		}
		if !decode(w, r, &req) {
			return
		}
		if req.Rating < 0 || req.Rating > 5 {
			writeError(w, http.StatusBadRequest, "rating must be between 0 and 5")
			return
		}
		a.store.mu.Lock()
		defer a.store.mu.Unlock()
		merchant := a.store.Merchants[req.MerchantID]
		if merchant == nil {
			writeError(w, http.StatusBadRequest, "merchant not found")
			return
		}
		hasContract := false
		for _, contract := range a.store.Contracts {
			if contract.ClientID == user.ID && contract.MerchantID == req.MerchantID {
				hasContract = true
				break
			}
		}
		if !hasContract {
			writeError(w, http.StatusForbidden, "no installment with this seller")
			return
		}
		for _, review := range a.store.SellerReviews {
			if review.ClientID == user.ID && review.MerchantID == req.MerchantID {
				writeError(w, http.StatusConflict, "review already exists for this seller")
				return
			}
		}
		review := &SellerReview{
			ID:         newID(),
			ClientID:   user.ID,
			MerchantID: req.MerchantID,
			SellerID:   merchant.UserID,
			Rating:     req.Rating,
			Text:       strings.TrimSpace(req.Text),
			CreatedAt:  time.Now().UTC(),
		}
		a.store.SellerReviews[review.ID] = review
		if err := a.store.saveLocked(); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, review)
		return
	}
	writeError(w, http.StatusNotFound, "not found")
}

func (s *Store) reviewsForClientVisibleLocked(viewer *User, clientID string) []*ClientReview {
	reviews := s.reviewsForClientLocked(viewer, clientID)
	if s.isClientGloballyVerifiedLocked(clientID) || isAdmin(viewer) {
		return reviews
	}
	filtered := make([]*ClientReview, 0)
	for _, review := range reviews {
		if review.SellerID == viewer.ID {
			filtered = append(filtered, review)
		}
	}
	return filtered
}
