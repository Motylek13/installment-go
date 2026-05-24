package main

import (
	"fmt"
	"testing"
)

func TestUpsertGuarantorForContract(t *testing.T) {
	store := &Store{Guarantors: map[string]*Guarantor{}, Contracts: map[string]*Contract{}}
	cid := "c1"
	store.Contracts[cid] = &Contract{ID: cid, Number: "R-1"}

	g, err := store.upsertGuarantorForContractLocked(cid, GuarantorInput{
		FirstName: "Иван",
		LastName:  "Иванов",
		Phone:     "79001234567",
		Passport:  "1234 567890",
	})
	if err != nil || g == nil {
		t.Fatalf("upsert: %#v err=%v", g, err)
	}
	if store.guarantorByContractIDLocked(cid) == nil {
		t.Fatal("guarantor not found")
	}
	if g.Phone != "79001234567" {
		t.Fatalf("phone %q", g.Phone)
	}
}

func TestGuarantorMaxPhones(t *testing.T) {
	store := &Store{Guarantors: map[string]*Guarantor{}, Contracts: map[string]*Contract{}}
	cid := "c2"
	store.Contracts[cid] = &Contract{ID: cid}
	phones := make([]string, 6)
	for i := range phones {
		phones[i] = fmt.Sprintf("7900000000%d", i)
	}
	_, err := store.upsertGuarantorForContractLocked(cid, GuarantorInput{
		FirstName: "A",
		LastName:  "B",
		Phones:    phones,
	})
	if err == nil {
		t.Fatal("expected error for 6 phones")
	}
}

func TestSplitPersonName(t *testing.T) {
	first, last := splitPersonName("Петров Петр Сергеевич")
	if first != "Петров" || last != "Петр Сергеевич" {
		t.Fatalf("got %q %q", first, last)
	}
}
