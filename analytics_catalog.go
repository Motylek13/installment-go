package main

// analytics_catalog.go — семантический слой (metrics layer) для Dashboard Builder.
// Каталог декларирует разрешённые источники, измерения, меры и агрегаты.
// Query-движок (analytics_query.go) принимает ТОЛЬКО поля из этого каталога —
// это whitelist по построению: произвольный доступ к данным невозможен.

import "net/http"

type AnalyticsField struct {
	Key    string   `json:"key"`
	Label  string   `json:"label"`
	Type   string   `json:"type"` // string | enum | date
	Grains []string `json:"grains,omitempty"`
	Values []string `json:"values,omitempty"`
}

type AnalyticsMeasure struct {
	Key    string   `json:"key"`
	Label  string   `json:"label"`
	Aggs   []string `json:"aggs"`
	Format string   `json:"format"`           // money | number | percent
	Invert bool     `json:"invert,omitempty"` // true => меньше = лучше (рост красный, падение зелёный)
	Hint   string   `json:"hint,omitempty"`   // пояснение «за что отвечает блок» (тултип)
}

type AnalyticsDatasource struct {
	Key        string             `json:"key"`
	Label      string             `json:"label"`
	Dimensions []AnalyticsField   `json:"dimensions"`
	Measures   []AnalyticsMeasure `json:"measures"`
}

type AnalyticsCatalog struct {
	Datasources []AnalyticsDatasource `json:"datasources"`
	Filters     []string              `json:"filters"`
}

func analyticsCatalog() AnalyticsCatalog {
	sumOnly := []string{"sum"}
	moneyAggs := []string{"sum", "avg", "min", "max"}
	numAgg := []string{"sum", "avg", "max"}
	return AnalyticsCatalog{
		Filters: []string{"date_range", "status", "income_mode"},
		Datasources: []AnalyticsDatasource{
			{
				Key:   "seller",
				Label: "Дашборд продавца",
				Dimensions: []AnalyticsField{
					{Key: "month", Label: "Месяц", Type: "date", Grains: []string{"month"}},
				},
				Measures: []AnalyticsMeasure{
					{Key: "cash", Label: "Получено", Aggs: moneyAggs, Format: "money", Hint: "Сумма фактически поступивших платежей от клиентов за выбранный период (тело долга + наценка + пеня)."},
					{Key: "installment_income", Label: "Наценка (ваш заработок)", Aggs: moneyAggs, Format: "money", Hint: "Ваша наценка по оплаченным платежам — чистый доход продавца без доли инвесторов."},
					{Key: "investor_income", Label: "Доход инвесторов", Aggs: moneyAggs, Format: "money", Hint: "Доход, начисленный инвесторам по их доле в оплаченных платежах."},
					{Key: "penalty_income", Label: "Пеня", Aggs: moneyAggs, Format: "money", Hint: "Полученная пеня за просроченные платежи."},
					{Key: "total_income", Label: "Доход всего", Aggs: moneyAggs, Format: "money", Hint: "Суммарный доход за период: ваша наценка + доход инвесторов + пеня."},
					{Key: "investor_invested", Label: "Вложено инвесторами", Aggs: moneyAggs, Format: "money", Hint: "Сумма средств инвесторов, вложенных в договоры за период."},
					{Key: "payments", Label: "Платежи", Aggs: numAgg, Format: "number", Hint: "Количество принятых платежей за период."},
					{Key: "overdue_payments", Label: "Просрочки", Aggs: numAgg, Format: "number", Invert: true, Hint: "Количество просроченных платежей. Чем меньше — тем лучше (снижение показано зелёным)."},
					{Key: "new_contracts", Label: "Новые договоры", Aggs: numAgg, Format: "number", Hint: "Сколько новых договоров рассрочки создано за период."},
					{Key: "new_clients", Label: "Новые клиенты", Aggs: numAgg, Format: "number", Hint: "Сколько новых клиентов добавлено за период."},
				},
			},
			{
				Key:   "earnings",
				Label: "Начисления инвесторам",
				Dimensions: []AnalyticsField{
					{Key: "month", Label: "Месяц", Type: "date", Grains: []string{"month"}},
					{Key: "investor_name", Label: "Инвестор", Type: "string"},
					{Key: "income_mode", Label: "Тип дохода", Type: "enum", Values: []string{InvestorIncomeProfitPercent, InvestorIncomeFixedAmount}},
				},
				Measures: []AnalyticsMeasure{
					{Key: "amount", Label: "Начислено", Aggs: moneyAggs, Format: "money", Hint: "Сумма дохода, начисленного инвесторам по оплаченным платежам."},
					{Key: "count", Label: "Записей", Aggs: []string{"count"}, Format: "number", Hint: "Количество начислений."},
				},
			},
			{
				Key:   "investors",
				Label: "Инвесторы",
				Dimensions: []AnalyticsField{
					{Key: "investor_name", Label: "Инвестор", Type: "string"},
					{Key: "income_mode", Label: "Тип дохода", Type: "enum", Values: []string{InvestorIncomeProfitPercent, InvestorIncomeFixedAmount}},
				},
				Measures: []AnalyticsMeasure{
					{Key: "count", Label: "Инвесторов", Aggs: []string{"count"}, Format: "number", Hint: "Общее количество инвесторов."},
					{Key: "invested_active", Label: "В обороте", Aggs: sumOnly, Format: "money", Hint: "Средства инвесторов, сейчас работающие в активных договорах."},
					{Key: "earned_lifetime", Label: "Заработано", Aggs: sumOnly, Format: "money", Hint: "Суммарный доход, начисленный инвесторам за всё время."},
					{Key: "payouts_total", Label: "Выплачено", Aggs: sumOnly, Format: "money", Hint: "Сумма, фактически выплаченная инвесторам за всё время."},
				},
			},
			{
				Key:   "contracts",
				Label: "Договоры (с инвесторами)",
				Dimensions: []AnalyticsField{
					{Key: "status", Label: "Статус", Type: "enum", Values: []string{"active", "completed", "overdue", "cancelled"}},
				},
				Measures: []AnalyticsMeasure{
					{Key: "count", Label: "Договоров", Aggs: []string{"count"}, Format: "number", Hint: "Количество договоров с участием инвесторов."},
					{Key: "funded", Label: "Профинансировано", Aggs: sumOnly, Format: "money", Hint: "Сумма средств инвесторов, вложенных в эти договоры."},
				},
			},
			{
				Key:   "payouts",
				Label: "Выплаты инвесторам",
				Dimensions: []AnalyticsField{
					{Key: "month", Label: "Месяц", Type: "date", Grains: []string{"month"}},
					{Key: "investor_name", Label: "Инвестор", Type: "string"},
				},
				Measures: []AnalyticsMeasure{
					{Key: "amount", Label: "Сумма выплат", Aggs: moneyAggs, Format: "money", Hint: "Сумма выплат инвесторам за выбранный период."},
					{Key: "count", Label: "Выплат", Aggs: []string{"count"}, Format: "number", Hint: "Количество выплат инвесторам за период."},
				},
			},
		},
	}
}

func (c AnalyticsCatalog) datasource(key string) *AnalyticsDatasource {
	for i := range c.Datasources {
		if c.Datasources[i].Key == key {
			return &c.Datasources[i]
		}
	}
	return nil
}

func (d *AnalyticsDatasource) hasDimension(key string) bool {
	for _, f := range d.Dimensions {
		if f.Key == key {
			return true
		}
	}
	return false
}

func (d *AnalyticsDatasource) measure(key string) *AnalyticsMeasure {
	for i := range d.Measures {
		if d.Measures[i].Key == key {
			return &d.Measures[i]
		}
	}
	return nil
}

func (m *AnalyticsMeasure) allowsAgg(agg string) bool {
	for _, a := range m.Aggs {
		if a == agg {
			return true
		}
	}
	return false
}

func (a *App) handleAnalyticsCatalog(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "GET required")
		return
	}
	writeJSON(w, http.StatusOK, analyticsCatalog())
}
