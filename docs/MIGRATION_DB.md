# Database migration roadmap

## Current state

- **Primary store:** single JSON document in `app_state` (Postgres JSONB or `store.json`).
- **Phase 1 (optional):** indexed mirror tables when `ENTITY_INDEX_TABLES=1`:
  - `contracts_index`
  - `payments_index`
  - `schedules_index`
  - `seller_clients_index` (per seller: client list, search, pagination)

Each index row stores filter columns + full entity JSON in `data` for reporting and future pagination.

## Enable index tables

```bash
# .env
ENTITY_INDEX_TABLES=1
DATABASE_URL=postgres://...
```

On every `savePostgresLocked()`, the app **upserts** index rows and prunes deleted IDs (no full-table wipe except `seller_clients_index` rebuild).

## Phase 2 ✅

1. **Contracts list API:** `GET /api/contracts?paginated=1&page=1&limit=50&status=active` — uses `contracts_index` when `ENTITY_INDEX_TABLES=1`, otherwise in-memory pagination.
2. SPA «Договоры» loads paginated list on page open (dashboard still uses bootstrap snapshot).
3. **Payments pagination:** `GET /api/payments?paginated=1&page=1&limit=50`
4. **Clients pagination / search:** `GET /api/clients?paginated=1`, `GET /api/search?q=` — from `seller_clients_index` when indexes enabled.
5. **Slim bootstrap (default):** `GET /api/seller/bootstrap?slim=1` — `recent_contracts`, `recent_payments`, `monthly_analytics` (no full arrays).
6. **Redis:** `REDIS_URL` — shared rate limit + OAuth state across app replicas.
7. **Quick search:** `GET /api/search?q=` — command palette (⌘K).

### Phase 3 (in progress)

1. **Deferred index sync** ✅ — `ENTITY_INDEX_SYNC_SEC`, `POST /api/admin/reindex-entities`.
2. **Entity row tables** ✅ — `ENTITY_ROW_TABLES=1`: `entity_contracts`, `entity_payments`, `entity_merchants`, `entity_users` (dual-write + prune).
3. **app_state snapshots** ✅ — `APP_STATE_SNAPSHOTS=1`, retention `APP_STATE_SNAPSHOT_RETENTION` (default 14). Admin: `GET/POST /api/admin/snapshots`.
4. Cut over reads to row tables (primary) — ⏳.
5. Postgres RLS — ⏳.

## Phase 3 (enterprise)

- Row-level `tenant_id` / `merchant_id` RLS in Postgres
- Per-tenant backup and restore
- Read replicas for analytics
