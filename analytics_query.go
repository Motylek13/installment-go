package main

// analytics_query.go — универсальный query-движок поверх in-memory store.
// Безопасность: НЕТ raw SQL, все поля валидируются по каталогу (whitelist),
// все данные company-scoped (через store-методы доступа). Движок строит
// «плоские факты» по источнику, затем фильтрует → группирует → агрегирует.

import (
	"net/http"
	"sort"
	"strings"
)

type analyticsDimReq struct {
	Field string `json:"field"`
	Grain string `json:"grain,omitempty"`
}

type analyticsMeasureReq struct {
	Field string `json:"field"`
	Agg   string `json:"agg"`
}

type analyticsFilterReq struct {
	Field string `json:"field"`
	Op    string `json:"op"`
	Value any    `json:"value"`
}

type AnalyticsQuery struct {
	Datasource string                `json:"datasource"`
	Dimensions []analyticsDimReq     `json:"dimensions"`
	Measures   []analyticsMeasureReq `json:"measures"`
	Filters    []analyticsFilterReq  `json:"filters"`
	OrderBy    []struct {
		Field string `json:"field"`
		Dir   string `json:"dir"`
	} `json:"order_by"`
	Limit int `json:"limit"`
}

type AnalyticsResult struct {
	Dimensions []string         `json:"dimensions"`
	Measures   []string         `json:"measures"`
	Rows       []map[string]any `json:"rows"`
}

type factRow struct {
	dims map[string]string
	nums map[string]float64
}

// ── Fact builders (company-scoped) ─────────────────────────────────────────

func (s *Store) buildAnalyticsFacts(datasource string, user *User) []factRow {
	switch datasource {
	case "seller":
		return s.factsSeller(user)
	case "earnings":
		return s.factsEarnings(user)
	case "investors":
		return s.factsInvestors(user)
	case "contracts":
		return s.factsContracts(user)
	case "payouts":
		return s.factsPayouts(user)
	}
	return nil
}

func (s *Store) factsSeller(user *User) []factRow {
	monthly := s.sellerMonthlyAnalyticsLocked(user, 24)
	out := make([]factRow, 0, len(monthly))
	for _, m := range monthly {
		month, _ := m["month"].(string)
		nums := map[string]float64{}
		for _, k := range []string{"cash", "investor_income", "installment_income", "penalty_income", "total_income", "investor_invested"} {
			if v, ok := m[k].(Money); ok {
				nums[k] = float64(v)
			}
		}
		for _, k := range []string{"payments", "overdue_payments", "new_contracts", "active_contracts", "new_clients"} {
			if v, ok := m[k].(int); ok {
				nums[k] = float64(v)
			}
		}
		out = append(out, factRow{dims: map[string]string{"month": month}, nums: nums})
	}
	return out
}

func (s *Store) factsEarnings(user *User) []factRow {
	out := []factRow{}
	for _, inv := range s.Investors {
		if !s.investorAccessibleLocked(user, inv) {
			continue
		}
		mode := inv.IncomeMode
		if mode == "" {
			mode = InvestorIncomeProfitPercent
		}
		accrued := s.aggregateInvestorEarningsLocked(user, inv.ID)
		for _, row := range accrued.ByMonth {
			out = append(out, factRow{
				dims: map[string]string{"month": row.Month, "investor_name": inv.Name, "income_mode": mode},
				nums: map[string]float64{"amount": float64(row.Amount), "count": 1},
			})
		}
	}
	return out
}

func (s *Store) factsInvestors(user *User) []factRow {
	out := []factRow{}
	for _, inv := range s.Investors {
		if !s.investorAccessibleLocked(user, inv) {
			continue
		}
		mode := inv.IncomeMode
		if mode == "" {
			mode = InvestorIncomeProfitPercent
		}
		payouts, _ := s.investorPayoutTotalsLocked(inv.ID)
		out = append(out, factRow{
			dims: map[string]string{"investor_name": inv.Name, "income_mode": mode},
			nums: map[string]float64{
				"count":           1,
				"invested_active": float64(s.investorActiveExposureLocked(inv.ID)),
				"earned_lifetime": float64(s.investorEarnedLifetimeLocked(inv)),
				"payouts_total":   float64(payouts),
			},
		})
	}
	return out
}

func (s *Store) factsContracts(user *User) []factRow {
	out := []factRow{}
	for _, c := range s.Contracts {
		if !s.userOwnsMerchantLocked(user, c.MerchantID) {
			continue
		}
		allocs := normalizedContractInvestorAllocations(c)
		if len(allocs) == 0 {
			continue
		}
		var funded Money
		for _, a := range allocs {
			funded += a.Amount
		}
		status := c.Status
		if status == "" {
			status = "active"
		}
		out = append(out, factRow{
			dims: map[string]string{"status": status},
			nums: map[string]float64{"count": 1, "funded": float64(funded)},
		})
	}
	return out
}

func (s *Store) factsPayouts(user *User) []factRow {
	out := []factRow{}
	investorName := map[string]string{}
	for _, inv := range s.Investors {
		investorName[inv.ID] = inv.Name
	}
	for _, p := range s.InvestorPayouts {
		inv := s.Investors[p.InvestorID]
		if inv == nil || !s.investorAccessibleLocked(user, inv) {
			continue
		}
		out = append(out, factRow{
			dims: map[string]string{
				"month":         p.CreatedAt.UTC().Format("2006-01"),
				"investor_name": investorName[p.InvestorID],
			},
			nums: map[string]float64{"amount": float64(p.Amount), "count": 1},
		})
	}
	return out
}

// ── Validation + execution ──────────────────────────────────────────────────

func (q *AnalyticsQuery) validate(cat AnalyticsCatalog) (string, *AnalyticsDatasource) {
	ds := cat.datasource(q.Datasource)
	if ds == nil {
		return "неизвестный источник данных", nil
	}
	for _, d := range q.Dimensions {
		if !ds.hasDimension(d.Field) {
			return "недопустимое измерение: " + d.Field, nil
		}
	}
	if len(q.Measures) == 0 {
		return "нужна хотя бы одна мера", nil
	}
	for _, m := range q.Measures {
		def := ds.measure(m.Field)
		if def == nil {
			return "недопустимая мера: " + m.Field, nil
		}
		agg := m.Agg
		if m.Field == "count" {
			agg = "count"
		}
		if !def.allowsAgg(agg) {
			return "недопустимая агрегация для " + m.Field, nil
		}
	}
	return "", ds
}

func filterMatches(f analyticsFilterReq, row factRow) bool {
	if f.Field == "date_range" {
		m := row.dims["month"]
		if m == "" {
			return true // у источника нет месяца — фильтр не применяется
		}
		arr, ok := f.Value.([]any)
		if !ok || len(arr) != 2 {
			return true
		}
		from, _ := arr[0].(string)
		to, _ := arr[1].(string)
		fromM := monthOf(from)
		toM := monthOf(to)
		if fromM != "" && m < fromM {
			return false
		}
		if toM != "" && m > toM {
			return false
		}
		return true
	}
	// Обобщённое равенство по любому измерению (status, income_mode,
	// investor_name, month…). Если у источника нет этого измерения — фильтр
	// не применяется (cross-filter затрагивает только релевантные виджеты).
	val, ok := row.dims[f.Field]
	if !ok {
		return true
	}
	want, _ := f.Value.(string)
	if strings.TrimSpace(want) == "" {
		return true
	}
	return val == want
}

func monthOf(date string) string {
	date = strings.TrimSpace(date)
	if len(date) >= 7 {
		return date[:7]
	}
	return date
}

func aggregate(agg string, values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	switch agg {
	case "count":
		return float64(len(values))
	case "avg":
		var sum float64
		for _, v := range values {
			sum += v
		}
		return sum / float64(len(values))
	case "min":
		m := values[0]
		for _, v := range values {
			if v < m {
				m = v
			}
		}
		return m
	case "max":
		m := values[0]
		for _, v := range values {
			if v > m {
				m = v
			}
		}
		return m
	default: // sum
		var sum float64
		for _, v := range values {
			sum += v
		}
		return sum
	}
}

func (a *App) runAnalyticsQuery(q AnalyticsQuery, user *User) (AnalyticsResult, string) {
	cat := analyticsCatalog()
	msg, _ := q.validate(cat)
	if msg != "" {
		return AnalyticsResult{}, msg
	}

	a.store.mu.RLock()
	facts := a.store.buildAnalyticsFacts(q.Datasource, user)
	a.store.mu.RUnlock()

	// filter
	filtered := facts[:0:0]
	for _, row := range facts {
		ok := true
		for _, f := range q.Filters {
			if !filterMatches(f, row) {
				ok = false
				break
			}
		}
		if ok {
			filtered = append(filtered, row)
		}
	}

	dimKeys := make([]string, 0, len(q.Dimensions))
	for _, d := range q.Dimensions {
		dimKeys = append(dimKeys, d.Field)
	}
	measureKeys := make([]string, 0, len(q.Measures))
	for _, m := range q.Measures {
		measureKeys = append(measureKeys, m.Field)
	}

	// group
	type bucket struct {
		dims map[string]string
		vals map[string][]float64
	}
	order := []string{}
	groups := map[string]*bucket{}
	for _, row := range filtered {
		parts := make([]string, len(dimKeys))
		dims := map[string]string{}
		for i, dk := range dimKeys {
			parts[i] = row.dims[dk]
			dims[dk] = row.dims[dk]
		}
		key := strings.Join(parts, "\x1f")
		b := groups[key]
		if b == nil {
			b = &bucket{dims: dims, vals: map[string][]float64{}}
			groups[key] = b
			order = append(order, key)
		}
		for _, m := range q.Measures {
			b.vals[m.Field] = append(b.vals[m.Field], row.nums[m.Field])
		}
	}

	rows := make([]map[string]any, 0, len(order))
	for _, key := range order {
		b := groups[key]
		out := map[string]any{}
		for _, dk := range dimKeys {
			out[dk] = b.dims[dk]
		}
		for _, m := range q.Measures {
			agg := m.Agg
			if m.Field == "count" {
				agg = "count"
			}
			out[m.Field] = aggregate(agg, b.vals[m.Field])
		}
		rows = append(rows, out)
	}

	// order by
	if len(q.OrderBy) > 0 {
		ob := q.OrderBy[0]
		desc := strings.EqualFold(ob.Dir, "desc")
		sort.SliceStable(rows, func(i, j int) bool {
			return lessAny(rows[i][ob.Field], rows[j][ob.Field], desc)
		})
	} else if len(dimKeys) > 0 {
		dk := dimKeys[0]
		sort.SliceStable(rows, func(i, j int) bool {
			return toStr(rows[i][dk]) < toStr(rows[j][dk])
		})
	}

	if q.Limit > 0 && len(rows) > q.Limit {
		rows = rows[:q.Limit]
	}
	return AnalyticsResult{Dimensions: dimKeys, Measures: measureKeys, Rows: rows}, ""
}

func toStr(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func lessAny(a, b any, desc bool) bool {
	af, aok := a.(float64)
	bf, bok := b.(float64)
	if aok && bok {
		if desc {
			return af > bf
		}
		return af < bf
	}
	if desc {
		return toStr(a) > toStr(b)
	}
	return toStr(a) < toStr(b)
}

// ── HTTP handlers ─────────────────────────────────────────────────────────

func (a *App) handleAnalyticsQuery(w http.ResponseWriter, r *http.Request, user *User) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	var q AnalyticsQuery
	if !decode(w, r, &q) {
		return
	}
	res, msg := a.runAnalyticsQuery(q, user)
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (a *App) handleAnalyticsQueryBatch(w http.ResponseWriter, r *http.Request, user *User) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "POST required")
		return
	}
	var body struct {
		Queries []AnalyticsQuery `json:"queries"`
	}
	if !decode(w, r, &body) {
		return
	}
	if len(body.Queries) > 60 {
		writeError(w, http.StatusBadRequest, "слишком много запросов в batch (макс. 60)")
		return
	}
	results := make([]map[string]any, 0, len(body.Queries))
	for _, q := range body.Queries {
		res, msg := a.runAnalyticsQuery(q, user)
		if msg != "" {
			results = append(results, map[string]any{"error": msg})
			continue
		}
		results = append(results, map[string]any{"result": res})
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

func (a *App) handleAnalytics(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	// parts = ["api","analytics",<sub>,...]
	if len(parts) < 3 {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	switch parts[2] {
	case "catalog":
		a.handleAnalyticsCatalog(w, r)
	case "query":
		if len(parts) >= 4 && parts[3] == "batch" {
			a.handleAnalyticsQueryBatch(w, r, user)
			return
		}
		a.handleAnalyticsQuery(w, r, user)
	default:
		writeError(w, http.StatusNotFound, "not found")
	}
}
