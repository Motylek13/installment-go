package main

import (
	"database/sql"
	"encoding/json"
	"log"
	"os"
	"strings"
	"time"

	"github.com/lib/pq"
)

func entityTablesEnabled() bool {
	v := strings.TrimSpace(os.Getenv("ENTITY_INDEX_TABLES"))
	return v == "1" || strings.EqualFold(v, "true") || strings.EqualFold(v, "yes")
}

func (s *Store) ensureEntityIndexSchema() error {
	if s.db == nil {
		return nil
	}
	_, err := s.db.Exec(`
		CREATE TABLE IF NOT EXISTS contracts_index (
			id TEXT PRIMARY KEY,
			merchant_id TEXT NOT NULL,
			client_id TEXT NOT NULL,
			status TEXT NOT NULL,
			number TEXT,
			total_amount BIGINT NOT NULL DEFAULT 0,
			remaining BIGINT NOT NULL DEFAULT 0,
			created_at TIMESTAMPTZ NOT NULL,
			updated_at TIMESTAMPTZ NOT NULL,
			data JSONB NOT NULL
		);
		CREATE INDEX IF NOT EXISTS idx_contracts_index_merchant ON contracts_index(merchant_id);
		CREATE INDEX IF NOT EXISTS idx_contracts_index_status ON contracts_index(status);
		CREATE INDEX IF NOT EXISTS idx_contracts_index_client ON contracts_index(client_id);

		CREATE TABLE IF NOT EXISTS payments_index (
			id TEXT PRIMARY KEY,
			contract_id TEXT NOT NULL,
			merchant_id TEXT NOT NULL,
			client_id TEXT NOT NULL,
			status TEXT NOT NULL,
			method TEXT,
			amount BIGINT NOT NULL DEFAULT 0,
			paid_at TIMESTAMPTZ,
			created_at TIMESTAMPTZ NOT NULL,
			data JSONB NOT NULL
		);
		CREATE INDEX IF NOT EXISTS idx_payments_index_contract ON payments_index(contract_id);
		CREATE INDEX IF NOT EXISTS idx_payments_index_merchant ON payments_index(merchant_id);

		CREATE TABLE IF NOT EXISTS schedules_index (
			id TEXT PRIMARY KEY,
			contract_id TEXT NOT NULL,
			merchant_id TEXT NOT NULL,
			status TEXT NOT NULL,
			due_date DATE NOT NULL,
			installment_number INT NOT NULL DEFAULT 0,
			data JSONB NOT NULL
		);
		CREATE INDEX IF NOT EXISTS idx_schedules_index_contract ON schedules_index(contract_id);
		CREATE INDEX IF NOT EXISTS idx_schedules_index_due ON schedules_index(due_date);
		CREATE INDEX IF NOT EXISTS idx_schedules_index_status ON schedules_index(status);

		CREATE TABLE IF NOT EXISTS seller_clients_index (
			seller_id TEXT NOT NULL,
			client_id TEXT NOT NULL,
			search_text TEXT NOT NULL DEFAULT '',
			scope TEXT NOT NULL DEFAULT 'private',
			created_at TIMESTAMPTZ NOT NULL,
			data JSONB NOT NULL,
			PRIMARY KEY (seller_id, client_id)
		);
		CREATE INDEX IF NOT EXISTS idx_seller_clients_search ON seller_clients_index(seller_id, search_text);
	`)
	return err
}

func pruneIndexIDs(tx *sql.Tx, table, idColumn string, keep []string) error {
	if len(keep) == 0 {
		_, err := tx.Exec(`DELETE FROM ` + table)
		return err
	}
	_, err := tx.Exec(`DELETE FROM `+table+` WHERE `+idColumn+` != ALL($1)`, pq.Array(keep))
	return err
}

func (s *Store) syncEntityIndexTablesLocked() {
	if s.db == nil || !entityTablesEnabled() {
		return
	}
	if err := s.ensureEntityIndexSchema(); err != nil {
		log.Printf("entity index schema: %v", err)
		return
	}
	tx, err := s.db.Begin()
	if err != nil {
		log.Printf("entity index tx: %v", err)
		return
	}
	defer func() { _ = tx.Rollback() }()

	contractIDs := make([]string, 0, len(s.Contracts))
	insContract, err := tx.Prepare(`
		INSERT INTO contracts_index (id, merchant_id, client_id, status, number, total_amount, remaining, created_at, updated_at, data)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT (id) DO UPDATE SET
			merchant_id = EXCLUDED.merchant_id,
			client_id = EXCLUDED.client_id,
			status = EXCLUDED.status,
			number = EXCLUDED.number,
			total_amount = EXCLUDED.total_amount,
			remaining = EXCLUDED.remaining,
			created_at = EXCLUDED.created_at,
			updated_at = EXCLUDED.updated_at,
			data = EXCLUDED.data
	`)
	if err != nil {
		log.Printf("entity index prepare contracts: %v", err)
		return
	}
	defer insContract.Close()

	for _, contract := range s.Contracts {
		if contract == nil {
			continue
		}
		contractIDs = append(contractIDs, contract.ID)
		raw, _ := json.Marshal(contract)
		if _, err = insContract.Exec(
			contract.ID, contract.MerchantID, contract.ClientID, contract.Status, contract.Number,
			int64(contract.TotalAmount), int64(contract.Remaining),
			contract.CreatedAt, contract.UpdatedAt, raw,
		); err != nil {
			log.Printf("entity index contract %s: %v", contract.ID, err)
			return
		}
	}
	if err := pruneIndexIDs(tx, "contracts_index", "id", contractIDs); err != nil {
		log.Printf("entity index prune contracts: %v", err)
		return
	}

	paymentIDs := make([]string, 0, len(s.Payments))
	insPayment, err := tx.Prepare(`
		INSERT INTO payments_index (id, contract_id, merchant_id, client_id, status, method, amount, paid_at, created_at, data)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)
		ON CONFLICT (id) DO UPDATE SET
			contract_id = EXCLUDED.contract_id,
			merchant_id = EXCLUDED.merchant_id,
			client_id = EXCLUDED.client_id,
			status = EXCLUDED.status,
			method = EXCLUDED.method,
			amount = EXCLUDED.amount,
			paid_at = EXCLUDED.paid_at,
			created_at = EXCLUDED.created_at,
			data = EXCLUDED.data
	`)
	if err != nil {
		log.Printf("entity index prepare payments: %v", err)
		return
	}
	defer insPayment.Close()

	for _, payment := range s.Payments {
		if payment == nil {
			continue
		}
		paymentIDs = append(paymentIDs, payment.ID)
		contract := s.Contracts[payment.ContractID]
		merchantID, clientID := "", payment.ClientID
		if contract != nil {
			merchantID = contract.MerchantID
			if clientID == "" {
				clientID = contract.ClientID
			}
		}
		var paidAt *time.Time
		if payment.PaidDate != nil {
			paidAt = payment.PaidDate
		}
		raw, _ := json.Marshal(payment)
		if _, err = insPayment.Exec(
			payment.ID, payment.ContractID, merchantID, clientID, payment.Status, payment.Method,
			int64(payment.Amount), paidAt, payment.CreatedAt, raw,
		); err != nil {
			log.Printf("entity index payment %s: %v", payment.ID, err)
			return
		}
	}
	if err := pruneIndexIDs(tx, "payments_index", "id", paymentIDs); err != nil {
		log.Printf("entity index prune payments: %v", err)
		return
	}

	scheduleIDs := make([]string, 0, len(s.Schedules))
	insSchedule, err := tx.Prepare(`
		INSERT INTO schedules_index (id, contract_id, merchant_id, status, due_date, installment_number, data)
		VALUES ($1,$2,$3,$4,$5,$6,$7)
		ON CONFLICT (id) DO UPDATE SET
			contract_id = EXCLUDED.contract_id,
			merchant_id = EXCLUDED.merchant_id,
			status = EXCLUDED.status,
			due_date = EXCLUDED.due_date,
			installment_number = EXCLUDED.installment_number,
			data = EXCLUDED.data
	`)
	if err != nil {
		log.Printf("entity index prepare schedules: %v", err)
		return
	}
	defer insSchedule.Close()

	for _, item := range s.Schedules {
		if item == nil {
			continue
		}
		scheduleIDs = append(scheduleIDs, item.ID)
		contract := s.Contracts[item.ContractID]
		merchantID := ""
		if contract != nil {
			merchantID = contract.MerchantID
		}
		due, err := time.Parse("2006-01-02", item.DueDate)
		if err != nil {
			due = time.Now().UTC()
		}
		raw, _ := json.Marshal(item)
		if _, err = insSchedule.Exec(
			item.ID, item.ContractID, merchantID, item.Status, due.Format("2006-01-02"), item.InstallmentNumber, raw,
		); err != nil {
			log.Printf("entity index schedule %s: %v", item.ID, err)
			return
		}
	}
	if err := pruneIndexIDs(tx, "schedules_index", "id", scheduleIDs); err != nil {
		log.Printf("entity index prune schedules: %v", err)
		return
	}

	if _, err := tx.Exec(`DELETE FROM seller_clients_index`); err != nil {
		log.Printf("entity index clear seller_clients: %v", err)
		return
	}
	if err := s.syncSellerClientsIndexLocked(tx); err != nil {
		log.Printf("entity index seller_clients: %v", err)
		return
	}

	if err := tx.Commit(); err != nil {
		log.Printf("entity index commit: %v", err)
	}
}
