package main

import (
	"testing"
	"time"
)

func seedInvestor(app *App, merchantID, name, mode string, exposure Money) {
	now := time.Now().UTC()
	inv := &Investor{
		ID:         newID(),
		MerchantID: merchantID,
		Name:       name,
		IncomeMode: mode,
		Balance:    exposure,
		IsTest:     true,
		CreatedAt:  now,
		UpdatedAt:  now,
	}
	app.store.Investors[inv.ID] = inv
}

func TestAnalyticsValidateRejectsUnknownFields(t *testing.T) {
	cat := analyticsCatalog()
	cases := []AnalyticsQuery{
		{Datasource: "nope", Measures: []analyticsMeasureReq{{Field: "count"}}},
		{Datasource: "investors", Dimensions: []analyticsDimReq{{Field: "evil"}}, Measures: []analyticsMeasureReq{{Field: "count"}}},
		{Datasource: "investors", Measures: []analyticsMeasureReq{{Field: "secret_salary", Agg: "sum"}}},
		{Datasource: "investors", Measures: []analyticsMeasureReq{{Field: "invested_active", Agg: "median"}}},
		{Datasource: "investors"}, // no measures
	}
	for i, q := range cases {
		if msg, _ := q.validate(cat); msg == "" {
			t.Errorf("case %d: expected rejection, got pass", i)
		}
	}
	ok := AnalyticsQuery{
		Datasource: "investors",
		Dimensions: []analyticsDimReq{{Field: "income_mode"}},
		Measures:   []analyticsMeasureReq{{Field: "invested_active", Agg: "sum"}, {Field: "count"}},
	}
	if msg, _ := ok.validate(cat); msg != "" {
		t.Fatalf("valid query rejected: %s", msg)
	}
}

func TestAnalyticsInvestorsQuery(t *testing.T) {
	app := newTestApp(t)
	user, merchant, _ := seedSeller(t, app, "")
	app.store.mu.Lock()
	seedInvestor(app, merchant.ID, "Фонд А", InvestorIncomeProfitPercent, 100000)
	seedInvestor(app, merchant.ID, "Фонд Б", InvestorIncomeProfitPercent, 50000)
	seedInvestor(app, merchant.ID, "Фонд В", InvestorIncomeFixedAmount, 30000)
	app.store.mu.Unlock()

	// total count, no grouping
	res, msg := app.runAnalyticsQuery(AnalyticsQuery{
		Datasource: "investors",
		Measures:   []analyticsMeasureReq{{Field: "count"}},
	}, user)
	if msg != "" {
		t.Fatalf("query error: %s", msg)
	}
	if len(res.Rows) != 1 || res.Rows[0]["count"].(float64) != 3 {
		t.Fatalf("expected count=3, got %+v", res.Rows)
	}

	// group by income_mode
	res2, msg2 := app.runAnalyticsQuery(AnalyticsQuery{
		Datasource: "investors",
		Dimensions: []analyticsDimReq{{Field: "income_mode"}},
		Measures:   []analyticsMeasureReq{{Field: "count"}},
		OrderBy: []struct {
			Field string `json:"field"`
			Dir   string `json:"dir"`
		}{{Field: "income_mode", Dir: "asc"}},
	}, user)
	if msg2 != "" {
		t.Fatalf("group query error: %s", msg2)
	}
	if len(res2.Rows) != 2 {
		t.Fatalf("expected 2 groups, got %d: %+v", len(res2.Rows), res2.Rows)
	}
	byMode := map[string]float64{}
	for _, row := range res2.Rows {
		byMode[row["income_mode"].(string)] = row["count"].(float64)
	}
	if byMode[InvestorIncomeProfitPercent] != 2 || byMode[InvestorIncomeFixedAmount] != 1 {
		t.Fatalf("unexpected group counts: %+v", byMode)
	}
}
