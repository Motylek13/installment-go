package main

import (
	"net/http"
	"strconv"
	"testing"
	"time"
)

func TestSellerBootstrapRequiresAuth(t *testing.T) {
	app := newTestApp(t)
	rec := apiRequest(t, app, http.MethodGet, "/api/seller/bootstrap", "", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status %d want 401", rec.Code)
	}
}

func TestSellerBootstrapReturnsSnapshot(t *testing.T) {
	app := newTestApp(t)
	_, _, token := seedSeller(t, app, "seller@test.local")
	rec := apiRequest(t, app, http.MethodGet, "/api/seller/bootstrap?days=3", token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var payload map[string]any
	decodeJSONBody(t, rec, &payload)
	for _, key := range []string{"merchants", "stats", "notifications", "subscription", "monthly_analytics", "recent_contracts", "recent_clients", "clients_count"} {
		if _, ok := payload[key]; !ok {
			t.Fatalf("missing key %q in bootstrap", key)
		}
	}
	if payload["slim"] != true {
		t.Fatalf("expected slim bootstrap")
	}
}

func TestMFASetupAuthenticated(t *testing.T) {
	app := newTestApp(t)
	_, _, token := seedSeller(t, app, "mfa@test.local")
	rec := apiRequest(t, app, http.MethodPost, "/api/auth/mfa/setup", token, map[string]any{})
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var payload map[string]any
	decodeJSONBody(t, rec, &payload)
	if payload["secret"] == nil || payload["secret"] == "" {
		t.Fatal("expected secret in mfa setup response")
	}
}

func TestStatsOverviewReadOnlyNoError(t *testing.T) {
	app := newTestApp(t)
	_, _, token := seedSeller(t, app, "stats@test.local")
	rec := apiRequest(t, app, http.MethodGet, "/api/stats/overview", token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	rec2 := apiRequest(t, app, http.MethodGet, "/api/stats/overview", token, nil)
	if rec2.Code != http.StatusOK {
		t.Fatalf("second stats call status %d", rec2.Code)
	}
}

func TestMerchantMembersList(t *testing.T) {
	app := newTestApp(t)
	_, merchant, token := seedSeller(t, app, "team@test.local")
	rec := apiRequest(t, app, http.MethodGet, "/api/merchants/"+merchant.ID+"/members", token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var members []map[string]any
	decodeJSONBody(t, rec, &members)
	if len(members) == 0 || members[0]["role"] != "owner" {
		t.Fatalf("expected owner member, got %+v", members)
	}
}

func TestContractsPaginatedInMemory(t *testing.T) {
	app := newTestApp(t)
	_, merchant, token := seedSeller(t, app, "page@test.local")
	now := time.Now().UTC()
	app.store.mu.Lock()
	for i := 0; i < 5; i++ {
		id := newID()
			seller := app.store.Users[merchant.UserID]
		app.store.Contracts[id] = &Contract{
			ID:         id,
			Number:     "C-PAGE-" + strconv.Itoa(i),
			MerchantID: merchant.ID,
			ClientID:   seller.ID,
			Status:     "active",
			CreatedAt:  now,
			UpdatedAt:  now,
		}
	}
	_ = app.store.saveLocked()
	app.store.mu.Unlock()

	rec := apiRequest(t, app, http.MethodGet, "/api/contracts?paginated=1&page=1&limit=2", token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var page contractPageResult
	decodeJSONBody(t, rec, &page)
	if page.Total < 5 || len(page.Items) != 2 {
		t.Fatalf("want total>=5 items=2 got total=%d items=%d", page.Total, len(page.Items))
	}
}

func TestHealthReady(t *testing.T) {
	app := newTestApp(t)
	rec := apiRequest(t, app, http.MethodGet, "/health/ready", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var payload map[string]any
	decodeJSONBody(t, rec, &payload)
	if payload["status"] != "ready" {
		t.Fatalf("expected ready status got %+v", payload)
	}
}

func TestClientsPaginated(t *testing.T) {
	app := newTestApp(t)
	seller, _, token := seedSeller(t, app, "clients-page@test.local")
	now := time.Now().UTC()
	app.store.mu.Lock()
	app.store.ensureClientScopeMaps()
	for i := 0; i < 4; i++ {
		id := newID()
		app.store.Users[id] = &User{
			ID:        id,
			Role:      "buyer",
			Email:     "buyer" + strconv.Itoa(i) + "@test.local",
			FirstName: "Buyer",
			LastName:  strconv.Itoa(i),
			IsTest:    true,
			CreatedAt: now,
			UpdatedAt: now,
		}
		linkID := newID()
		app.store.SellerClientLinks[linkID] = &SellerClientLink{
			ID:        linkID,
			SellerID:  seller.ID,
			ClientID:  id,
			Scope:     clientScopePrivate,
			CreatedAt: now,
			UpdatedAt: now,
		}
	}
	_ = app.store.saveLocked()
	app.store.mu.Unlock()

	rec := apiRequest(t, app, http.MethodGet, "/api/clients?paginated=1&page=1&limit=2", token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var page clientPageResult
	decodeJSONBody(t, rec, &page)
	if page.Total < 4 || len(page.Items) != 2 {
		t.Fatalf("want total>=4 items=2 got total=%d items=%d", page.Total, len(page.Items))
	}
}

func TestSellerSearchAPI(t *testing.T) {
	app := newTestApp(t)
	seller, merchant, token := seedSeller(t, app, "search@test.local")
	now := time.Now().UTC()
	app.store.mu.Lock()
	app.store.ensureClientScopeMaps()
	clientID := newID()
	app.store.Users[clientID] = &User{
		ID:        clientID,
		Role:      "buyer",
		Email:     "unique-buyer@test.local",
		FirstName: "Unique",
		LastName:  "Buyer",
		IsTest:    true,
		CreatedAt: now,
		UpdatedAt: now,
	}
	linkID := newID()
	app.store.SellerClientLinks[linkID] = &SellerClientLink{
		ID: linkID, SellerID: seller.ID, ClientID: clientID,
		Scope: clientScopePrivate, CreatedAt: now, UpdatedAt: now,
	}
	contractID := newID()
	app.store.Contracts[contractID] = &Contract{
		ID: contractID, Number: "R-SEARCH-99", MerchantID: merchant.ID,
		ClientID: clientID, Status: "active", CreatedAt: now, UpdatedAt: now,
	}
	_ = app.store.saveLocked()
	app.store.mu.Unlock()

	rec := apiRequest(t, app, http.MethodGet, "/api/search?q=unique", token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rec.Code, rec.Body.String())
	}
	var payload sellerSearchResult
	decodeJSONBody(t, rec, &payload)
	if len(payload.Clients) == 0 {
		t.Fatal("expected client search hit")
	}
	rec2 := apiRequest(t, app, http.MethodGet, "/api/search?q=R-SEARCH", token, nil)
	if rec2.Code != http.StatusOK {
		t.Fatalf("contracts search status %d", rec2.Code)
	}
	decodeJSONBody(t, rec2, &payload)
	if len(payload.Contracts) == 0 {
		t.Fatal("expected contract search hit")
	}
}

func TestEventsRecentAfterPayment(t *testing.T) {
	app := newTestApp(t)
	user, merchant, token := seedSeller(t, app, "events@test.local")
	now := time.Now().UTC()
	app.store.mu.Lock()
	contract := &Contract{
		ID:           newID(),
		Number:       "C-TEST-1",
		MerchantID:   merchant.ID,
		ClientID:     user.ID,
		Status:       "active",
		TotalAmount:  100000,
		Remaining:    100000,
		Currency:     "RUB",
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	app.store.Contracts[contract.ID] = contract
	item := &ScheduleItem{
		ID:                newID(),
		ContractID:        contract.ID,
		InstallmentNumber: 1,
		DueDate:           now.Format("2006-01-02"),
		TotalAmount:       100000,
		Status:            "pending",
	}
	app.store.Schedules[item.ID] = item
	app.store.mu.Unlock()

	app.publishSellerEvent(user.ID, "payment.completed", map[string]any{"contract_id": contract.ID})
	rec := apiRequest(t, app, http.MethodGet, "/api/events/recent", token, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var payload map[string]any
	decodeJSONBody(t, rec, &payload)
	events, _ := payload["events"].([]any)
	if len(events) == 0 {
		t.Fatal("expected at least one event")
	}
}
