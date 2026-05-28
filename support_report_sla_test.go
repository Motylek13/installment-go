package main

import (
	"testing"
	"time"
)

func TestSupportSLAState(t *testing.T) {
	now := timeNowTest()
	due := now.Add(2 * time.Hour)
	report := &SupportReport{
		Status:    SupportStatusOpen,
		Priority:  SupportPriorityNormal,
		CreatedAt: now,
		DueAt:     &due,
	}
	if supportSLAState(report, now) != SupportSLAStateWarning {
		t.Fatalf("expected warning, got %s", supportSLAState(report, now))
	}
	past := now.Add(25 * time.Hour)
	if supportSLAState(report, past) != SupportSLAStateBreached {
		t.Fatal("expected breached")
	}
	resp := now.Add(time.Hour)
	report.FirstResponseAt = &resp
	if supportSLAState(report, past) != SupportSLAStateOK {
		t.Fatal("expected ok after response")
	}
}

func timeNowTest() time.Time {
	return parseTimeTest("2026-05-24T10:00:00Z")
}

func parseTimeTest(raw string) time.Time {
	t, _ := time.Parse(time.RFC3339, raw)
	return t.UTC()
}
