package main

// dashboard.go — хранение и CRUD пользовательских дашбордов (Этап 3).
// Scope: personal (виден владельцу), company (виден всем в той же компании),
// template (read-only встроенные шаблоны, клонируются в personal).
// Изоляция: company_id = merchant пользователя. Каждый дашборд company-scoped.

import (
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"time"
)

const (
	dashScopePersonal = "personal"
	dashScopeCompany  = "company"
	dashScopeTemplate = "template"
)

type Dashboard struct {
	ID        string          `json:"id"`
	CompanyID string          `json:"company_id"`
	OwnerID   string          `json:"owner_id"`
	Name      string          `json:"name"`
	Scope     string          `json:"scope"`
	Layout    json.RawMessage `json:"layout"`
	CreatedAt time.Time       `json:"created_at"`
	UpdatedAt time.Time       `json:"updated_at"`
}

// companyIDForUserLocked — идентификатор компании (merchant) пользователя.
func (s *Store) companyIDForUserLocked(user *User) string {
	if user == nil {
		return ""
	}
	if m := s.merchantForUserLocked(user.ID); m != nil {
		return m.ID
	}
	ids := s.merchantIDsForUserLocked(user.ID)
	if len(ids) > 0 {
		return ids[0]
	}
	return ""
}

func dashboardVisible(d *Dashboard, user *User, companyID string) bool {
	if d == nil {
		return false
	}
	switch d.Scope {
	case dashScopeTemplate:
		return true
	case dashScopeCompany:
		return d.CompanyID == companyID || isAdmin(user)
	default: // personal
		return d.OwnerID == user.ID || isAdmin(user)
	}
}

func dashboardEditable(d *Dashboard, user *User) bool {
	if d == nil {
		return false
	}
	if d.Scope == dashScopeTemplate {
		return false // шаблоны read-only
	}
	return d.OwnerID == user.ID || isAdmin(user)
}

func (a *App) handleDashboards(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	// parts = ["api","dashboards", <id|templates>?, ...]
	if len(parts) == 3 && parts[2] == "templates" && r.Method == http.MethodGet {
		writeJSON(w, http.StatusOK, dashboardTemplates())
		return
	}

	// /api/dashboards
	if len(parts) == 2 {
		switch r.Method {
		case http.MethodGet:
			a.listDashboards(w, r, user)
		case http.MethodPost:
			a.createDashboard(w, r, user)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
		return
	}

	// /api/dashboards/:id
	if len(parts) == 3 {
		id := parts[2]
		switch r.Method {
		case http.MethodGet:
			a.getDashboard(w, r, user, id)
		case http.MethodPut:
			a.updateDashboard(w, r, user, id)
		case http.MethodDelete:
			a.deleteDashboard(w, r, user, id)
		default:
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		}
		return
	}
	writeError(w, http.StatusNotFound, "not found")
}

func (a *App) listDashboards(w http.ResponseWriter, r *http.Request, user *User) {
	scopeFilter := strings.TrimSpace(r.URL.Query().Get("scope"))
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	companyID := a.store.companyIDForUserLocked(user)
	out := make([]*Dashboard, 0)
	for _, d := range a.store.Dashboards {
		if !dashboardVisible(d, user, companyID) {
			continue
		}
		if scopeFilter != "" && d.Scope != scopeFilter {
			continue
		}
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Scope != out[j].Scope {
			return out[i].Scope < out[j].Scope
		}
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})
	writeJSON(w, http.StatusOK, out)
}

func (a *App) getDashboard(w http.ResponseWriter, r *http.Request, user *User, id string) {
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	companyID := a.store.companyIDForUserLocked(user)
	d := a.store.Dashboards[id]
	if d == nil || !dashboardVisible(d, user, companyID) {
		writeError(w, http.StatusNotFound, "дашборд не найден")
		return
	}
	writeJSON(w, http.StatusOK, d)
}

type dashboardInput struct {
	Name   string          `json:"name"`
	Scope  string          `json:"scope"`
	Layout json.RawMessage `json:"layout"`
}

func normalizeDashScope(scope string, user *User) string {
	scope = strings.ToLower(strings.TrimSpace(scope))
	switch scope {
	case dashScopeCompany:
		return dashScopeCompany
	case dashScopeTemplate:
		// только админ может создавать шаблоны
		if isAdmin(user) {
			return dashScopeTemplate
		}
		return dashScopePersonal
	default:
		return dashScopePersonal
	}
}

func (a *App) createDashboard(w http.ResponseWriter, r *http.Request, user *User) {
	var in dashboardInput
	if !decode(w, r, &in) {
		return
	}
	name := strings.TrimSpace(in.Name)
	if name == "" {
		name = "Без названия"
	}
	if len(in.Layout) == 0 {
		in.Layout = json.RawMessage(`{"widgets":[]}`)
	}
	now := time.Now().UTC()
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	d := &Dashboard{
		ID:        "dash_" + newID(),
		CompanyID: a.store.companyIDForUserLocked(user),
		OwnerID:   user.ID,
		Name:      name,
		Scope:     normalizeDashScope(in.Scope, user),
		Layout:    in.Layout,
		CreatedAt: now,
		UpdatedAt: now,
	}
	a.store.Dashboards[d.ID] = d
	if err := a.store.persistLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, "не удалось сохранить")
		return
	}
	writeJSON(w, http.StatusCreated, d)
}

func (a *App) updateDashboard(w http.ResponseWriter, r *http.Request, user *User, id string) {
	var in dashboardInput
	if !decode(w, r, &in) {
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	d := a.store.Dashboards[id]
	if d == nil {
		writeError(w, http.StatusNotFound, "дашборд не найден")
		return
	}
	if !dashboardEditable(d, user) {
		writeError(w, http.StatusForbidden, "нет прав на редактирование")
		return
	}
	if strings.TrimSpace(in.Name) != "" {
		d.Name = strings.TrimSpace(in.Name)
	}
	if in.Scope != "" {
		d.Scope = normalizeDashScope(in.Scope, user)
	}
	if len(in.Layout) > 0 {
		d.Layout = in.Layout
	}
	d.UpdatedAt = time.Now().UTC()
	if err := a.store.persistLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, "не удалось сохранить")
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (a *App) deleteDashboard(w http.ResponseWriter, r *http.Request, user *User, id string) {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	d := a.store.Dashboards[id]
	if d == nil {
		writeError(w, http.StatusNotFound, "дашборд не найден")
		return
	}
	if !dashboardEditable(d, user) {
		writeError(w, http.StatusForbidden, "нет прав на удаление")
		return
	}
	delete(a.store.Dashboards, id)
	if err := a.store.persistLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, "не удалось сохранить")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ── Встроенные шаблоны ──────────────────────────────────────────────────────

type dashboardTemplate struct {
	Key    string          `json:"key"`
	Name   string          `json:"name"`
	Layout json.RawMessage `json:"layout"`
}

func sellerKPI(id, title, field string) map[string]any {
	return map[string]any{
		"id": id, "type": "kpi", "title": title, "w": 6, "h": 2, "compare": true,
		"query": map[string]any{"datasource": "seller", "dimensions": []any{}, "measures": []any{map[string]any{"field": field, "agg": "sum"}}},
	}
}

func sellerSeries(id, typ, title, field string, w, h int) map[string]any {
	return map[string]any{
		"id": id, "type": typ, "title": title, "w": w, "h": h,
		"query": map[string]any{
			"datasource": "seller",
			"dimensions": []any{map[string]any{"field": "month"}},
			"measures":   []any{map[string]any{"field": field, "agg": "sum"}},
			"order_by":   []any{map[string]any{"field": "month", "dir": "asc"}},
		},
	}
}

func slotWidget(id, slot, title string, w, h int) map[string]any {
	return map[string]any{"id": id, "type": "slot", "slot": slot, "title": title, "w": w, "h": h}
}

func mustLayout(period string, widgets []map[string]any) json.RawMessage {
	raw, _ := json.Marshal(map[string]any{"period": period, "widgets": widgets})
	return raw
}

func dashboardTemplates() []dashboardTemplate {
	overview := `{"widgets":[
      {"id":"t1","type":"kpi","title":"Инвесторов","w":6,"h":2,"query":{"datasource":"investors","dimensions":[],"measures":[{"field":"count","agg":"count"}]}},
      {"id":"t2","type":"kpi","title":"В обороте","w":6,"h":2,"query":{"datasource":"investors","dimensions":[],"measures":[{"field":"invested_active","agg":"sum"}]}},
      {"id":"t3","type":"kpi","title":"Заработано","w":6,"h":2,"query":{"datasource":"investors","dimensions":[],"measures":[{"field":"earned_lifetime","agg":"sum"}]}},
      {"id":"t4","type":"kpi","title":"Выплачено","w":6,"h":2,"query":{"datasource":"investors","dimensions":[],"measures":[{"field":"payouts_total","agg":"sum"}]}},
      {"id":"t5","type":"line","title":"Доход по месяцам","w":16,"h":6,"query":{"datasource":"earnings","dimensions":[{"field":"month"}],"measures":[{"field":"amount","agg":"sum"}],"order_by":[{"field":"month","dir":"asc"}]}},
      {"id":"t6","type":"donut","title":"Договоры по статусам","w":8,"h":6,"query":{"datasource":"contracts","dimensions":[{"field":"status"}],"measures":[{"field":"count","agg":"count"}]}}
    ]}`
	revenue := `{"widgets":[
      {"id":"r1","type":"bar","title":"Начисления по месяцам","w":12,"h":6,"query":{"datasource":"earnings","dimensions":[{"field":"month"}],"measures":[{"field":"amount","agg":"sum"}],"order_by":[{"field":"month","dir":"asc"}]}},
      {"id":"r2","type":"bar","title":"Выплаты по месяцам","w":12,"h":6,"query":{"datasource":"payouts","dimensions":[{"field":"month"}],"measures":[{"field":"amount","agg":"sum"}],"order_by":[{"field":"month","dir":"asc"}]}},
      {"id":"r3","type":"table","title":"Инвесторы","w":24,"h":6,"query":{"datasource":"investors","dimensions":[{"field":"investor_name"}],"measures":[{"field":"invested_active","agg":"sum"},{"field":"earned_lifetime","agg":"sum"},{"field":"payouts_total","agg":"sum"}],"order_by":[{"field":"invested_active","dir":"desc"}]}}
    ]}`

	// Классический дашборд продавца — исходный блочный вариант (KPI + графики + блоки).
	classic := mustLayout("1m", []map[string]any{
		sellerKPI("c1", "Получено", "cash"),
		sellerKPI("c2", "Ваш заработок", "installment_income"),
		sellerKPI("c3", "Доход инвесторов", "investor_income"),
		sellerKPI("c4", "Доход всего", "total_income"),
		sellerKPI("c5", "Вложено инвесторами", "investor_invested"),
		sellerKPI("c6", "Пеня", "penalty_income"),
		sellerKPI("c7", "Платежи", "payments"),
		sellerKPI("c8", "Просрочки", "overdue_payments"),
		sellerKPI("c9", "Новые договоры", "new_contracts"),
		sellerKPI("c10", "Новые клиенты", "new_clients"),
		sellerSeries("c11", "line", "Доход по месяцам", "total_income", 16, 6),
		sellerSeries("c12", "bar", "Получено по месяцам", "cash", 8, 6),
		slotWidget("c13", "earnings", "Заработок", 24, 7),
		slotWidget("c14", "ops", "Операции на сегодня", 24, 7),
		slotWidget("c15", "recent", "Последние договоры", 12, 6),
		slotWidget("c16", "scenario", "Быстрый сценарий", 12, 6),
	})

	// Только цифры — крупная сетка KPI.
	kpiOnly := mustLayout("1m", []map[string]any{
		sellerKPI("k1", "Получено", "cash"),
		sellerKPI("k2", "Ваш заработок", "installment_income"),
		sellerKPI("k3", "Доход инвесторов", "investor_income"),
		sellerKPI("k4", "Доход всего", "total_income"),
		sellerKPI("k5", "Вложено инвесторами", "investor_invested"),
		sellerKPI("k6", "Пеня", "penalty_income"),
		sellerKPI("k7", "Платежи", "payments"),
		sellerKPI("k8", "Просрочки", "overdue_payments"),
		sellerKPI("k9", "Новые договоры", "new_contracts"),
		sellerKPI("k10", "Новые клиенты", "new_clients"),
	})

	// Финансовый обзор продавца — деньги + динамика.
	finance := mustLayout("6m", []map[string]any{
		sellerKPI("f1", "Получено", "cash"),
		sellerKPI("f2", "Ваш заработок", "installment_income"),
		sellerKPI("f3", "Доход инвесторов", "investor_income"),
		sellerKPI("f4", "Доход всего", "total_income"),
		sellerSeries("f5", "line", "Доход по месяцам", "total_income", 12, 6),
		sellerSeries("f6", "bar", "Получено по месяцам", "cash", 12, 6),
		sellerSeries("f7", "bar", "Новые договоры по месяцам", "new_contracts", 12, 6),
		sellerSeries("f8", "line", "Просрочки по месяцам", "overdue_payments", 12, 6),
	})

	// Операционный — что делать сегодня.
	ops := mustLayout("1m", []map[string]any{
		sellerKPI("o1", "Просрочки", "overdue_payments"),
		sellerKPI("o2", "Платежи", "payments"),
		sellerKPI("o3", "Новые договоры", "new_contracts"),
		sellerKPI("o4", "Новые клиенты", "new_clients"),
		slotWidget("o5", "ops", "Операции на сегодня", 24, 8),
		slotWidget("o6", "recent", "Последние договоры", 24, 6),
	})

	return []dashboardTemplate{
		{Key: "seller_classic", Name: "Дашборд продавца (классический)", Layout: classic},
		{Key: "seller_kpi", Name: "Только цифры (KPI)", Layout: kpiOnly},
		{Key: "seller_finance", Name: "Финансовый обзор", Layout: finance},
		{Key: "seller_ops", Name: "Операционный (на сегодня)", Layout: ops},
		{Key: "investor_overview", Name: "Обзор инвесторов", Layout: json.RawMessage(overview)},
		{Key: "revenue_analytics", Name: "Аналитика дохода (инвесторы)", Layout: json.RawMessage(revenue)},
		{Key: "empty", Name: "Пустой дашборд", Layout: json.RawMessage(`{"widgets":[]}`)},
	}
}
