package main

import "testing"

func TestSupportReportListFilter(t *testing.T) {
	open := &SupportReport{Status: SupportStatusOpen}
	closed := &SupportReport{Status: SupportStatusClosed}
	resolved := &SupportReport{Status: SupportStatusResolved}

	active := SupportReportListFilter{Mode: "active"}
	if !active.matchesReport(open) || active.matchesReport(closed) || active.matchesReport(resolved) {
		t.Fatal("active filter")
	}

	archive := SupportReportListFilter{Mode: "archive"}
	if archive.matchesReport(open) || !archive.matchesReport(closed) || !archive.matchesReport(resolved) {
		t.Fatal("archive filter")
	}

	byStatus := supportReportListFilterFromQuery("closed")
	if byStatus.Mode != "status" || byStatus.Status != SupportStatusClosed {
		t.Fatalf("status filter: %+v", byStatus)
	}
	if !byStatus.matchesReport(closed) || byStatus.matchesReport(open) {
		t.Fatal("closed status filter")
	}
}
