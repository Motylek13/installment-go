# Roadmap — Installment Go

Сводный план. Статусы: ✅ сделано · 🔄 в работе · ⏳ запланировано · 🚫 вне scope v1.

## Phase 1 — Production baseline ✅

| Item | Status |
|------|--------|
| Security hardening (Argon2, CSRF, MFA, rate limits, audit) | ✅ |
| Postgres + file fallback | ✅ |
| Docker Compose + Caddy deploy docs | ✅ |
| CI: test + Docker build | ✅ |
| Security workflow (govulncheck) | ✅ |
| Health `/health`, `/health/ready` | ✅ |
| Redis optional (`REDIS_URL`) | ✅ |
| Background reconcile worker | ✅ |

## Phase 2 — Scale reads (JSONB + index mirrors) ✅

| Item | Status |
|------|--------|
| `contracts_index`, `payments_index`, `schedules_index` | ✅ |
| `seller_clients_index` | ✅ |
| Paginated API: contracts, payments, clients | ✅ |
| Search API + command palette (⌘K) | ✅ |
| Slim bootstrap (`recent_*`, counts) | ✅ |
| Index reads when `ENTITY_INDEX_TABLES=1` | ✅ |
| Upsert + orphan prune (no full table wipe) | ✅ |
| Fast counts from index in slim bootstrap | ✅ |
| Deploy production workflow + `deploy-production.sh` | ✅ |
| `scripts/verify-deployment.sh` | ✅ |

## Phase 2b — Enterprise auth (stub) ✅

| Item | Status |
|------|--------|
| SAML env + metadata/ACS stub endpoints | ✅ stub |
| Full IdP integration (Okta/Azure AD) | ⏳ |
| SCIM provisioning | ⏳ |

## Phase 3 — Normalized SQL primary 🔄

| Item | Status |
|------|--------|
| Deferred entity index sync (not on every save) | ✅ |
| Admin force reindex `POST /api/admin/reindex-entities` | ✅ |
| Entity row mirrors (`ENTITY_ROW_TABLES`) | ✅ dual-write |
| `app_state` snapshots (`APP_STATE_SNAPSHOTS`) | ✅ |
| Admin snapshots `GET/POST /api/admin/snapshots` | ✅ |
| Per-entity tables as **primary** read path (`ENTITY_ROW_PRIMARY`) | ✅ lists/search/counts |
| Postgres RLS on `entity_*` (`POSTGRES_RLS`) | ✅ policies + session scope |
| Admin `GET /api/admin/db-status` | ✅ |
| SAML `GET /api/auth/saml/providers` | ✅ |
| Read replicas for analytics | ⏳ |

## Phase 4 — Product / UX ⏳

| Item | Status |
|------|--------|
| React/TS SPA split from `web/` | 🚫 deferred |
| Mobile PWA | ⏳ |
| Multi-language UI | ⏳ |

## How to enable Phase 2 on server

```bash
ENTITY_INDEX_TABLES=1
DATABASE_URL=postgres://...
REDIS_URL=redis://redis:6379/0   # optional multi-instance
```

After deploy: `bash scripts/verify-deployment.sh`
