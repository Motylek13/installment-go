package main

import (
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"
)

const (
	clientScopePrivate       = "private"
	clientScopeGlobalPending = "global_pending"
	clientScopeGlobal        = "global"
)

// SellerClientLink — связь продавца с клиентом (личная база / заявка в общую).
type SellerClientLink struct {
	ID        string    `json:"id"`
	SellerID  string    `json:"seller_id"`
	ClientID  string    `json:"client_id"`
	Scope     string    `json:"scope"`
	Notes     string    `json:"notes,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// GlobalClientVerification — проверка клиента перед попаданием в общую базу.
type GlobalClientVerification struct {
	ClientID    string     `json:"client_id"`
	Status      string     `json:"status"` // pending, verified, rejected
	SubmittedBy string     `json:"submitted_by"`
	SubmittedAt time.Time  `json:"submitted_at"`
	ReviewedBy  string     `json:"reviewed_by,omitempty"`
	ReviewedAt  *time.Time `json:"reviewed_at,omitempty"`
	ReviewNote  string     `json:"review_note,omitempty"`
}

func (s *Store) ensureClientScopeMaps() {
	if s.SellerClientLinks == nil {
		s.SellerClientLinks = map[string]*SellerClientLink{}
	}
	if s.GlobalClientVerifications == nil {
		s.GlobalClientVerifications = map[string]*GlobalClientVerification{}
	}
}

func (s *Store) sellerClientLinkLocked(sellerID, clientID string) *SellerClientLink {
	for _, link := range s.SellerClientLinks {
		if link.SellerID == sellerID && link.ClientID == clientID {
			return link
		}
	}
	return nil
}

func (s *Store) attachSellerClientLocked(sellerID, clientID, scope, notes string) *SellerClientLink {
	s.ensureClientScopeMaps()
	now := time.Now().UTC()
	link := s.sellerClientLinkLocked(sellerID, clientID)
	if link == nil {
		link = &SellerClientLink{
			ID:        newID(),
			SellerID:  sellerID,
			ClientID:  clientID,
			Scope:     scope,
			Notes:     strings.TrimSpace(notes),
			CreatedAt: now,
			UpdatedAt: now,
		}
		s.SellerClientLinks[link.ID] = link
	} else {
		link.Scope = scope
		if strings.TrimSpace(notes) != "" {
			link.Notes = strings.TrimSpace(notes)
		}
		link.UpdatedAt = now
	}
	return link
}

func (s *Store) globalVerificationLocked(clientID string) *GlobalClientVerification {
	return s.GlobalClientVerifications[clientID]
}

func (s *Store) isClientGloballyVerifiedLocked(clientID string) bool {
	v := s.globalVerificationLocked(clientID)
	return v != nil && v.Status == "verified"
}

func (s *Store) submitClientToGlobalPoolLocked(clientID, sellerID string) {
	s.ensureClientScopeMaps()
	if s.isClientGloballyVerifiedLocked(clientID) {
		return
	}
	if v := s.globalVerificationLocked(clientID); v != nil {
		if v.Status == "pending" {
			return
		}
	}
	now := time.Now().UTC()
	s.GlobalClientVerifications[clientID] = &GlobalClientVerification{
		ClientID:    clientID,
		Status:      "pending",
		SubmittedBy: sellerID,
		SubmittedAt: now,
	}
}

func normalizeClientScope(scope string) string {
	switch strings.TrimSpace(strings.ToLower(scope)) {
	case clientScopePrivate:
		return clientScopePrivate
	case clientScopeGlobal, "global_verified":
		return clientScopeGlobal
	default:
		return clientScopeGlobalPending
	}
}

func (s *Store) registerSellerClientLocked(client *User, seller *User, scope, notes string) (*SellerClientLink, error) {
	if client == nil || seller == nil || client.Role != "buyer" {
		return nil, errors.New("invalid client or seller")
	}
	scope = normalizeClientScope(scope)
	link := s.attachSellerClientLocked(seller.ID, client.ID, scope, notes)
	if scope == clientScopeGlobalPending {
		s.submitClientToGlobalPoolLocked(client.ID, seller.ID)
		link.Scope = clientScopeGlobalPending
	} else if scope == clientScopeGlobal || s.isClientGloballyVerifiedLocked(client.ID) {
		if s.isClientGloballyVerifiedLocked(client.ID) {
			link.Scope = clientScopeGlobal
		}
	}
	return link, nil
}

func (s *Store) verifyGlobalClientLocked(clientID, reviewerID, note string, approve bool) error {
	s.ensureClientScopeMaps()
	v := s.globalVerificationLocked(clientID)
	if v == nil || v.Status != "pending" {
		return errors.New("заявка на проверку не найдена")
	}
	now := time.Now().UTC()
	v.ReviewedBy = reviewerID
	v.ReviewedAt = &now
	v.ReviewNote = strings.TrimSpace(note)
	if approve {
		v.Status = "verified"
		for _, link := range s.SellerClientLinks {
			if link.ClientID == clientID && link.Scope == clientScopeGlobalPending {
				link.Scope = clientScopeGlobal
				link.UpdatedAt = now
			}
		}
	} else {
		v.Status = "rejected"
		for _, link := range s.SellerClientLinks {
			if link.ClientID == clientID {
				link.Scope = clientScopePrivate
				link.UpdatedAt = now
			}
		}
	}
	return nil
}

func (s *Store) approveGlobalClientLocked(clientID, reviewerID, note, mergeIntoID, preferDataFrom string) error {
	s.ensureClientScopeMaps()
	v := s.globalVerificationLocked(clientID)
	if v == nil || v.Status != "pending" {
		return errors.New("заявка на проверку не найдена")
	}
	if s.Users[clientID] == nil {
		return errors.New("клиент не найден")
	}
	submittedBy := v.SubmittedBy
	targetID := clientID
	if strings.TrimSpace(mergeIntoID) != "" && mergeIntoID != clientID {
		existing := s.Users[mergeIntoID]
		if existing == nil || existing.Role != "buyer" {
			return errors.New("клиент для объединения не найден")
		}
		if err := s.mergeClientRecordsLocked(clientID, mergeIntoID, preferDataFrom); err != nil {
			return err
		}
		targetID = mergeIntoID
	}
	v = s.globalVerificationLocked(targetID)
	if v == nil {
		s.submitClientToGlobalPoolLocked(targetID, submittedBy)
	}
	return s.verifyGlobalClientLocked(targetID, reviewerID, note, true)
}

func (s *Store) sellerClientScopeLabelLocked(sellerID, clientID string) string {
	if link := s.sellerClientLinkLocked(sellerID, clientID); link != nil {
		return link.Scope
	}
	if s.isClientGloballyVerifiedLocked(clientID) {
		return clientScopeGlobal
	}
	return ""
}

func (s *Store) sellerCanAccessClientLocked(seller *User, clientID string) bool {
	if isAdmin(seller) {
		return true
	}
	if s.sellerHasClientLocked(seller, clientID) {
		return true
	}
	if link := s.sellerClientLinkLocked(seller.ID, clientID); link != nil {
		return true
	}
	return false
}

func (s *Store) clientScopeForListLocked(client *User, sellerID string) string {
	if link := s.sellerClientLinkLocked(sellerID, client.ID); link != nil {
		return link.Scope
	}
	if s.isClientGloballyVerifiedLocked(client.ID) {
		return clientScopeGlobal
	}
	return clientScopePrivate
}

func (s *Store) clientsRelatedToSellerLocked(user *User) []*User {
	ids := s.sellerClientIDsLocked(user)
	for _, link := range s.SellerClientLinks {
		if link.SellerID != user.ID {
			continue
		}
		ids[link.ClientID] = true
	}
	clients := make([]*User, 0, len(ids))
	for id := range ids {
		if client := s.Users[id]; client != nil && client.Role == "buyer" && s.visibleClientLocked(user, client) {
			clients = append(clients, client)
		}
	}
	sort.Slice(clients, func(i, j int) bool {
		left := clients[i].LastName + clients[i].FirstName
		right := clients[j].LastName + clients[j].FirstName
		if left == right {
			return clients[i].CreatedAt.Before(clients[j].CreatedAt)
		}
		return left < right
	})
	return clients
}

func (s *Store) searchClientsGloballyLocked(viewer *User, query string, limit int) []*User {
	if limit <= 0 {
		limit = 20
	}
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return nil
	}
	results := make([]*User, 0, limit)
	for _, client := range s.Users {
		if client.Role != "buyer" || !s.visibleClientLocked(viewer, client) {
			continue
		}
		if !s.isClientGloballyVerifiedLocked(client.ID) {
			continue
		}
		if clientMatchesQuery(client, query) {
			results = append(results, publicClient(client))
		}
	}
	sort.Slice(results, func(i, j int) bool {
		left := results[i].LastName + results[i].FirstName
		right := results[j].LastName + results[j].FirstName
		return left < right
	})
	if len(results) > limit {
		results = results[:limit]
	}
	return results
}

func (s *Store) reconcileClientScopeLocked() int {
	s.ensureClientScopeMaps()
	fixed := 0
	for _, contract := range s.Contracts {
		merchant := s.Merchants[contract.MerchantID]
		if merchant == nil || contract.ClientID == "" {
			continue
		}
		if s.sellerClientLinkLocked(merchant.UserID, contract.ClientID) == nil {
			scope := clientScopeGlobal
			if !s.isClientGloballyVerifiedLocked(contract.ClientID) {
				scope = clientScopeGlobalPending
				s.submitClientToGlobalPoolLocked(contract.ClientID, merchant.UserID)
				if strings.Contains(contract.Notes, "Импорт Excel «Расул»") {
					v := s.globalVerificationLocked(contract.ClientID)
					if v != nil && v.Status == "pending" {
						v.Status = "verified"
						now := time.Now().UTC()
						v.ReviewedAt = &now
						v.ReviewedBy = "system"
						scope = clientScopeGlobal
					}
				}
			}
			s.attachSellerClientLocked(merchant.UserID, contract.ClientID, scope, "")
			fixed++
		}
	}
	for clientID := range s.GlobalClientVerifications {
		if s.isClientGloballyVerifiedLocked(clientID) {
			for _, link := range s.SellerClientLinks {
				if link.ClientID == clientID && link.Scope == clientScopeGlobalPending {
					link.Scope = clientScopeGlobal
					fixed++
				}
			}
		}
	}
	return fixed
}

// clientListItem — клиент в списке продавца с метаданными связи.
type clientListItem struct {
	User         *User  `json:"user"`
	Scope        string `json:"scope"`
	SellerNotes  string `json:"seller_notes,omitempty"`
	GlobalStatus string `json:"global_status,omitempty"`
}

type clientPageResult struct {
	Items []clientListItem `json:"items"`
	Total int              `json:"total"`
	Page  int              `json:"page"`
	Limit int              `json:"limit"`
}

func (s *Store) recentClientsListForSellerLocked(user *User, limit int) []clientListItem {
	all := s.clientsListForSellerLocked(user)
	sort.Slice(all, func(i, j int) bool {
		if all[i].User == nil || all[j].User == nil {
			return false
		}
		return all[i].User.CreatedAt.After(all[j].User.CreatedAt)
	})
	if limit > 0 && len(all) > limit {
		all = all[:limit]
	}
	return all
}

func (s *Store) listClientsPaginatedLocked(user *User, since time.Time, page, limit int) clientPageResult {
	all := s.clientsListForSellerLocked(user)
	if !since.IsZero() {
		filtered := make([]clientListItem, 0, len(all))
		for _, item := range all {
			if item.User != nil && item.User.UpdatedAt.After(since) {
				filtered = append(filtered, item)
			}
		}
		all = filtered
	}
	total := len(all)
	offset := (page - 1) * limit
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	return clientPageResult{
		Items: all[offset:end],
		Total: total,
		Page:  page,
		Limit: limit,
	}
}

func (s *Store) clientsListForSellerLocked(user *User) []clientListItem {
	clients := s.clientsRelatedToSellerLocked(user)
	out := make([]clientListItem, 0, len(clients))
	for _, client := range clients {
		link := s.sellerClientLinkLocked(user.ID, client.ID)
		item := clientListItem{User: publicClient(client), Scope: s.clientScopeForListLocked(client, user.ID)}
		if link != nil {
			item.SellerNotes = link.Notes
		}
		if v := s.globalVerificationLocked(client.ID); v != nil {
			item.GlobalStatus = v.Status
		}
		out = append(out, item)
	}
	return out
}

func (a *App) handleAdminGlobalClients(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if !isAdmin(user) {
		writeError(w, http.StatusForbidden, "admin only")
		return
	}
	if len(parts) == 5 && parts[2] == "global-clients" && parts[4] == "similar" && r.Method == http.MethodGet {
		clientID := parts[3]
		a.store.mu.RLock()
		defer a.store.mu.RUnlock()
		client := a.store.Users[clientID]
		if client == nil || client.Role != "buyer" {
			writeError(w, http.StatusNotFound, "client not found")
			return
		}
		writeJSON(w, http.StatusOK, a.store.findSimilarClientsLocked(client, ""))
		return
	}
	if len(parts) == 3 && parts[2] == "global-clients" && r.Method == http.MethodGet {
		status := strings.TrimSpace(r.URL.Query().Get("status"))
		if status == "" {
			status = "pending"
		}
		a.store.mu.RLock()
		defer a.store.mu.RUnlock()
		type row struct {
			Verification    *GlobalClientVerification `json:"verification"`
			Client          *User                     `json:"client"`
			SimilarClients  []SimilarClientHit        `json:"similar_clients,omitempty"`
		}
		items := make([]row, 0)
		for clientID, v := range a.store.GlobalClientVerifications {
			if v.Status != status {
				continue
			}
			// Не показывать заявки тестовых пользователей — ни по отправителю, ни по клиенту.
			if v.SubmittedBy == demoSellerID {
				continue
			}
			if submitter := a.store.Users[v.SubmittedBy]; submitter != nil && a.store.isTestUserLocked(submitter) {
				continue
			}
			client := a.store.Users[clientID]
			if client == nil {
				continue
			}
			if a.store.isTestUserLocked(client) {
				continue
			}
			similar := a.store.findSimilarClientsLocked(client, clientID)
			items = append(items, row{Verification: v, Client: publicUser(client), SimilarClients: similar})
		}
		sort.Slice(items, func(i, j int) bool {
			return items[i].Verification.SubmittedAt.After(items[j].Verification.SubmittedAt)
		})
		writeJSON(w, http.StatusOK, items)
		return
	}
	if len(parts) == 4 && r.Method == http.MethodPost {
		clientID := parts[3]
		action := strings.TrimSpace(r.URL.Query().Get("action"))
		if action == "" {
			action = "approve"
		}
		var body struct {
			Note              string `json:"note"`
			MergeIntoClientID string `json:"merge_into_client_id"`
			PreferDataFrom    string `json:"prefer_data_from"` // application | existing
		}
		if r.ContentLength > 0 {
			if !decode(w, r, &body) {
				return
			}
		}
		prefer := strings.TrimSpace(strings.ToLower(body.PreferDataFrom))
		if prefer != "existing" {
			prefer = "application"
		}
		a.store.mu.Lock()
		defer a.store.mu.Unlock()
		var err error
		if action == "approve" {
			err = a.store.approveGlobalClientLocked(clientID, user.ID, body.Note, body.MergeIntoClientID, prefer)
		} else {
			err = a.store.verifyGlobalClientLocked(clientID, user.ID, body.Note, false)
		}
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		targetID := clientID
		if action == "approve" && strings.TrimSpace(body.MergeIntoClientID) != "" {
			targetID = body.MergeIntoClientID
		}
		if err := a.store.saveLocked(); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		resp := map[string]any{"verification": a.store.globalVerificationLocked(targetID), "client_id": targetID}
		if c := a.store.Users[targetID]; c != nil {
			resp["client"] = publicUser(c)
		}
		writeJSON(w, http.StatusOK, resp)
		return
	}
	writeError(w, http.StatusNotFound, "not found")
}
