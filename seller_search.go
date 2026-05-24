package main

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/lib/pq"
)

type searchHit struct {
	Type  string `json:"type"`
	ID    string `json:"id"`
	Label string `json:"label"`
	Hint  string `json:"hint"`
}

type sellerSearchResult struct {
	Query     string      `json:"query"`
	Clients   []searchHit `json:"clients"`
	Contracts []searchHit `json:"contracts"`
}

func parseSearchLimit(r *http.Request) int {
	limit := 8
	if raw := strings.TrimSpace(r.URL.Query().Get("limit")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			limit = n
		}
	}
	if limit > 20 {
		limit = 20
	}
	return limit
}

func clientMatchesSearchQuery(client *User, query string) bool {
	if client == nil {
		return false
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return false
	}
	parts := []string{
		client.FirstName,
		client.LastName,
		client.Email,
		client.Phone,
		client.Passport,
		client.ID,
	}
	for _, phone := range client.Phones {
		parts = append(parts, phone)
	}
	for _, part := range parts {
		if part != "" && strings.Contains(strings.ToLower(part), q) {
			return true
		}
	}
	return false
}

func contractMatchesSearchQuery(contract *Contract, query string) bool {
	if contract == nil {
		return false
	}
	q := strings.ToLower(strings.TrimSpace(query))
	if q == "" {
		return false
	}
	parts := []string{contract.Number, contract.Status, contract.Notes, contract.ID}
	for _, part := range parts {
		if part != "" && strings.Contains(strings.ToLower(part), q) {
			return true
		}
	}
	return false
}

func clientSearchHit(client *User) searchHit {
	name := strings.TrimSpace(client.FirstName + " " + client.LastName)
	label := name
	if label == "" {
		label = client.Email
	}
	if label == "" {
		label = "Клиент"
	}
	hint := client.Email
	if hint == "" {
		hint = client.Phone
	}
	return searchHit{Type: "client", ID: client.ID, Label: label, Hint: hint}
}

func contractSearchHit(contract *Contract) searchHit {
	label := "Договор " + contract.Number
	if strings.TrimSpace(contract.Number) == "" {
		label = "Договор " + contract.ID[:8]
	}
	return searchHit{Type: "contract", ID: contract.ID, Label: label, Hint: contract.Status}
}

func (s *Store) searchClientsForSellerLocked(user *User, query string, limit int) []searchHit {
	if limit <= 0 {
		return nil
	}
	out := make([]searchHit, 0, limit)
	for _, client := range s.clientsRelatedToSellerLocked(user) {
		if !clientMatchesSearchQuery(client, query) {
			continue
		}
		out = append(out, clientSearchHit(client))
		if len(out) >= limit {
			break
		}
	}
	return out
}

func (s *Store) searchContractsForSellerLocked(user *User, query string, limit int) []searchHit {
	if limit <= 0 {
		return nil
	}
	out := make([]searchHit, 0, limit)
	for _, contract := range s.Contracts {
		if contract == nil || !s.userOwnsMerchantLocked(user, contract.MerchantID) {
			continue
		}
		if !contractMatchesSearchQuery(contract, query) {
			continue
		}
		out = append(out, contractSearchHit(contract))
		if len(out) >= limit {
			break
		}
	}
	return out
}

func (s *Store) searchContractsFromIndexDB(user *User, query string, limit int) ([]searchHit, error) {
	out := make([]searchHit, 0, limit)
	if s.db == nil || limit <= 0 {
		return out, nil
	}
	s.mu.RLock()
	merchantIDs := s.merchantIDsForUserLocked(user.ID)
	s.mu.RUnlock()
	if len(merchantIDs) == 0 {
		return out, nil
	}
	pattern := "%" + strings.ToLower(strings.TrimSpace(query)) + "%"
	rows, err := s.db.Query(`
		SELECT data FROM contracts_index
		WHERE merchant_id = ANY($1)
		  AND (
		    LOWER(number) LIKE $2
		    OR LOWER(status) LIKE $2
		    OR LOWER(id) LIKE $2
		  )
		ORDER BY created_at DESC
		LIMIT $3
	`, pq.Array(merchantIDs), pattern, limit)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return out, err
		}
		var contract Contract
		if err := json.Unmarshal(raw, &contract); err != nil {
			continue
		}
		out = append(out, contractSearchHit(&contract))
	}
	return out, rows.Err()
}

func (a *App) handleSearch(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if len(parts) != 2 || r.Method != http.MethodGet {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	if user.Role != "seller" && !isAdmin(user) {
		writeError(w, http.StatusForbidden, "seller only")
		return
	}
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	limit := parseSearchLimit(r)
	empty := sellerSearchResult{Query: query, Clients: []searchHit{}, Contracts: []searchHit{}}
	if len([]rune(query)) < 2 {
		writeJSON(w, http.StatusOK, empty)
		return
	}

	var clients []searchHit
	var contracts []searchHit
	var err error

	if a.store.useDB && entityTablesEnabled() {
		clients, err = a.store.searchClientsFromIndexDB(user, query, limit)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	} else {
		a.store.mu.RLock()
		clients = a.store.searchClientsForSellerLocked(user, query, limit)
		a.store.mu.RUnlock()
	}

	if a.store.useDB && entityRowReadsPrimary() {
		contracts, err = a.store.searchContractsFromEntityDB(user, query, limit)
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
	} else if a.store.useDB && entityTablesEnabled() {
		contracts, err = a.store.searchContractsFromIndexDB(user, query, limit)
	} else {
		a.store.mu.RLock()
		contracts = a.store.searchContractsForSellerLocked(user, query, limit)
		a.store.mu.RUnlock()
	}
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, sellerSearchResult{
		Query:     query,
		Clients:   clients,
		Contracts: contracts,
	})
}
