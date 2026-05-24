package main

import (
	"database/sql"
	"encoding/json"
	"log"
	"os"
	"strings"
	"time"
)

func entityRowTablesEnabled() bool {
	v := strings.TrimSpace(os.Getenv("ENTITY_ROW_TABLES"))
	return v == "1" || strings.EqualFold(v, "true") || strings.EqualFold(v, "yes")
}

func (s *Store) ensureEntityRowSchema() error {
	if s.db == nil {
		return nil
	}
	_, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS entity_merchants (
			id TEXT PRIMARY KEY,
			user_id TEXT NOT NULL,
			name TEXT NOT NULL DEFAULT '',
			active BOOLEAN NOT NULL DEFAULT true,
			created_at TIMESTAMPTZ NOT NULL,
			updated_at TIMESTAMPTZ NOT NULL,
			data JSONB NOT NULL
		);
		CREATE INDEX IF NOT EXISTS idx_entity_merchants_user ON entity_merchants(user_id);

		CREATE TABLE IF NOT EXISTS entity_contracts (
			id TEXT PRIMARY KEY,
			merchant_id TEXT NOT NULL,
			client_id TEXT NOT NULL,
			number TEXT,
			status TEXT NOT NULL,
			total_amount BIGINT NOT NULL DEFAULT 0,
			remaining BIGINT NOT NULL DEFAULT 0,
			currency TEXT NOT NULL DEFAULT 'RUB',
			created_at TIMESTAMPTZ NOT NULL,
			updated_at TIMESTAMPTZ NOT NULL,
			data JSONB NOT NULL
		);
		CREATE INDEX IF NOT EXISTS idx_entity_contracts_merchant ON entity_contracts(merchant_id);
		CREATE INDEX IF NOT EXISTS idx_entity_contracts_status ON entity_contracts(status);

		CREATE TABLE IF NOT EXISTS entity_payments (
			id TEXT PRIMARY KEY,
			merchant_id TEXT NOT NULL,
			contract_id TEXT NOT NULL,
			client_id TEXT NOT NULL,
			status TEXT NOT NULL,
			amount BIGINT NOT NULL DEFAULT 0,
			created_at TIMESTAMPTZ NOT NULL,
			data JSONB NOT NULL
		);
		CREATE INDEX IF NOT EXISTS idx_entity_payments_merchant ON entity_payments(merchant_id);

		CREATE TABLE IF NOT EXISTS entity_users (
			id TEXT PRIMARY KEY,
			role TEXT NOT NULL,
			email TEXT,
			merchant_id TEXT,
			created_at TIMESTAMPTZ NOT NULL,
			updated_at TIMESTAMPTZ NOT NULL,
			data JSONB NOT NULL
		);
		CREATE INDEX IF NOT EXISTS idx_entity_users_role ON entity_users(role);
		CREATE INDEX IF NOT EXISTS idx_entity_users_merchant ON entity_users(merchant_id);
	`)
	return err
}

func (s *Store) syncEntityRowTablesLocked() {
	if s.db == nil || !entityRowTablesEnabled() {
		return
	}
	if err := s.ensureEntityRowSchema(); err != nil {
		log.Printf("entity rows schema: %v", err)
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		log.Printf("entity rows tx: %v", err)
		return
	}
	defer func() { _ = tx.Rollback() }()

	merchantIDs := make([]string, 0, len(s.Merchants))
	insMerchant, err := tx.Prepare(`
		INSERT INTO entity_merchants (id, user_id, name, active, created_at, updated_at, data)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (id) DO UPDATE SET
			user_id = EXCLUDED.user_id, name = EXCLUDED.name, active = EXCLUDED.active,
			updated_at = EXCLUDED.updated_at, data = EXCLUDED.data
	`)
	if err != nil {
		log.Printf("entity rows merchants prepare: %v", err)
		return
	}
	defer insMerchant.Close()
	for _, m := range s.Merchants {
		if m == nil {
			continue
		}
		merchantIDs = append(merchantIDs, m.ID)
		raw, _ := json.Marshal(m)
		if _, err := insMerchant.Exec(m.ID, m.UserID, m.Name, m.Active, m.CreatedAt, m.UpdatedAt, raw); err != nil {
			log.Printf("entity rows merchant %s: %v", m.ID, err)
			return
		}
	}
	if err := pruneIndexIDs(tx, "entity_merchants", "id", merchantIDs); err != nil {
		log.Printf("entity rows prune merchants: %v", err)
		return
	}

	contractIDs := make([]string, 0, len(s.Contracts))
	insContract, err := tx.Prepare(`
		INSERT INTO entity_contracts (id, merchant_id, client_id, number, status, total_amount, remaining, currency, created_at, updated_at, data)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)
		ON CONFLICT (id) DO UPDATE SET
			merchant_id = EXCLUDED.merchant_id, client_id = EXCLUDED.client_id, number = EXCLUDED.number,
			status = EXCLUDED.status, total_amount = EXCLUDED.total_amount, remaining = EXCLUDED.remaining,
			currency = EXCLUDED.currency, updated_at = EXCLUDED.updated_at, data = EXCLUDED.data
	`)
	if err != nil {
		log.Printf("entity rows contracts prepare: %v", err)
		return
	}
	defer insContract.Close()
	for _, c := range s.Contracts {
		if c == nil {
			continue
		}
		contractIDs = append(contractIDs, c.ID)
		raw, _ := json.Marshal(c)
		currency := c.Currency
		if currency == "" {
			currency = "RUB"
		}
		if _, err := insContract.Exec(
			c.ID, c.MerchantID, c.ClientID, c.Number, c.Status,
			int64(c.TotalAmount), int64(c.Remaining), currency, c.CreatedAt, c.UpdatedAt, raw,
		); err != nil {
			log.Printf("entity rows contract %s: %v", c.ID, err)
			return
		}
	}
	if err := pruneIndexIDs(tx, "entity_contracts", "id", contractIDs); err != nil {
		log.Printf("entity rows prune contracts: %v", err)
		return
	}

	paymentIDs := make([]string, 0, len(s.Payments))
	insPayment, err := tx.Prepare(`
		INSERT INTO entity_payments (id, merchant_id, contract_id, client_id, status, amount, created_at, data)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
		ON CONFLICT (id) DO UPDATE SET
			merchant_id = EXCLUDED.merchant_id, contract_id = EXCLUDED.contract_id,
			client_id = EXCLUDED.client_id, status = EXCLUDED.status, amount = EXCLUDED.amount,
			data = EXCLUDED.data
	`)
	if err != nil {
		log.Printf("entity rows payments prepare: %v", err)
		return
	}
	defer insPayment.Close()
	for _, p := range s.Payments {
		if p == nil {
			continue
		}
		paymentIDs = append(paymentIDs, p.ID)
		merchantID, clientID := "", p.ClientID
		if contract := s.Contracts[p.ContractID]; contract != nil {
			merchantID = contract.MerchantID
			if clientID == "" {
				clientID = contract.ClientID
			}
		}
		raw, _ := json.Marshal(p)
		if _, err := insPayment.Exec(p.ID, merchantID, p.ContractID, clientID, p.Status, int64(p.Amount), p.CreatedAt, raw); err != nil {
			log.Printf("entity rows payment %s: %v", p.ID, err)
			return
		}
	}
	if err := pruneIndexIDs(tx, "entity_payments", "id", paymentIDs); err != nil {
		log.Printf("entity rows prune payments: %v", err)
		return
	}

	userIDs := make([]string, 0, len(s.Users))
	insUser, err := tx.Prepare(`
		INSERT INTO entity_users (id, role, email, merchant_id, created_at, updated_at, data)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (id) DO UPDATE SET
			role = EXCLUDED.role, email = EXCLUDED.email, merchant_id = EXCLUDED.merchant_id,
			updated_at = EXCLUDED.updated_at, data = EXCLUDED.data
	`)
	if err != nil {
		log.Printf("entity rows users prepare: %v", err)
		return
	}
	defer insUser.Close()
	for _, u := range s.Users {
		if u == nil {
			continue
		}
		userIDs = append(userIDs, u.ID)
		merchantID := ""
		if u.Role == "seller" {
			for _, m := range s.Merchants {
				if m != nil && m.UserID == u.ID {
					merchantID = m.ID
					break
				}
			}
		}
		raw, _ := json.Marshal(publicUser(u))
		created, updated := u.CreatedAt, u.UpdatedAt
		if created.IsZero() {
			created = time.Now().UTC()
		}
		if updated.IsZero() {
			updated = created
		}
		if _, err := insUser.Exec(u.ID, u.Role, u.Email, nullString(merchantID), created, updated, raw); err != nil {
			log.Printf("entity rows user %s: %v", u.ID, err)
			return
		}
	}
	if err := pruneIndexIDs(tx, "entity_users", "id", userIDs); err != nil {
		log.Printf("entity rows prune users: %v", err)
		return
	}

	if err := tx.Commit(); err != nil {
		log.Printf("entity rows commit: %v", err)
	}
}

func nullString(s string) sql.NullString {
	if s == "" {
		return sql.NullString{}
	}
	return sql.NullString{String: s, Valid: true}
}
