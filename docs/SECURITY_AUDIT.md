# Security Audit Report — Installment Go

**Date:** 2026-05-22  
**Scope:** Backend (Go), SPA (`web/`), Postgres, Docker, CI/CD, auth, API, webhooks  
**Posture:** Hardened baseline for production SaaS (not a formal penetration test).

---

## 1. Security Score

| Area | Before | After |
|------|--------|-------|
| Authentication | 6/10 | **8.5/10** |
| API / transport | 5/10 | **8/10** |
| Data protection | 5/10 | **8/10** |
| Frontend | 5/10 | **7.5/10** |
| Infrastructure | 4/10 | **7.5/10** |
| CI / supply chain | 3/10 | **7/10** |
| Observability / audit | 4/10 | **8/10** |
| **Overall** | **4.8/10** | **7.8/10** |

Target for full enterprise (MFA enforced, WAF, Vault, multi-region): **9+/10** with operational controls below.

---

## 2. Top Critical Risks (remediated)

### CRITICAL — `password_hash` leaked in client APIs
- **Risk:** Sellers/admins could read bcrypt/argon2 hashes of buyers via `/api/clients`, search, profile.
- **Exploit:** Compromised seller account → offline cracking of buyer passwords.
- **Fix:** `json:"-"` on `PasswordHash`; `publicUser()` on all client list/search/profile/create responses.
- **Files:** `main.go`, `client_scope.go`, `client_profile.go`, `main.go` handleClients.

### HIGH — Bearer token in `localStorage`
- **Risk:** Any XSS steals long-lived token.
- **Fix:** Production uses HttpOnly `installment_session` + refresh cookie; SPA stops persisting token; CSRF on mutating API.
- **Files:** `web/app.js`, `security.go`, `security_sessions.go`.

### HIGH — Weak password hashing (bcrypt-only, min 6)
- **Fix:** Argon2id default; production policy ≥10 chars + mixed case + digit; legacy bcrypt/sha256 upgraded on login.

### HIGH — No CSRF on state-changing API
- **Fix:** Double-submit cookie `installment_csrf` + `X-CSRF-Token` (exempt: login, register, OAuth, public, webhook).

### HIGH — Rate limits only on login/register
- **Fix:** Global API 600/min/IP; sensitive auth 10/min; webhooks 120/min.

### MEDIUM — YooKassa webhook unauthenticated trigger
- **Fix:** Optional `YOOKASSA_WEBHOOK_SECRET` header + IP allowlist; still verifies payment via YooKassa API.

### MEDIUM — `X-Forwarded-For` spoofing
- **Fix:** Trust forward headers only from `TRUSTED_PROXY_IPS`.

---

## 3. Implemented Security Architecture

```
Client → TLS (Caddy) → App middleware
  ├─ Request-ID, security headers (CSP, HSTS, COOP, CORP)
  ├─ CSRF (cookie + header)
  ├─ Body size limits (1 MiB API / 32 MiB upload routes)
  ├─ Rate limits (auth / API / webhook)
  └─ Route handler
       ├─ Session: access HMAC token (15m) + refresh rotation (7d)
       ├─ MFA TOTP (optional per user)
       ├─ RBAC: admin / seller / buyer (existing roles)
       └─ Audit log (JSON AUDIT lines)
Postgres app_state JSONB (single blob — tenant isolation is app-level by merchant/seller scope)
```

### Auth endpoints (new/updated)
- `GET /api/auth/csrf` — CSRF token
- `POST /api/auth/refresh` — refresh rotation (HttpOnly cookie)
- `POST /api/auth/mfa/setup|enable|disable|verify`
- Login accepts `mfa_code` when MFA enabled

### Secrets
- No secrets in repo; `.env.example` documents required vars
- Weak `INSTALLMENT_SECRET` blocked in production

---

## 4. Priority Roadmap (remaining to 9+/10)

| P | Item | Effort |
|---|------|--------|
| P0 | Enforce MFA for admin/seller in production | 1d |
| P0 | Deploy WAF + geo rate limit at CDN | 2d |
| P1 | HashiCorp Vault / cloud secret manager for env | 2d |
| P1 | Postgres row-level security or split tables per tenant | 1–2w |
| P1 | Remove CSP `unsafe-inline` (nonce-based scripts) | 3d |
| P2 | OAuth state in Redis for multi-instance | 2d |
| P2 | Immutable audit sink (S3 + WORM / SIEM) | 3d |
| P2 | SBOM + signed container images (cosign) | 2d |
| P3 | DAST in CI (OWASP ZAP against staging) | 2d |

---

## 5. Production Checklist

- [ ] `APP_ENV=production`
- [ ] `INSTALLMENT_SECRET` ≥ 32 random bytes
- [ ] `AUTH_DEV_MODE=false`, SMTP configured
- [ ] `TRUSTED_PROXY_IPS` = reverse proxy IP(s)
- [ ] TLS termination on Caddy/nginx; `APP_BASE_URL=https://...`
- [ ] Postgres not exposed publicly
- [ ] `YOOKASSA_WEBHOOK_SECRET` + IP allowlist configured
- [ ] `ALLOW_REGISTRATION=false` unless needed
- [ ] Enable admin MFA
- [ ] Log shipping for `AUDIT` lines
- [ ] Container scan in CI green
- [ ] Backups encrypted at rest

---

## 6. Production Readiness Report

| Control | Status |
|---------|--------|
| Secure password storage (Argon2id) | ✅ |
| Session cookies HttpOnly + Secure | ✅ |
| Refresh rotation | ✅ |
| CSRF | ✅ |
| Security headers | ✅ |
| API rate limiting | ✅ |
| Audit logging | ✅ |
| MFA (TOTP) | ✅ optional |
| Docker non-root + cap_drop | ✅ |
| CI govulncheck + gitleaks | ✅ |
| WebSocket | N/A (not used) |
| Multi-tenant DB isolation | ⚠️ app-level only |
| WAF / DDoS | ⚠️ deploy-time |
| Secret vault | ⚠️ env-based |

**Verdict:** Ready for production with reverse proxy TLS, strong secrets, webhook hardening, and monitoring of audit logs. Not yet at full multi-tenant enterprise DB isolation.

---

## 7. Attack Surface Summary

| Surface | Exposure | Notes |
|---------|----------|-------|
| `/api/auth/*` | Public | Rate limited, CSRF on mutations |
| `/api/public/*` | Public | Capability URLs (share tokens) |
| `/api/yookassa/webhook` | Public | Secret + IP + API verify |
| `/api/*` (authenticated) | Authenticated | RBAC by role |
| `web/*` static SPA | Public | CSP mitigates XSS |
| Postgres | Internal | Single JSON blob |
| Passport OCR | Internal Docker network | Host allowlist in prod |
| SSH / VPS | Ops | See `docs/DEPLOY_*.md` |

---

## 8. Threat Model (STRIDE summary)

| Threat | Mitigation |
|--------|------------|
| Spoofing | HMAC sessions, MFA, webhook secret |
| Tampering | CSRF, HTTPS, server-side validation |
| Repudiation | AUDIT logs |
| Information disclosure | publicUser, no passport images in DB |
| Denial of service | Rate limits, body limits, timeouts |
| Elevation of privilege | admin-only routes, `isAdmin` checks |

---

## 9. Files Changed (implementation)

- `security_api.go`, `security_sessions.go`, `security_password.go`, `security_mfa.go`, `security_webhook.go`, `audit_log.go`
- `security.go`, `auth.go`, `main.go`, `client_scope.go`, `client_profile.go`, `yookassa.go`
- `web/app.js`, `web/index.html`
- `Dockerfile`, `docker-compose.yml`, `.github/workflows/security.yml`
- `.env.example`, `docs/SECURITY_AUDIT.md`

---

## 10. Operational Notes

- **Audit logs:** `log.Printf("AUDIT {...}")` — ship to SIEM; filter `type` (`login_fail`, `csrf_fail`, `mfa_*`, `webhook_blocked`).
- **Session idle:** SPA logs out after 30 minutes inactivity.
- **Breaking change:** API POST/PUT/PATCH/DELETE require `X-CSRF-Token` (fetch from `/api/auth/csrf` first).

See also [SECURITY.md](./SECURITY.md).
