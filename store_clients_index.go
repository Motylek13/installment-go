package main

import (
	"database/sql"
	"encoding/json"
	"strings"
	"time"
)

func clientSearchText(client *User) string {
	if client == nil {
		return ""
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
	return strings.ToLower(strings.Join(parts, " "))
}

func (s *Store) syncSellerClientsIndexLocked(tx *sql.Tx) error {
	if tx == nil {
		return nil
	}
	ins, err := tx.Prepare(`
		INSERT INTO seller_clients_index (seller_id, client_id, search_text, scope, created_at, data)
		VALUES ($1,$2,$3,$4,$5,$6)
	`)
	if err != nil {
		return err
	}
	defer ins.Close()

	for _, user := range s.Users {
		if user == nil || user.Role != "seller" {
			continue
		}
		for _, client := range s.clientsRelatedToSellerLocked(user) {
			if !s.visibleClientLocked(user, client) {
				continue
			}
			link := s.sellerClientLinkLocked(user.ID, client.ID)
			item := clientListItem{
				User:  publicUser(client),
				Scope: s.clientScopeForListLocked(client, user.ID),
			}
			if link != nil {
				item.SellerNotes = link.Notes
			}
			if v := s.globalVerificationLocked(client.ID); v != nil {
				item.GlobalStatus = v.Status
			}
			raw, err := json.Marshal(item)
			if err != nil {
				return err
			}
			created := client.CreatedAt
			if created.IsZero() {
				created = time.Now().UTC()
			}
			if _, err := ins.Exec(
				user.ID,
				client.ID,
				clientSearchText(client),
				item.Scope,
				created,
				raw,
			); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *Store) listClientsFromIndexDB(user *User, page, limit int) (clientPageResult, error) {
	out := clientPageResult{Page: page, Limit: limit}
	if s.db == nil || user == nil {
		return out, sql.ErrConnDone
	}
	if err := s.db.QueryRow(
		`SELECT COUNT(*) FROM seller_clients_index WHERE seller_id = $1`,
		user.ID,
	).Scan(&out.Total); err != nil {
		return out, err
	}
	offset := (page - 1) * limit
	rows, err := s.db.Query(`
		SELECT data FROM seller_clients_index
		WHERE seller_id = $1
		ORDER BY created_at DESC
		LIMIT $2 OFFSET $3
	`, user.ID, limit, offset)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	items := make([]clientListItem, 0)
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return out, err
		}
		var item clientListItem
		if err := json.Unmarshal(raw, &item); err != nil {
			continue
		}
		items = append(items, item)
	}
	out.Items = items
	return out, rows.Err()
}

func (s *Store) searchClientsFromIndexDB(user *User, query string, limit int) ([]searchHit, error) {
	out := make([]searchHit, 0, limit)
	if s.db == nil || user == nil || limit <= 0 {
		return out, nil
	}
	pattern := "%" + strings.ToLower(strings.TrimSpace(query)) + "%"
	rows, err := s.db.Query(`
		SELECT data FROM seller_clients_index
		WHERE seller_id = $1 AND search_text LIKE $2
		ORDER BY created_at DESC
		LIMIT $3
	`, user.ID, pattern, limit)
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var raw []byte
		if err := rows.Scan(&raw); err != nil {
			return out, err
		}
		var item clientListItem
		if err := json.Unmarshal(raw, &item); err != nil || item.User == nil {
			continue
		}
		out = append(out, clientSearchHit(item.User))
	}
	return out, rows.Err()
}
