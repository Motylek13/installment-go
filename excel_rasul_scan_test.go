package main

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func rasulAmtCellPaidByStyle(file *excelize.File, rowIdx, col int) bool {
	cell, _ := excelize.CoordinatesToCellName(col, rowIdx)
	id, _ := file.GetCellStyle(rasulContractsSheet, cell)
	if id == 0 {
		return false
	}
	st, err := file.GetStyle(id)
	if err != nil || st == nil || st.Fill.Type != "pattern" {
		return false
	}
	for _, c := range st.Fill.Color {
		u := strings.ToUpper(strings.TrimSpace(c))
		if u == "" || u == "FFFFFF" {
			continue
		}
		// Excel «Расул»: оплаченные взносы подсвечены (часто FFFFD1, зелёные оттенки).
		if u == "FFFFD1" || strings.HasPrefix(u, "C6EF") || strings.HasPrefix(u, "92D0") || strings.HasPrefix(u, "00B0") {
			return true
		}
	}
	return false
}

func rasulPaidInstallmentCountWithStyle(file *excelize.File, rowIdx int) int {
	n := 0
	for _, col := range rasulInstallmentAmtCols {
		if rasulMoney(file, rasulContractsSheet, rowIdx, col) > 0 || rasulAmtCellPaidByStyle(file, rowIdx, col) {
			n++
		}
	}
	return n
}

func TestRasulScanTermAndPaidMismatches(t *testing.T) {
	path := "/Users/anonymous/Downloads/Расул Работа.xlsx"
	if _, err := os.Stat(path); err != nil {
		t.Skip("sample workbook not available")
	}
	file, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	var mrDateMismatch, stylePaidMore int
	for rowIdx := 4; rowIdx <= 120; rowIdx++ {
		if strings.TrimSpace(rasulCell(file, rasulContractsSheet, rowIdx, 2)) == "" {
			continue
		}
		ext := strings.TrimSpace(rasulCell(file, rasulContractsSheet, rowIdx, 1))
		dates := rasulInstallmentMonthsFromDates(file, rowIdx)
		mr := rasulMRMonths(file, rowIdx)
		if mr >= 1 && dates >= 1 && mr != dates {
			mrDateMismatch++
			t.Logf("R-%s row %d: MR=%d filled dates=%d", ext, rowIdx, mr, dates)
		}
		byMoney := rasulPaidInstallmentCount(file, rowIdx)
		byStyle := rasulPaidInstallmentCountWithStyle(file, rowIdx)
		if byStyle > byMoney {
			stylePaidMore++
			t.Logf("R-%s row %d: paid by amount=%d by style=%d", ext, rowIdx, byMoney, byStyle)
		}
	}
	t.Logf("MR!=dates rows: %d; style-only paid bumps: %d", mrDateMismatch, stylePaidMore)
}

func TestRasulImportAllContractsPaidMatchesExcel(t *testing.T) {
	path := "/Users/anonymous/Downloads/Расул Работа.xlsx"
	if _, err := os.Stat(path); err != nil {
		t.Skip("sample workbook not available")
	}
	file, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	store := &Store{
		Users:     map[string]*User{},
		Merchants: map[string]*Merchant{},
		Investors: map[string]*Investor{},
		Products:  map[string]*Product{},
		Contracts: map[string]*Contract{},
		Schedules: map[string]*ScheduleItem{},
		Payments:  map[string]*Payment{},
	}
	seller := &User{ID: "u1", Role: "seller"}
	store.Users[seller.ID] = seller
	store.Merchants["m1"] = &Merchant{ID: "m1", UserID: seller.ID, Active: true}
	store.importRasulWorkbook(file, seller)

	byNumber := map[string]*Contract{}
	for _, c := range store.Contracts {
		byNumber[c.Number] = c
	}

	for rowIdx := 4; rowIdx <= 120; rowIdx++ {
		if strings.TrimSpace(rasulCell(file, rasulContractsSheet, rowIdx, 2)) == "" {
			continue
		}
		ext := strings.TrimSpace(rasulCell(file, rasulContractsSheet, rowIdx, 1))
		num := fmt.Sprintf("R-%s", ext)
		c := byNumber[num]
		if c == nil {
			continue
		}
		wantTerm := rasulTermMonths(file, rowIdx,
			rasulMoney(file, rasulContractsSheet, rowIdx, 57),
			rasulMoney(file, rasulContractsSheet, rowIdx, 58),
			rasulMoney(file, rasulContractsSheet, rowIdx, 19),
		)
		if c.TermMonths != wantTerm {
			t.Errorf("%s row %d: term_months=%d want %d", num, rowIdx, c.TermMonths, wantTerm)
		}
		wantPaid := rasulPaidInstallmentCount(file, rowIdx)
		gotPaid := 0
		for _, it := range store.scheduleByContractLocked(c.ID) {
			if it.Status == "paid" {
				gotPaid++
			}
		}
		if gotPaid != wantPaid {
			t.Errorf("%s row %d: paid schedule=%d want %d (excel)", num, rowIdx, gotPaid, wantPaid)
		}
	}
}
