package main

import "testing"

func TestParseTelegramAllowedIDs(t *testing.T) {
	got := parseTelegramAllowedIDs(" 111 , 222;111 ,333 ")
	want := []string{"111", "222", "333"}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
}

func TestTelegramAllowedIDsContains(t *testing.T) {
	ids := []string{"42", "99"}
	if !telegramAllowedIDsContains(ids, 42) {
		t.Fatal("expected 42 allowed")
	}
	if telegramAllowedIDsContains(ids, 43) {
		t.Fatal("expected 43 denied")
	}
}

func TestFormatTelegramUserID(t *testing.T) {
	if formatTelegramUserID(79001234567) != "79001234567" {
		t.Fatalf("unexpected id: %q", formatTelegramUserID(79001234567))
	}
}
