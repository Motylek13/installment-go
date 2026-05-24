package main

import (
	"database/sql"

	"github.com/lib/pq"
)

type sellerIndexCounts struct {
	Contracts int
	Payments  int
	Clients   int
}

func (s *Store) sellerCountsFromIndexDB(user *User) (sellerIndexCounts, bool) {
	var out sellerIndexCounts
	if s.db == nil || user == nil || !entityTablesEnabled() {
		return out, false
	}
	merchantIDs := s.merchantIDsForUserLocked(user.ID)
	if len(merchantIDs) == 0 {
		for _, contract := range s.Contracts {
			if contract != nil && s.userOwnsMerchantLocked(user, contract.MerchantID) {
				merchantIDs = append(merchantIDs, contract.MerchantID)
			}
		}
	}
	if len(merchantIDs) > 0 {
		if err := s.db.QueryRow(
			`SELECT COUNT(*) FROM contracts_index WHERE merchant_id = ANY($1)`,
			pq.Array(merchantIDs),
		).Scan(&out.Contracts); err != nil {
			return out, false
		}
		if err := s.db.QueryRow(
			`SELECT COUNT(*) FROM payments_index WHERE merchant_id = ANY($1)`,
			pq.Array(merchantIDs),
		).Scan(&out.Payments); err != nil {
			return out, false
		}
	}
	if err := s.db.QueryRow(
		`SELECT COUNT(*) FROM seller_clients_index WHERE seller_id = $1`,
		user.ID,
	).Scan(&out.Clients); err != nil && err != sql.ErrNoRows {
		return out, false
	}
	return out, true
}
