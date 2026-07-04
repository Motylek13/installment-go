package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/lib/pq"
)

type contractPageResult struct {
	Items []Contract `json:"items"`
	Total int        `json:"total"`
	Page  int        `json:"page"`
	Limit int        `json:"limit"`
}

func parsePageLimit(r *http.Request) (page, limit int) {
	page = 1
	limit = 50
	if raw := r.URL.Query().Get("page"); raw != "" {
		if p, err := strconv.Atoi(raw); err == nil && p > 0 {
			page = p
		}
	}
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if l, err := strconv.Atoi(raw); err == nil && l > 0 {
			limit = l
		}
	}
	if limit > 200 {
		limit = 200
	}
	return page, limit
}

// parseUpdatedSince читает ?updated_since=RFC3339 для delta-sync мобильных клиентов.
// Возвращает нулевое время, если параметр отсутствует или некорректен.
func parseUpdatedSince(r *http.Request) time.Time {
	raw := strings.TrimSpace(r.URL.Query().Get("updated_since"))
	if raw == "" {
		return time.Time{}
	}
	if ts, err := time.Parse(time.RFC3339, raw); err == nil {
		return ts.UTC()
	}
	if ts, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return ts.UTC()
	}
	return time.Time{}
}

func paginatedContractsRequested(r *http.Request) bool {
	if r.URL.Query().Get("paginated") == "1" {
		return true
	}
	if _, ok := r.URL.Query()["updated_since"]; ok {
		return true
	}
	_, ok := r.URL.Query()["page"]
	return ok
}

type paymentPageResult struct {
	Items []Payment `json:"items"`
	Total int       `json:"total"`
	Page  int       `json:"page"`
	Limit int       `json:"limit"`
}

func paginatedPaymentsRequested(r *http.Request) bool {
	return paginatedContractsRequested(r)
}

func paginatedClientsRequested(r *http.Request) bool {
	return paginatedContractsRequested(r)
}

func (s *Store) listPaymentsPaginatedLocked(user *User, since time.Time, page, limit int) paymentPageResult {
	all := make([]*Payment, 0)
	for _, payment := range s.Payments {
		contract := s.Contracts[payment.ContractID]
		if contract == nil || !s.userOwnsMerchantLocked(user, contract.MerchantID) {
			continue
		}
		if !since.IsZero() && !payment.UpdatedAt.After(since) {
			continue
		}
		all = append(all, payment)
	}
	sort.Slice(all, func(i, j int) bool { return all[i].CreatedAt.After(all[j].CreatedAt) })
	total := len(all)
	offset := (page - 1) * limit
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	slice := all[offset:end]
	items := make([]Payment, 0, len(slice))
	for _, p := range slice {
		items = append(items, *p)
	}
	return paymentPageResult{Items: items, Total: total, Page: page, Limit: limit}
}

func (s *Store) listPaymentsFromIndexDB(user *User, page, limit int) (paymentPageResult, error) {
	out := paymentPageResult{Page: page, Limit: limit}
	if s.db == nil {
		return out, sql.ErrConnDone
	}
	s.mu.RLock()
	merchantIDs := s.merchantIDsForUserLocked(user.ID)
	s.mu.RUnlock()
	if len(merchantIDs) == 0 {
		return out, nil
	}
	if err := s.db.QueryRow(`
		SELECT COUNT(*) FROM payments_index WHERE merchant_id = ANY($1)
	`, pq.Array(merchantIDs)).Scan(&out.Total); err != nil {
		return out, err
	}
	offset := (page - 1) * limit
	rows, err := s.db.Query(`
		SELECT data FROM payments_index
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

func (s *Store) listContractsPaginatedLocked(user *User, status string, since time.Time, page, limit int) contractPageResult {
	all := make([]*Contract, 0)
	for _, contract := range s.Contracts {
		if contract == nil || !s.userOwnsMerchantLocked(user, contract.MerchantID) {
			continue
		}
		if status != "" && contract.Status != status {
			continue
		}
		if !since.IsZero() && !contract.UpdatedAt.After(since) {
			continue
		}
		all = append(all, contract)
	}
	sort.Slice(all, func(i, j int) bool {
		return all[i].CreatedAt.After(all[j].CreatedAt)
	})
	total := len(all)
	offset := (page - 1) * limit
	if offset > total {
		offset = total
	}
	end := offset + limit
	if end > total {
		end = total
	}
	slice := all[offset:end]
	items := make([]Contract, 0, len(slice))
	for _, c := range slice {
		items = append(items, *c)
	}
	return contractPageResult{Items: items, Total: total, Page: page, Limit: limit}
}

func (s *Store) listContractsFromIndexDB(user *User, status string, page, limit int) (contractPageResult, error) {
	out := contractPageResult{Page: page, Limit: limit}
	if s.db == nil {
		return out, sql.ErrConnDone
	}
	s.mu.RLock()
	merchantIDs := s.merchantIDsForUserLocked(user.ID)
	if len(merchantIDs) == 0 {
		for _, contract := range s.Contracts {
			if contract != nil && s.userOwnsMerchantLocked(user, contract.MerchantID) {
				merchantIDs = append(merchantIDs, contract.MerchantID)
			}
		}
	}
	s.mu.RUnlock()
	if len(merchantIDs) == 0 {
		return out, nil
	}

	countQuery := `
		SELECT COUNT(*) FROM contracts_index
		WHERE merchant_id = ANY($1) AND ($2 = '' OR status = $2)`
	var total int
	if err := s.db.QueryRow(countQuery, pq.Array(merchantIDs), status).Scan(&total); err != nil {
		return out, err
	}
	out.Total = total

	offset := (page - 1) * limit
	rows, err := s.db.Query(`
		SELECT data FROM contracts_index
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
