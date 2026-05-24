package main

// Paginated list reads: entity row tables (primary) → index tables → in-memory.

func (s *Store) listContractsPageDB(user *User, status string, page, limit int) (contractPageResult, error, bool) {
	if !s.useDB {
		return contractPageResult{}, nil, false
	}
	if entityRowReadsPrimary() {
		out, err := s.listContractsFromEntityDB(user, status, page, limit)
		return out, err, true
	}
	if entityTablesEnabled() {
		out, err := s.listContractsFromIndexDB(user, status, page, limit)
		return out, err, true
	}
	return contractPageResult{}, nil, false
}

func (s *Store) listPaymentsPageDB(user *User, page, limit int) (paymentPageResult, error, bool) {
	if !s.useDB {
		return paymentPageResult{}, nil, false
	}
	if entityRowReadsPrimary() {
		out, err := s.listPaymentsFromEntityDB(user, page, limit)
		return out, err, true
	}
	if entityTablesEnabled() {
		out, err := s.listPaymentsFromIndexDB(user, page, limit)
		return out, err, true
	}
	return paymentPageResult{}, nil, false
}
