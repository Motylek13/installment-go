package main

import (
	"strings"
	"testing"
)

func TestNormalizeReminderChannels(t *testing.T) {
	got := normalizeReminderChannels([]string{"SMS", "telegram", "bad", "sms"})
	want := []string{"sms", "telegram"}
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got %v want %v", got, want)
		}
	}
}

func TestBuildClientReminderMessages(t *testing.T) {
	contract := &Contract{Number: "R-1", TermMonths: 3}
	client := &User{FirstName: "Иван", LastName: "Иванов", Phone: "79001234567"}
	item := &ScheduleItem{InstallmentNumber: 2, DueDate: "2026-06-01", TotalAmount: 940000, Status: "pending"}
	msgs := buildClientReminderMessages("upcoming", contract, client, nil, item, nil, nil, "https://pay.example/abc", "")
	if msgs.SMS == "" || !strings.Contains(msgs.SMS, "R-1") || !strings.Contains(msgs.SMS, "https://pay.example/abc") {
		t.Fatalf("sms: %q", msgs.SMS)
	}
	if msgs.Telegram == "" {
		t.Fatal("expected telegram text")
	}
}

func TestReminderAlreadySent(t *testing.T) {
	s := &Store{ClientReminderLogs: map[string]*ClientReminderLog{}}
	s.logClientReminderLocked("m1", "s1", "sms", "upcoming", "2026-06-01", "sent", "")
	if !s.reminderAlreadySentLocked("m1", "s1", "sms", "upcoming", "2026-06-01") {
		t.Fatal("expected duplicate detection")
	}
}
