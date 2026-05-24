package main

import (
	"net/http"
	"os"
	"strings"
)

func samlEnabled() bool {
	v := strings.TrimSpace(os.Getenv("SAML_ENABLED"))
	return v == "1" || strings.EqualFold(v, "true") || strings.EqualFold(v, "yes")
}

func (a *App) handleAuthSAML(w http.ResponseWriter, r *http.Request, parts []string) {
	if len(parts) < 4 {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	switch parts[3] {
	case "providers":
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"enabled":    samlEnabled(),
			"configured": false,
			"login_path": "/api/auth/saml/login",
			"acs_path":   "/api/auth/saml/acs",
		})
	case "metadata":
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		if !samlEnabled() {
			writeJSON(w, http.StatusNotImplemented, map[string]any{
				"error":   "saml_disabled",
				"message": "Set SAML_ENABLED=1 and configure SAML_IDP_METADATA_URL to enable enterprise SSO",
			})
			return
		}
		writeJSON(w, http.StatusNotImplemented, map[string]any{
			"error":   "saml_not_configured",
			"message": "SAML stub: configure IdP metadata and ACS handler (roadmap Phase 2b)",
		})
	case "login":
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		writeJSON(w, http.StatusNotImplemented, map[string]any{
			"error":   "saml_not_configured",
			"message": "Redirect to IdP will be implemented when SAML_ENABLED and IdP URLs are set",
		})
	case "acs":
		if r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		writeJSON(w, http.StatusNotImplemented, map[string]any{
			"error":   "saml_not_configured",
			"message": "Assertion Consumer Service not configured",
		})
	default:
		writeError(w, http.StatusNotFound, "not found")
	}
}
