package main

import (
	"log"
	"os"
	"strings"
)

func postgresRLSEnabled() bool {
	v := strings.TrimSpace(os.Getenv("POSTGRES_RLS"))
	return v == "1" || strings.EqualFold(v, "true") || strings.EqualFold(v, "yes")
}

func (s *Store) ensurePostgresRLSPolicies() error {
	if s.db == nil || !postgresRLSEnabled() || !entityRowTablesEnabled() {
		return nil
	}
	_, err := s.db.Exec(`
		ALTER TABLE entity_contracts ENABLE ROW LEVEL SECURITY;
		ALTER TABLE entity_payments ENABLE ROW LEVEL SECURITY;
		ALTER TABLE entity_merchants ENABLE ROW LEVEL SECURITY;

		DROP POLICY IF EXISTS entity_contracts_scope ON entity_contracts;
		CREATE POLICY entity_contracts_scope ON entity_contracts
			USING (
				current_setting('app.bypass_rls', true) = '1'
				OR merchant_id = ANY(string_to_array(NULLIF(current_setting('app.merchant_ids', true), ''), ','))
			);

		DROP POLICY IF EXISTS entity_payments_scope ON entity_payments;
		CREATE POLICY entity_payments_scope ON entity_payments
			USING (
				current_setting('app.bypass_rls', true) = '1'
				OR merchant_id = ANY(string_to_array(NULLIF(current_setting('app.merchant_ids', true), ''), ','))
			);

		DROP POLICY IF EXISTS entity_merchants_scope ON entity_merchants;
		CREATE POLICY entity_merchants_scope ON entity_merchants
			USING (
				current_setting('app.bypass_rls', true) = '1'
				OR id = ANY(string_to_array(NULLIF(current_setting('app.merchant_ids', true), ''), ','))
				OR user_id = NULLIF(current_setting('app.user_id', true), '')
			);
	`)
	if err != nil {
		return err
	}
	log.Printf("postgres RLS: policies applied on entity_* tables")
	return nil
}

func (s *Store) setDBSessionScopeIDs(userID string, merchantIDs []string, admin bool) error {
	if s.db == nil {
		return nil
	}
	if admin {
		_, err := s.db.Exec(`SELECT set_config('app.bypass_rls', '1', false)`)
		return err
	}
	_, err := s.db.Exec(`SELECT set_config('app.bypass_rls', '0', false), set_config('app.user_id', $1, false), set_config('app.merchant_ids', $2, false)`,
		userID, strings.Join(merchantIDs, ","))
	return err
}

func (s *Store) setDBSessionScope(user *User, admin bool) error {
	if user == nil {
		return nil
	}
	s.mu.RLock()
	merchantIDs := s.merchantIDsForUserUnlocked(user)
	s.mu.RUnlock()
	return s.setDBSessionScopeIDs(user.ID, merchantIDs, admin)
}
