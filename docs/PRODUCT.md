# Product capabilities matrix

| Capability | Status | Notes |
|------------|--------|-------|
| Seller / buyer / admin roles | ✅ | RBAC in API |
| Installment contracts & schedule | ✅ | Scoring, penalties |
| Manual & YooKassa payments | ✅ | Webhook + buyer portal |
| Investors & payouts | ✅ | Subscription gated |
| Passport OCR (local) | ✅ | Docker sidecar |
| OAuth (Google, VK, Telegram) | ✅ | |
| MFA TOTP | ✅ | Settings UI + login `mfa_code` |
| Seller subscription 500 ₽/mo | ✅ | Trial 3 contracts |
| Global client pool | ✅ | Admin moderation |
| Excel import (Rasul) | ✅ | |
| Finance (cash, cards) | ✅ | |
| Seller bootstrap API | ✅ | `GET /api/seller/bootstrap` |
| Realtime events (poll/SSE) | ✅ | `GET /api/events/recent`, `/stream` |
| Merchant team invites | ✅ | `POST /api/merchants/{id}/members` |
| Postgres entity index tables | ✅ | contracts, payments, schedules, **seller_clients** — [MIGRATION_DB.md](MIGRATION_DB.md) |
| CI (test + Docker build) | ✅ | `.github/workflows/ci.yml` |
| Command palette (⌘K) | ✅ | Server search `GET /api/search` |
| Clients pagination | ✅ | `GET /api/clients?paginated=1` |
| Production CI deploy | ✅ | `.github/workflows/deploy-production.yml` (SSH optional) |
| Background reconcile | ✅ | `RECONCILE_INTERVAL_MIN` |
| Dark mode | ✅ | Local preference |
| Slim bootstrap + monthly analytics | ✅ | Default `slim=1` |
| Payments pagination | ✅ | `GET /api/payments?paginated=1` |
| Redis shared state (optional) | ✅ | `REDIS_URL` for multi-instance |
| Index upsert + prune on save | ✅ | `ENTITY_INDEX_TABLES=1` |
| SAML / SCIM | ⏳ | Stub: `/api/auth/saml/*`, `SAML_ENABLED` — [ROADMAP.md](ROADMAP.md) |
| Normalized SQL per entity (primary) | ⏳ | Phase 3 in [MIGRATION_DB.md](MIGRATION_DB.md) |
