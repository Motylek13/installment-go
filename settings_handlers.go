package main

import "net/http"

func (a *App) handleSettings(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if len(parts) < 3 {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	switch parts[2] {
	case "yookassa":
		a.handleSettingsYookassa(w, r, user)
	case "telegram":
		a.handleSettingsTelegram(w, r, parts, user)
	case "client-reminders":
		a.handleSettingsClientReminders(w, r, user)
	default:
		writeError(w, http.StatusNotFound, "not found")
	}
}
