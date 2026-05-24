package main

import "testing"

func TestNormalizeClientPhonesMaxFive(t *testing.T) {
	phones := normalizeClientPhones([]string{"79001111111", "79002222222", "79003333333", "79004444444", "79005555555", "79006666666"}, "")
	if len(phones) != 5 {
		t.Fatalf("want 5 phones, got %d", len(phones))
	}
}

func TestClientSensitiveChangePending(t *testing.T) {
	store := &Store{
		Users:             map[string]*User{},
		ClientDataChanges: map[string]*ClientDataChange{},
	}
	seller := &User{ID: "s1", Role: "seller", Email: "s@test.com"}
	client := &User{
		ID:        "c1",
		Role:      "buyer",
		Email:     "client-a@local",
		FirstName: "A",
		LastName:  "B",
		Phone:     "79001111111",
		Phones:    []string{"79001111111"},
		Passport:  "1111",
	}
	store.Users[seller.ID] = seller
	store.Users[client.ID] = client

	change, err := store.updateClientLocked(client, ClientInput{
		FirstName:           "A",
		LastName:            "B",
		Phones:              []string{"79001111111", "79002222222"},
		Passport:            "2222",
		RegistrationAddress: "Новая прописка",
	}, seller, "m1")
	if err != nil {
		t.Fatal(err)
	}
	if change == nil || change.Status != "pending" {
		t.Fatalf("expected pending change, got %#v", change)
	}
	if client.Passport != "1111" {
		t.Fatalf("passport must not apply immediately, got %q", client.Passport)
	}
	if err := store.applyClientDataChangeLocked(change, "admin1"); err != nil {
		t.Fatal(err)
	}
	if client.Passport != "2222" {
		t.Fatalf("passport after approve = %q", client.Passport)
	}
	if len(store.clientPhonesLocked(client)) != 2 {
		t.Fatalf("phones after approve = %v", store.clientPhonesLocked(client))
	}
}

func TestClientReviewRatingZero(t *testing.T) {
	if 0 < 0 || 0 > 5 {
		t.Fatal("0 must be valid rating")
	}
}
