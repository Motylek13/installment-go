package main

import (
	"database/sql"
	"encoding/json"
	"os"
	"strings"

	"github.com/lib/pq"
)

func entityRowReadsPrimary() bool {
	return entityRowTablesEnabled() && entityRowReadsPrimaryEnabled()
}

func entityRowReadsPrimaryEnabled() bool {
	v := strings.TrimSpace(os.Getenv("ENTITY_ROW_PRIMARY"))
	return v == "1" || strings.EqualFold(v, "true") || strings.EqualFold(v, "yes")
}

func (s *Store) merchantIDsForUserUnlocked(user *User) []string {
	if user == nil {
		return nil
	}
	ids := s.merchantIDsForUserLocked(user.ID)
	if len(ids) > 0 {
		return ids
	}
	for _, contract := range s.Contracts {
		if contract != nil && s.userOwnsMerchantLocked(user, contract.MerchantID) {
			ids = append(ids, contract.MerchantID)
		}
	}
	return ids
}

func (s *Store) listContractsFromEntityDB(user *User, status string, page, limit int) (contractPageResult, error) {
	out := contractPageResult{Page: page, Limit: limit}
	if s.db == nil {
		return out, sql.ErrConnDone
	}
	s.mu.RLock()
	merchantIDs := s.merchantIDsForUserUnlocked(user)
	s.mu.RUnlock()
	if len(merchantIDs) == 0 {
		return out, nil
	}
	if postgresRLSEnabled() {
		_ = s.setDBSessionScopeIDs(user.ID, merchantIDs, isAdmin(user))
	}
	if err := s.db.QueryRow(`
		SELECT COUNT(*) FROM entity_contracts
		WHERE merchant_id = ANY($1) AND ($2 = '' OR status = $2)
	`, pq.Array(merchantIDs), status).Scan(&out.Total); err != nil {
		return out, err
	}
	offset := (page - 1) * limit
	rows, err := s.db.Query(`
		SELECT data FROM entity_contracts
		WHERE merchant_id = ANY($1) AND ($2 = '' OR status = $2)
		ORDER BY created_at DESC
		LIMIT $3 OFFSET $4
	`, pq.Array(merchantIDs), status, limit, offset)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	items := make([]Contract, 0)
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return out, err
		}
		var contract Contract
		if err := json.Unmarshal(raw, &contract); err != nil {
			continue
		}
		items = append(items, contract)
	}
	out.Items = items
	return out, rows.Err()
}

func (s *Store) listPaymentsFromEntityDB(user *User, page, limit int) (paymentPageResult, error) {
	out := paymentPageResult{Page: page, Limit: limit}
	if s.db == nil {
		return out, sql.ErrConnDone
	}
	s.mu.RLock()
	merchantIDs := s.merchantIDsForUserUnlocked(user)
	s.mu.RUnlock()
	if len(merchantIDs) == 0 {
		return out, nil
	}
	if postgresRLSEnabled() {
		_ = s.setDBSessionScopeIDs(user.ID, merchantIDs, isAdmin(user))
	}
	if err := s.db.QueryRow(`
		SELECT COUNT(*) FROM entity_payments WHERE merchant_id = ANY($1)
	`, pq.Array(merchantIDs)).Scan(&out.Total); err != nil {
		return out, err
	}
	offset := (page - 1) * limit
	rows, err := s.db.Query(`
		SELECT data FROM entity_payments
		WHERE merchant_id = ANY($1)
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`, pq.Array(merchantIDs), limit, offset)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	items := make([]Payment, 0)
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return out, err
		}
		var payment Payment
		if err := json.Unmarshal(raw, &payment); err != nil {
			continue
		}
		items = append(items, payment)
	}
	out.Items = items
	return out, rows.Err()
}

func (s *Store) searchContractsFromEntityDB(user *User, query string, limit int) ([]searchHit, error) {
	out := make([]searchHit, 0, limit)
	if s.db == nil || user == nil || limit <= 0 {
		return out, nil
	}
	s.mu.RLock()
	merchantIDs := s.merchantIDsForUserUnlocked(user)
	s.mu.RUnlock()
	if len(merchantIDs) == 0 {
		return out, nil
	}
	if postgresRLSEnabled() {
		_ = s.setDBSessionScopeIDs(user.ID, merchantIDs, isAdmin(user))
	}
	pattern := "%" + strings.ToLower(strings.TrimSpace(query)) + "%"
	rows, err := s.db.Query(`
		SELECT data FROM entity_contracts
		WHERE merchant_id = ANY($1)
		  AND (LOWER(number) LIKE $2 OR LOWER(status) LIKE $2 OR LOWER(id) LIKE $2)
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

func (s *Store) sellerCountsFromEntityDB(user *User) (sellerIndexCounts, bool) {
	var out sellerIndexCounts
	if s.db == nil || user == nil || !entityRowReadsPrimary() {
		return out, false
	}
	s.mu.RLock()
	merchantIDs := s.merchantIDsForUserUnlocked(user)
	s.mu.RUnlock()
	if len(merchantIDs) > 0 {
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM entity_contracts WHERE merchant_id = ANY($1)`, pq.Array(merchantIDs)).Scan(&out.Contracts); err != nil {
			return out, false
		}
		if err := s.db.QueryRow(`SELECT COUNT(*) FROM entity_payments WHERE merchant_id = ANY($1)`, pq.Array(merchantIDs)).Scan(&out.Payments); err != nil {
			return out, false
		}
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM seller_clients_index WHERE seller_id = $1`, user.ID).Scan(&out.Clients); err != nil {
		return out, false
	}
	return out, true
}
