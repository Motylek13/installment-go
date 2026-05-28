package main

import (
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
)

func isPlaceholderBuyerEmail(email string) bool {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return true
	}
	if strings.HasSuffix(email, "@example.com") {
		return true
	}
	if strings.HasSuffix(email, "@local") {
		return true
	}
	return strings.HasPrefix(email, "client-") && strings.Contains(email, "@local")
}

func (s *Store) findBuyerByEmailLocked(email string) *User {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" || !isValidEmail(email) {
		return nil
	}
	for _, u := range s.Users {
		if u != nil && u.Role == "buyer" && strings.EqualFold(u.Email, email) {
			return u
		}
	}
	return nil
}

// buyerClaimableOnRegister — карточка клиента без входа (продавец оформил рассрочку, аккаунт ещё не создан).
func buyerClaimableOnRegister(client *User) bool {
	if client == nil || client.Role != "buyer" {
		return false
	}
	if isPlaceholderBuyerEmail(client.Email) {
		return true
	}
	return strings.TrimSpace(client.PasswordHash) == ""
}

func (s *Store) emailTakenByOtherBuyerLocked(email, exceptID string) (*User, bool) {
	other := s.findBuyerByEmailLocked(email)
	if other == nil || other.ID == exceptID {
		return nil, false
	}
	return other, true
}

func (s *Store) claimBuyerOnRegisterLocked(client *User, email, password, firstName, lastName, phone string) {
	if client == nil {
		return
	}
	client.Email = strings.ToLower(strings.TrimSpace(email))
	client.PasswordHash = hashPassword(password)
	if strings.TrimSpace(firstName) != "" {
		client.FirstName = strings.TrimSpace(firstName)
	}
	if strings.TrimSpace(lastName) != "" {
		client.LastName = strings.TrimSpace(lastName)
	}
	phone = normalizePhone(phone)
	if phone != "" {
		phones := normalizeClientPhones(client.Phones, phone)
		if len(phones) > 0 {
			client.Phones = phones
			client.Phone = phones[0]
		}
	}
	client.EmailVerified = true
	client.IsTest = false
	client.UpdatedAt = time.Now().UTC()
}

func (s *Store) validateClientEmailAssignmentLocked(clientID, email string) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return nil
	}
	if !isValidEmail(email) {
		return errors.New("укажите корректный email")
	}
	if other, taken := s.emailTakenByOtherBuyerLocked(email, clientID); taken {
		if buyerClaimableOnRegister(other) {
			return errors.New("этот email уже указан у другой карточки клиента — объедините карточки или используйте другой email")
		}
		return errors.New("этот email уже привязан к зарегистрированному аккаунту")
	}
	return nil
}

func normalizePassportNumber(passport string) string {
	passport = strings.ToUpper(strings.TrimSpace(passport))
	passport = strings.ReplaceAll(passport, " ", "")
	return passport
}

func clientIdentityMatches(client *User, input ClientInput) bool {
	if client == nil || client.Role != "buyer" {
		return false
	}
	email := strings.ToLower(strings.TrimSpace(input.Email))
	if email != "" && strings.EqualFold(client.Email, email) {
		return true
	}
	passport := normalizePassportNumber(input.Passport)
	if passport != "" && normalizePassportNumber(client.Passport) == passport {
		return true
	}
	phone := normalizePhone(input.Phone)
	if phone != "" && clientPhoneMatches(client, phone) {
		return true
	}
	for _, p := range normalizeClientPhones(input.Phones, input.Phone) {
		if p != "" && clientPhoneMatches(client, p) {
			return true
		}
	}
	return false
}

// findClientByIdentityLocked ищет покупателя по контактам. restrictSeller != nil — только общая база
// или клиенты, уже доступные этому продавцу (не подтягиваем чужих «личных» записей).
func (s *Store) findClientByIdentityLocked(input ClientInput, restrictSeller *User) *User {
	for _, client := range s.Users {
		if client.Role != "buyer" || !clientIdentityMatches(client, input) {
			continue
		}
		if restrictSeller == nil {
			return client
		}
		if s.isClientGloballyVerifiedLocked(client.ID) {
			return client
		}
		if s.sellerCanAccessClientLocked(restrictSeller, client.ID) {
			return client
		}
	}
	return nil
}

func (s *Store) findOrCreateClientForSellerLocked(input ClientInput, seller *User) (*User, bool, error) {
	if input.ID != "" {
		client := s.Users[input.ID]
		if client == nil || client.Role != "buyer" {
			return nil, false, errors.New("client_id does not exist")
		}
		if seller != nil && !s.visibleClientLocked(seller, client) {
			return nil, false, errors.New("client_id does not exist")
		}
		if seller != nil && !s.isTestUserLocked(seller) {
			client.IsTest = false
		}
		return client, false, nil
	}
	if client := s.findClientByIdentityLocked(input, seller); client != nil {
		if seller != nil && !s.isTestUserLocked(seller) {
			client.IsTest = false
		}
		return client, false, nil
	}
	client, err := s.createBuyerFromInputLocked(input, seller)
	if err != nil {
		return nil, false, err
	}
	return client, true, nil
}

func (s *Store) createBuyerFromInputLocked(input ClientInput, viewer *User) (*User, error) {
	email := strings.ToLower(strings.TrimSpace(input.Email))
	passport := strings.TrimSpace(input.Passport)
	phone := normalizePhone(input.Phone)
	if email == "" && passport == "" && phone == "" && input.FirstName == "" && input.LastName == "" {
		return nil, errors.New("client data is required")
	}
	if strings.TrimSpace(input.FirstName) == "" || strings.TrimSpace(input.LastName) == "" {
		return nil, errors.New("first_name and last_name are required for new client")
	}
	if email == "" {
		email = fmt.Sprintf("client-%s@local", randomHex(6))
	}
	now := time.Now().UTC()
	isTest := viewer != nil && s.isTestUserLocked(viewer)
	if !isTest {
		isTest = strings.HasSuffix(email, "@example.com")
	}
	phones := normalizeClientPhones(input.Phones, phone)
	if len(phones) > 0 {
		phone = phones[0]
	}
	client := &User{
		ID:                  newID(),
		Email:               email,
		PasswordHash:        "",
		Role:                "buyer",
		FirstName:           strings.TrimSpace(input.FirstName),
		LastName:            strings.TrimSpace(input.LastName),
		Phone:               phone,
		Phones:              phones,
		Passport:            passport,
		PassportIssuedBy:    strings.TrimSpace(input.PassportIssuedBy),
		PassportIssueDate:   strings.TrimSpace(input.PassportIssueDate),
		RegistrationAddress: strings.TrimSpace(input.RegistrationAddress),
		Address:             strings.TrimSpace(input.Address),
		BirthDate:           strings.TrimSpace(input.BirthDate),
		Notes:               strings.TrimSpace(input.Notes),
		IsTest:              isTest,
		CreatedAt:           now,
		UpdatedAt:           now,
	}
	s.Users[client.ID] = client
	return client, nil
}

func (s *Store) scopeForSellerClientLocked(client *User, seller *User, created bool, requestedScope string) string {
	if client == nil || seller == nil {
		return clientScopePrivate
	}
	if s.isClientGloballyVerifiedLocked(client.ID) {
		return clientScopeGlobal
	}
	if created {
		return clientScopeGlobalPending
	}
	if strings.TrimSpace(strings.ToLower(requestedScope)) == "private" {
		return clientScopePrivate
	}
	if link := s.sellerClientLinkLocked(seller.ID, client.ID); link != nil && link.Scope != "" {
		return link.Scope
	}
	return clientScopeGlobalPending
}

type SimilarClientHit struct {
	Client  *User    `json:"client"`
	Reasons []string `json:"reasons"`
	Score   int      `json:"score"`
}

func (s *Store) findSimilarClientsLocked(client *User, excludeID string) []SimilarClientHit {
	if client == nil {
		return nil
	}
	hits := make([]SimilarClientHit, 0)
	for _, other := range s.Users {
		if other.Role != "buyer" || other.ID == client.ID || other.ID == excludeID {
			continue
		}
		reasons := make([]string, 0, 3)
		score := 0
		if passportsEqual(client.Passport, other.Passport) {
			reasons = append(reasons, "паспорт")
			score += 100
		}
		for _, p := range normalizeClientPhones(client.Phones, client.Phone) {
			if p != "" && clientPhoneMatches(other, p) {
				reasons = append(reasons, "телефон")
				score += 50
				break
			}
		}
		if namesSimilar(client, other) {
			reasons = append(reasons, "ФИО")
			score += 20
		}
		if score == 0 {
			continue
		}
		hits = append(hits, SimilarClientHit{Client: publicUser(other), Reasons: reasons, Score: score})
	}
	sort.Slice(hits, func(i, j int) bool {
		if hits[i].Score == hits[j].Score {
			left := hits[i].Client.LastName + hits[i].Client.FirstName
			right := hits[j].Client.LastName + hits[j].Client.FirstName
			return left < right
		}
		return hits[i].Score > hits[j].Score
	})
	if len(hits) > 8 {
		hits = hits[:8]
	}
	return hits
}

func passportsEqual(a, b string) bool {
	na := normalizePassportNumber(a)
	nb := normalizePassportNumber(b)
	return na != "" && nb != "" && na == nb
}

func namesSimilar(a, b *User) bool {
	if a == nil || b == nil {
		return false
	}
	ln := strings.EqualFold(strings.TrimSpace(a.LastName), strings.TrimSpace(b.LastName))
	fn := strings.EqualFold(strings.TrimSpace(a.FirstName), strings.TrimSpace(b.FirstName))
	return ln && fn
}

func applyClientDataPreference(target, application, existing *User, prefer string) {
	if target == nil {
		return
	}
	source := application
	if prefer == "existing" && existing != nil {
		source = existing
	}
	if source == nil {
		return
	}
	if strings.TrimSpace(source.FirstName) != "" {
		target.FirstName = strings.TrimSpace(source.FirstName)
	}
	if strings.TrimSpace(source.LastName) != "" {
		target.LastName = strings.TrimSpace(source.LastName)
	}
	if strings.TrimSpace(source.Phone) != "" || len(source.Phones) > 0 {
		phones := normalizeClientPhones(source.Phones, source.Phone)
		if len(phones) > 0 {
			target.Phones = phones
			target.Phone = phones[0]
		}
	}
	if strings.TrimSpace(source.Passport) != "" {
		target.Passport = strings.TrimSpace(source.Passport)
	}
	if strings.TrimSpace(source.PassportIssuedBy) != "" {
		target.PassportIssuedBy = strings.TrimSpace(source.PassportIssuedBy)
	}
	if strings.TrimSpace(source.PassportIssueDate) != "" {
		target.PassportIssueDate = strings.TrimSpace(source.PassportIssueDate)
	}
	if strings.TrimSpace(source.RegistrationAddress) != "" {
		target.RegistrationAddress = strings.TrimSpace(source.RegistrationAddress)
	}
	if strings.TrimSpace(source.Address) != "" {
		target.Address = strings.TrimSpace(source.Address)
	}
	if strings.TrimSpace(source.BirthDate) != "" {
		target.BirthDate = strings.TrimSpace(source.BirthDate)
	}
	target.UpdatedAt = time.Now().UTC()
}

// mergeClientRecordsLocked переносит договоры и связи с fromID на toID, затем удаляет дубликат.
func (s *Store) mergeClientRecordsLocked(fromID, toID, preferDataFrom string) error {
	if fromID == "" || toID == "" {
		return errors.New("укажите клиентов для объединения")
	}
	if fromID == toID {
		return nil
	}
	from := s.Users[fromID]
	to := s.Users[toID]
	if from == nil || to == nil || from.Role != "buyer" || to.Role != "buyer" {
		return errors.New("клиент не найден")
	}
	applyClientDataPreference(to, from, to, preferDataFrom)

	for _, contract := range s.Contracts {
		if contract.ClientID == fromID {
			contract.ClientID = toID
		}
	}
	for _, payment := range s.Payments {
		if payment.ClientID == fromID {
			payment.ClientID = toID
		}
	}
	for _, review := range s.ClientReviews {
		if review.ClientID == fromID {
			review.ClientID = toID
		}
	}
	for _, change := range s.ClientDataChanges {
		if change.ClientID == fromID {
			change.ClientID = toID
		}
	}
	for _, doc := range s.PassportDocuments {
		if doc.ClientID == fromID {
			doc.ClientID = toID
		}
	}
	for _, share := range s.ClientPortalShares {
		if share.ClientID == fromID {
			share.ClientID = toID
		}
	}

	s.ensureClientScopeMaps()
	for _, link := range s.SellerClientLinks {
		if link.ClientID != fromID {
			continue
		}
		existing := s.sellerClientLinkLocked(link.SellerID, toID)
		if existing == nil {
			link.ClientID = toID
			link.UpdatedAt = time.Now().UTC()
		} else {
			if link.Scope == clientScopeGlobal || existing.Scope == clientScopePrivate {
				existing.Scope = link.Scope
			}
			if strings.TrimSpace(link.Notes) != "" && strings.TrimSpace(existing.Notes) == "" {
				existing.Notes = link.Notes
			}
			delete(s.SellerClientLinks, link.ID)
		}
	}
	delete(s.GlobalClientVerifications, fromID)
	delete(s.Users, fromID)
	return nil
}
