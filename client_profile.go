package main

import (
	"errors"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"
)

const maxClientPhones = 5

// ClientDataChange — правки паспорта, прописки и телефонов до проверки командой.
type ClientDataChange struct {
	ID                  string     `json:"id"`
	ClientID            string     `json:"client_id"`
	RequestedBy         string     `json:"requested_by"`
	MerchantID          string     `json:"merchant_id,omitempty"`
	Status              string     `json:"status"` // pending, approved, rejected, applied
	Phones              []string   `json:"phones,omitempty"`
	Passport            string     `json:"passport,omitempty"`
	PassportIssuedBy    string     `json:"passport_issued_by,omitempty"`
	PassportIssueDate   string     `json:"passport_issue_date,omitempty"`
	RegistrationAddress string     `json:"registration_address,omitempty"`
	ReviewedBy          string     `json:"reviewed_by,omitempty"`
	ReviewNote          string     `json:"review_note,omitempty"`
	ReviewedAt          *time.Time `json:"reviewed_at,omitempty"`
	AppliedAt           *time.Time `json:"applied_at,omitempty"`
	CreatedAt           time.Time  `json:"created_at"`
	UpdatedAt           time.Time  `json:"updated_at"`
}

type ClientProfile struct {
	User          *User             `json:"user"`
	Phones        []string          `json:"phones"`
	Scope         string            `json:"scope,omitempty"`
	SellerNotes   string            `json:"seller_notes,omitempty"`
	GlobalStatus  string            `json:"global_status,omitempty"`
	ShareURL      string            `json:"share_url,omitempty"`
	PendingChange *ClientDataChange `json:"pending_change,omitempty"`
	Reviews       []*ClientReview   `json:"reviews"`
	AvgRating     float64           `json:"avg_rating"`
	ReviewCount   int               `json:"review_count"`
	CanEdit       bool              `json:"can_edit"`
}

func clientDataReviewHours() time.Duration {
	hours := 24
	if raw := strings.TrimSpace(getenv("CLIENT_DATA_REVIEW_HOURS", "24")); raw != "" {
		if v, err := strconv.Atoi(raw); err == nil && v > 0 {
			hours = v
		}
	}
	return time.Duration(hours) * time.Hour
}

func normalizeClientPhones(phones []string, legacy string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, maxClientPhones)
	for _, raw := range phones {
		p := normalizePhone(strings.TrimSpace(raw))
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		out = append(out, p)
		if len(out) >= maxClientPhones {
			return out
		}
	}
	if len(out) == 0 {
		if p := normalizePhone(legacy); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func clientPhoneMatches(client *User, phone string) bool {
	phone = normalizePhone(phone)
	if phone == "" || client == nil {
		return false
	}
	for _, p := range normalizeClientPhones(client.Phones, client.Phone) {
		if p == phone {
			return true
		}
	}
	return false
}

func phonesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func (s *Store) clientPhonesLocked(client *User) []string {
	if client == nil {
		return nil
	}
	phones := normalizeClientPhones(client.Phones, client.Phone)
	if len(phones) > 0 && (client.Phone == "" || normalizePhone(client.Phone) != phones[0]) {
		client.Phone = phones[0]
		client.Phones = phones
	}
	return phones
}

func (s *Store) syncClientPhonesLocked(client *User, phones []string) error {
	normalized := normalizeClientPhones(phones, "")
	if len(normalized) > maxClientPhones {
		return errors.New("не более 5 номеров телефона")
	}
	client.Phones = normalized
	if len(normalized) > 0 {
		client.Phone = normalized[0]
	} else {
		client.Phone = ""
	}
	return nil
}

func clientSensitiveInputFromUser(client *User, phones []string) ClientInput {
	if client == nil {
		return ClientInput{}
	}
	return ClientInput{
		Phone:               client.Phone,
		Phones:              phones,
		Passport:            client.Passport,
		PassportIssuedBy:    client.PassportIssuedBy,
		PassportIssueDate:   client.PassportIssueDate,
		RegistrationAddress: client.RegistrationAddress,
	}
}

func clientSensitiveEqual(a, b ClientInput) bool {
	return phonesEqual(
		normalizeClientPhones(a.Phones, a.Phone),
		normalizeClientPhones(b.Phones, b.Phone),
	) &&
		strings.TrimSpace(a.Passport) == strings.TrimSpace(b.Passport) &&
		strings.TrimSpace(a.PassportIssuedBy) == strings.TrimSpace(b.PassportIssuedBy) &&
		strings.TrimSpace(a.PassportIssueDate) == strings.TrimSpace(b.PassportIssueDate) &&
		strings.TrimSpace(a.RegistrationAddress) == strings.TrimSpace(b.RegistrationAddress)
}

func (s *Store) pendingClientChangeLocked(clientID string) *ClientDataChange {
	for _, change := range s.ClientDataChanges {
		if change.ClientID == clientID && change.Status == "pending" {
			return change
		}
	}
	return nil
}

func (s *Store) submitClientDataChangeLocked(client *User, req ClientInput, requester *User, merchantID string) (*ClientDataChange, error) {
	current := clientSensitiveInputFromUser(client, s.clientPhonesLocked(client))
	proposed := ClientInput{
		Phone:               req.Phone,
		Phones:              req.Phones,
		Passport:            req.Passport,
		PassportIssuedBy:    req.PassportIssuedBy,
		PassportIssueDate:   req.PassportIssueDate,
		RegistrationAddress: req.RegistrationAddress,
	}
	if clientSensitiveEqual(current, proposed) {
		return nil, nil
	}
	phones := normalizeClientPhones(req.Phones, req.Phone)
	if len(phones) > maxClientPhones {
		return nil, errors.New("не более 5 номеров телефона")
	}
	now := time.Now().UTC()
	change := s.pendingClientChangeLocked(client.ID)
	if change == nil {
		change = &ClientDataChange{
			ID:          newID(),
			ClientID:    client.ID,
			RequestedBy: requester.ID,
			MerchantID:  merchantID,
			Status:      "pending",
			CreatedAt:   now,
		}
		s.ClientDataChanges[change.ID] = change
	}
	change.Phones = phones
	change.Passport = strings.TrimSpace(req.Passport)
	change.PassportIssuedBy = strings.TrimSpace(req.PassportIssuedBy)
	change.PassportIssueDate = strings.TrimSpace(req.PassportIssueDate)
	change.RegistrationAddress = strings.TrimSpace(req.RegistrationAddress)
	change.Status = "pending"
	change.ReviewedBy = ""
	change.ReviewNote = ""
	change.ReviewedAt = nil
	change.AppliedAt = nil
	change.UpdatedAt = now
	return change, nil
}

func (s *Store) applyClientDataChangeLocked(change *ClientDataChange, reviewerID string) error {
	if change == nil || change.Status != "pending" {
		return errors.New("заявка недоступна для подтверждения")
	}
	client := s.Users[change.ClientID]
	if client == nil || client.Role != "buyer" {
		return errors.New("client not found")
	}
	if err := s.syncClientPhonesLocked(client, change.Phones); err != nil {
		return err
	}
	client.Passport = change.Passport
	client.PassportIssuedBy = change.PassportIssuedBy
	client.PassportIssueDate = change.PassportIssueDate
	client.RegistrationAddress = change.RegistrationAddress
	client.UpdatedAt = time.Now().UTC()
	now := time.Now().UTC()
	change.Status = "applied"
	change.ReviewedBy = reviewerID
	change.ReviewedAt = &now
	change.AppliedAt = &now
	change.UpdatedAt = now
	return nil
}

func (s *Store) rejectClientDataChangeLocked(change *ClientDataChange, reviewerID, note string) {
	now := time.Now().UTC()
	change.Status = "rejected"
	change.ReviewedBy = reviewerID
	change.ReviewNote = strings.TrimSpace(note)
	change.ReviewedAt = &now
	change.UpdatedAt = now
}

func applyClientInputImmediate(client *User, input ClientInput) {
	if strings.TrimSpace(input.Email) != "" {
		email := strings.ToLower(strings.TrimSpace(input.Email))
		if isValidEmail(email) {
			client.Email = email
		}
	}
	if strings.TrimSpace(input.FirstName) != "" {
		client.FirstName = strings.TrimSpace(input.FirstName)
	}
	if strings.TrimSpace(input.LastName) != "" {
		client.LastName = strings.TrimSpace(input.LastName)
	}
	client.Address = strings.TrimSpace(input.Address)
	client.BirthDate = strings.TrimSpace(input.BirthDate)
	client.Notes = strings.TrimSpace(input.Notes)
	client.UpdatedAt = time.Now().UTC()
}

func (s *Store) updateClientLocked(client *User, input ClientInput, viewer *User, merchantID string) (*ClientDataChange, error) {
	if err := s.validateClientEmailAssignmentLocked(client.ID, input.Email); err != nil {
		return nil, err
	}
	applyClientInputImmediate(client, input)
	change, err := s.submitClientDataChangeLocked(client, input, viewer, merchantID)
	if err != nil {
		return nil, err
	}
	return change, nil
}

func (s *Store) clientRatingLocked(clientID string) (float64, int) {
	total := 0
	count := 0
	for _, review := range s.ClientReviews {
		if review.ClientID != clientID {
			continue
		}
		total += review.Rating
		count++
	}
	if count == 0 {
		return 0, 0
	}
	return float64(total) / float64(count), count
}

func (s *Store) enrichClientReviewLocked(review *ClientReview) *ClientReview {
	if review == nil {
		return nil
	}
	out := *review
	if seller := s.Users[review.SellerID]; seller != nil {
		out.SellerName = strings.TrimSpace(seller.FirstName + " " + seller.LastName)
	}
	if merchant := s.Merchants[review.MerchantID]; merchant != nil {
		out.MerchantName = merchant.Name
	}
	return &out
}

func (s *Store) buildClientProfileLocked(viewer *User, clientID string) (*ClientProfile, error) {
	client := s.Users[clientID]
	if client == nil || client.Role != "buyer" || !s.visibleClientLocked(viewer, client) {
		return nil, errors.New("client not found")
	}
	canEdit := isAdmin(viewer) || s.sellerCanAccessClientLocked(viewer, clientID)
	if !canEdit {
		return nil, errors.New("forbidden")
	}
	phones := s.clientPhonesLocked(client)
	reviews := s.reviewsForClientVisibleLocked(viewer, clientID)
	enriched := make([]*ClientReview, 0, len(reviews))
	for _, review := range reviews {
		enriched = append(enriched, s.enrichClientReviewLocked(review))
	}
	avg, count := s.clientRatingLocked(clientID)
	profile := &ClientProfile{
		User:          publicClient(client),
		Phones:        phones,
		Scope:         s.clientScopeForListLocked(client, viewer.ID),
		PendingChange: s.pendingClientChangeLocked(clientID),
		Reviews:       enriched,
		AvgRating:     avg,
		ReviewCount:   count,
		CanEdit:       canEdit,
	}
	if link := s.sellerClientLinkLocked(viewer.ID, clientID); link != nil {
		profile.SellerNotes = link.Notes
	}
	if v := s.globalVerificationLocked(clientID); v != nil {
		profile.GlobalStatus = v.Status
	}
	if !isAdmin(viewer) && viewer.Role == "seller" {
		if merchant := s.merchantForUserLocked(viewer.ID); merchant != nil {
			share := s.getOrCreatePortalShareLocked(viewer.ID, clientID, merchant.ID)
			if share != nil {
				profile.ShareURL = strings.TrimRight(appBaseURL(), "/") + "/#/public/" + share.ID
			}
		}
	}
	return profile, nil
}

func (a *App) handleClientProfile(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	clientID := parts[2]
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	profile, err := a.store.buildClientProfileLocked(user, clientID)
	if err != nil {
		if err.Error() == "forbidden" {
			writeError(w, http.StatusForbidden, err.Error())
			return
		}
		writeError(w, http.StatusNotFound, err.Error())
		return
	}
	if err := a.store.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, profile)
}

func (a *App) handleAdminClientDataChanges(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if !isAdmin(user) {
		writeError(w, http.StatusForbidden, "admin only")
		return
	}
	if len(parts) == 3 && parts[2] == "client-data-changes" && r.Method == http.MethodGet {
		status := strings.TrimSpace(r.URL.Query().Get("status"))
		if status == "" {
			status = "pending"
		}
		a.store.mu.RLock()
		defer a.store.mu.RUnlock()
		items := make([]*ClientDataChange, 0)
		for _, change := range a.store.ClientDataChanges {
			if change.Status != status {
				continue
			}
			items = append(items, change)
		}
		sort.Slice(items, func(i, j int) bool { return items[i].CreatedAt.After(items[j].CreatedAt) })
		writeJSON(w, http.StatusOK, items)
		return
	}
	if len(parts) == 4 && r.Method == http.MethodPost {
		changeID := parts[3]
		action := strings.TrimSpace(r.URL.Query().Get("action"))
		if action == "" {
			action = "approve"
		}
		var body struct {
			Note string `json:"note"`
		}
		if r.ContentLength > 0 {
			if !decode(w, r, &body) {
				return
			}
		}
		a.store.mu.Lock()
		defer a.store.mu.Unlock()
		change := a.store.ClientDataChanges[changeID]
		if change == nil {
			writeError(w, http.StatusNotFound, "change not found")
			return
		}
		switch action {
		case "approve":
			if err := a.store.applyClientDataChangeLocked(change, user.ID); err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
		case "reject":
			a.store.rejectClientDataChangeLocked(change, user.ID, body.Note)
		default:
			writeError(w, http.StatusBadRequest, "unknown action")
			return
		}
		if err := a.store.saveLocked(); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, change)
		return
	}
	writeError(w, http.StatusNotFound, "not found")
}
