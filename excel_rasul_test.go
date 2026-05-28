package main

import (
	"math"
	"os"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestIsRasulWorkbook(t *testing.T) {
	path := "/Users/anonymous/Downloads/Расул Работа.xlsx"
	if _, err := os.Stat(path); err != nil {
		t.Skip("sample workbook not available")
	}
	file, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if !isRasulWorkbook(file) {
		t.Fatal("expected rasul workbook detection")
	}
}

func TestRasulScheduleVsPaidCounts(t *testing.T) {
	path := "/Users/anonymous/Downloads/Расул Работа.xlsx"
	if _, err := os.Stat(path); err != nil {
		t.Skip("sample workbook not available")
	}
	file, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if got := rasulInstallmentMonthsFromDates(file, 46); got != 3 {
		t.Fatalf("row 46 schedule slots: got %d want 3", got)
	}
	if got := rasulPaidInstallmentCount(file, 46); got != 0 {
		t.Fatalf("row 46 paid slots: got %d want 0", got)
	}
	if got := rasulInstallmentMonthsFromDates(file, 11); got != 5 {
		t.Fatalf("row 11 schedule slots: got %d want 5", got)
	}
	if got := rasulPaidInstallmentCount(file, 11); got != 5 {
		t.Fatalf("row 11 paid slots: got %d want 5", got)
	}
}

func TestRasulTermMonthsContract43ExcelRow(t *testing.T) {
	path := "/Users/anonymous/Downloads/Расул Работа.xlsx"
	if _, err := os.Stat(path); err != nil {
		t.Skip("sample workbook not available")
	}
	file, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	const rowIdx = 46
	dates := rasulInstallmentMonthsFromDates(file, rowIdx)
	if dates != 3 {
		t.Fatalf("installment dates count: got %d want 3", dates)
	}
	mr := rasulMRMonths(file, rowIdx)
	if mr != 3 {
		t.Fatalf("MR column: got %d want 3", mr)
	}
	term := rasulTermMonths(file, rowIdx, rasulMoney(file, rasulContractsSheet, rowIdx, 57), rasulMoney(file, rasulContractsSheet, rowIdx, 58), rasulMoney(file, rasulContractsSheet, rowIdx, 19))
	if term != 3 {
		t.Fatalf("term months: got %d want 3", term)
	}
	due := rasulInstallmentDueDates(file, rowIdx)
	if len(due) != 3 {
		t.Fatalf("due dates: got %d want 3", len(due))
	}
}

func TestRasulFixTotalAmountIfFullPriceStored(t *testing.T) {
	contract := &Contract{
		DownPayment: Money(240000),
		TotalAmount: Money(4940000),
	}
	product := &Product{Cost: Money(4300000), Price: Money(5180000)}
	if !rasulFixTotalAmountIfFullPriceStored(contract, product) {
		t.Fatal("expected fix when total_amount holds col-57 price")
	}
	if contract.TotalAmount != Money(4700000) {
		t.Fatalf("total_amount %d want 4700000 (49400−2400)", contract.TotalAmount)
	}
	selling := rasulFullSellingPrice(contract, product)
	if selling != Money(4940000) {
		t.Fatalf("selling %d want 4940000", selling)
	}
	if pct := rasulCostMarkupPercent(product.Cost, selling); math.Abs(pct-14.9) > 1 {
		t.Fatalf("markup on cost %.2f want ~15%%", pct)
	}
}

func TestRasulFixTotalAmountSkipsCorrectRemainder(t *testing.T) {
	contract := &Contract{
		DownPayment: Money(2000000),
		TotalAmount: Money(2940000),
	}
	product := &Product{Cost: Money(4300000)}
	if rasulFixTotalAmountIfFullPriceStored(contract, product) {
		t.Fatal("should not change correct installment remainder")
	}
}

func TestRasulCanonicalSellingPriceFixes51800Catalog(t *testing.T) {
	contract := &Contract{
		DownPayment:    Money(2000000),
		TotalAmount:    Money(2940000),
		TermMonths:     3,
		InterestRate:   15,
	}
	product := &Product{
		Cost:             Money(4300000),
		Price:            Money(5180000),
		InstallmentTerms: []ProductTerm{{Months: 3, MarkupPercent: 15}},
	}
	if got := rasulCanonicalSellingPrice(contract, product); got != Money(4940000) {
		t.Fatalf("canonical selling %d want 4940000 (col 57), not 51800", got)
	}
	contract.TotalAmount = Money(5180000)
	gotInflated := rasulCanonicalSellingPrice(contract, product)
	if gotInflated >= Money(5180000) {
		t.Fatalf("inflated deal must not return 51800, got %d", gotInflated)
	}
	if pct := rasulCostMarkupPercent(product.Cost, gotInflated); pct < 12 || pct > 17 {
		t.Fatalf("selling %d markup %.2f%% want ~15%% on cost", gotInflated, pct)
	}
}

func TestRasulSellingPriceNotInflatedByWrongSchedule(t *testing.T) {
	contract := &Contract{
		DownPayment:    Money(2000000),
		TotalAmount:    Money(2940000),
		MonthlyPayment: Money(940000),
		TermMonths:     3,
	}
	product := &Product{Cost: Money(4300000), Price: Money(4940000)}
	// График с завышенным платежом (как после старого calculateTerms): 10600×3 + 20000 = 51800.
	wrongHint := Money(1060000)
	if got := rasulSellingPriceForReconcile(contract, product, wrongHint); got != Money(4940000) {
		t.Fatalf("selling %d want 4940000 (col 57), not inflated from schedule", got)
	}
}

func TestCalculateTermsUsesCostMarkupNotDouble(t *testing.T) {
	product := &Product{
		Price:                Money(4940000),
		Cost:                 Money(4300000),
		MinInstallmentPeriod: 3,
		MaxInstallmentPeriod: 3,
	}
	terms, err := calculateTerms(product, 3, Money(2000000), 15, true)
	if err != nil {
		t.Fatal(err)
	}
	if terms.TotalAmount != Money(2940000) {
		t.Fatalf("total_amount %d want 2940000 (49400−20000)", terms.TotalAmount)
	}
	if terms.Commission != Money(640000) {
		t.Fatalf("commission %d want 640000 (29400−23000)", terms.Commission)
	}
	if terms.MonthlyPayment != Money(980000) && terms.MonthlyPayment != Money(980001) {
		t.Fatalf("monthly %d want ~980000 (29400/3)", terms.MonthlyPayment)
	}
}

func TestRasulDeriveDealAmountsContract43(t *testing.T) {
	amounts := rasulDeriveDealAmounts(4300000, 4940000, 2000000, 3)
	if amounts.SellingPrice != 4940000 {
		t.Fatalf("selling price: got %d want 4940000", amounts.SellingPrice)
	}
	if amounts.TotalInstallment != 2940000 {
		t.Fatalf("installment total: got %d want 2940000 (49400−20000)", amounts.TotalInstallment)
	}
	if pct := rasulCostMarkupPercent(4300000, 4940000); math.Abs(pct-14.9) > 1 {
		t.Fatalf("cost markup: got %.2f%% want ~15%%", pct)
	}
}

func TestRasulDeriveDealAmountsTypical50(t *testing.T) {
	amounts := rasulDeriveDealAmounts(4700000, 5640000, 940000, 5)
	if amounts.TotalInstallment != 4700000 {
		t.Fatalf("installment total: got %d want 4700000 (56400−9400)", amounts.TotalInstallment)
	}
}

func TestRasulTermMonthsUsesMRWhenMoreThanDates(t *testing.T) {
	path := "/Users/anonymous/Downloads/Расул Работа.xlsx"
	if _, err := os.Stat(path); err != nil {
		t.Skip("sample workbook not available")
	}
	file, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	// Ищем строку, где МР > числа заполненных дат (если есть).
	for rowIdx := 4; rowIdx <= 120; rowIdx++ {
		if rasulCell(file, rasulContractsSheet, rowIdx, 2) == "" {
			continue
		}
		dates := rasulInstallmentMonthsFromDates(file, rowIdx)
		mr := rasulMRMonths(file, rowIdx)
		if mr > dates && dates >= 1 {
			term := rasulTermMonths(file, rowIdx,
				rasulMoney(file, rasulContractsSheet, rowIdx, 57),
				rasulMoney(file, rasulContractsSheet, rowIdx, 58),
				rasulMoney(file, rasulContractsSheet, rowIdx, 19),
			)
			if term != mr {
				t.Fatalf("row %d: term %d want MR %d (dates %d)", rowIdx, term, mr, dates)
			}
			return
		}
	}
	t.Skip("no row with MR > filled dates in sample file")
}

func TestRasulImportAllContractsTermMatchesExcel(t *testing.T) {
	path := "/Users/anonymous/Downloads/Расул Работа.xlsx"
	if _, err := os.Stat(path); err != nil {
		t.Skip("sample workbook not available")
	}
	file, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	for rowIdx := 4; rowIdx <= 120; rowIdx++ {
		if rasulCell(file, rasulContractsSheet, rowIdx, 2) == "" {
			continue
		}
		want := rasulTermMonths(
			file, rowIdx,
			rasulMoney(file, rasulContractsSheet, rowIdx, 57),
			rasulMoney(file, rasulContractsSheet, rowIdx, 58),
			rasulMoney(file, rasulContractsSheet, rowIdx, 19),
		)
		fromDates := rasulInstallmentMonthsFromDates(file, rowIdx)
		mr := rasulMRMonths(file, rowIdx)
		expect := fromDates
		if mr > fromDates {
			expect = mr
		}
		if expect > 0 && want != expect {
			externalNo := rasulCell(file, rasulContractsSheet, rowIdx, 1)
			t.Fatalf("contract %s row %d: term %d want %d (dates %d MR %d)", externalNo, rowIdx, want, expect, fromDates, mr)
		}
	}
}

func TestImportRasulWorkbook(t *testing.T) {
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
	seller := &User{ID: "u1", Role: "seller", Email: "seller@test.local", FirstName: "S", LastName: "L"}
	store.Users[seller.ID] = seller
	store.Merchants["m1"] = &Merchant{ID: "m1", UserID: seller.ID, Name: "Test", Active: true}

	result := store.importRasulWorkbook(file, seller)
	if result["contracts"].(int) < 1 {
		t.Fatalf("expected contracts imported, got %#v", result)
	}

	var contract43 *Contract
	for _, c := range store.Contracts {
		if c.Number == "R-43" {
			contract43 = c
			break
		}
	}
	if contract43 == nil {
		t.Fatal("contract R-43 not imported")
	}
	if contract43.TermMonths != 3 {
		t.Fatalf("R-43 term_months %d want 3", contract43.TermMonths)
	}
	if contract43.MonthlyPayment != Money(940000) {
		t.Fatalf("R-43 monthly_payment %d want 940000", contract43.MonthlyPayment)
	}
	if contract43.TotalAmount != Money(2940000) {
		t.Fatalf("R-43 total_amount %d want 2940000", contract43.TotalAmount)
	}
	if math.Abs(contract43.InterestRate-14.9) > 1.5 {
		t.Fatalf("R-43 interest_rate %.2f want ~15%% on cost", contract43.InterestRate)
	}
	items := store.scheduleByContractLocked(contract43.ID)
	if len(items) != 3 {
		t.Fatalf("R-43 schedule items %d want 3", len(items))
	}
	paidItems := 0
	for _, item := range items {
		if item.Status == "paid" {
			paidItems++
		}
	}
	if paidItems != 0 {
		t.Fatalf("R-43 paid schedule items %d want 0 (no green payment cols in Excel)", paidItems)
	}

	result2 := store.importRasulWorkbook(file, seller)
	if result2["contracts"].(int) != 0 {
		t.Fatalf("second import should not add contracts, got %#v", result2)
	}
	if result2["contracts_updated"].(int) < 1 {
		t.Fatalf("second import should update contracts, got %#v", result2)
	}
	contract43b := store.Contracts[contract43.ID]
	if contract43b.TermMonths != 3 {
		t.Fatalf("after re-import R-43 term_months %d want 3", contract43b.TermMonths)
	}
}

func TestRasulFixTotalAmount4940004(t *testing.T) {
	contract := &Contract{DownPayment: Money(2000000), TotalAmount: Money(4940004)}
	product := &Product{Cost: Money(4300000), Price: Money(6940004)}
	if !rasulFixTotalAmountIfFullPriceStored(contract, product) {
		t.Fatal("expected fix for prod snapshot total_amount")
	}
	if contract.TotalAmount != Money(2940004) {
		t.Fatalf("total_amount %d want 2940004", contract.TotalAmount)
	}
}

func TestReconcileRasulContract43ProdSnapshotDirect(t *testing.T) {
	productID := "p43"
	contractID := "c43"
	store := &Store{
		Products: map[string]*Product{
			productID: {
				ID: productID, Price: Money(6940004), Cost: Money(4300000),
				MinInstallmentPeriod: 3, MaxInstallmentPeriod: 3,
				InstallmentTerms: []ProductTerm{{Months: 3, MarkupPercent: 15}},
			},
		},
		Contracts: map[string]*Contract{
			contractID: {
				ID: contractID, Number: "R-43", ProductID: productID,
				TermMonths: 6, MonthlyPayment: Money(823334),
				TotalAmount: Money(4940004), DownPayment: Money(2000000),
				Notes: "Импорт Excel «Расул». Внешний № 43.",
			},
		},
	}
	c := store.Contracts[contractID]
	p := store.Products[productID]
	store.reconcileRasulContractLocked(c, p)
	if c.TotalAmount != Money(2940004) {
		t.Fatalf("after reconcileRasul total_amount %d want 2940004", c.TotalAmount)
	}
}

func TestReconcileRasulContract43ProdSnapshot(t *testing.T) {
	productID := "p43"
	contractID := "c43"
	store := &Store{
		Products: map[string]*Product{
			productID: {
				ID:                   productID,
				Price:                Money(6940004),
				Cost:                 Money(4300000),
				MinInstallmentPeriod: 3,
				MaxInstallmentPeriod: 3,
				InstallmentTerms:     []ProductTerm{{Months: 3, MarkupPercent: 15}},
			},
		},
		Contracts: map[string]*Contract{
			contractID: {
				ID:             contractID,
				Number:         "R-43",
				ProductID:      productID,
				TermMonths:     6,
				MonthlyPayment: Money(823334),
				TotalAmount:    Money(4940004),
				DownPayment:    Money(2000000),
				TotalPaid:      Money(2820000),
				InterestRate:   61.4,
				Commission:     Money(2640004),
				StartDate:      "2026-05-14",
				Notes:          "Импорт Excel «Расул». Внешний № 43.",
			},
		},
		Schedules: map[string]*ScheduleItem{},
	}
	c := store.Contracts[contractID]
	dueDates := []string{"2026-06-14", "2026-07-14", "2026-08-14", "2026-09-14", "2026-10-14", "2026-11-14"}
	for i, due := range dueDates {
		amt := Money(940000)
		if i == len(dueDates)-1 {
			amt = Money(240000)
		}
		item := &ScheduleItem{
			ID:         newID(),
			ContractID: contractID,
			DueDate:    due,
			TotalAmount: amt,
			Status:     "pending",
		}
		if i < 3 {
			item.Status = "paid"
			item.PaidAmount = amt
		}
		store.Schedules[item.ID] = item
	}

	store.reconcileLocked()
	c = store.Contracts[contractID]
	p := store.Products[productID]
	if c.TermMonths != 3 {
		t.Fatalf("term_months %d want 3", c.TermMonths)
	}
	if c.TotalAmount != Money(2940004) {
		t.Fatalf("total_amount %d want 2940004", c.TotalAmount)
	}
	if c.MonthlyPayment != Money(940000) {
		t.Fatalf("monthly_payment %d want 940000 (Excel col 19)", c.MonthlyPayment)
	}
	if p.Price != Money(4940004) {
		t.Fatalf("product price %d want 4940004", p.Price)
	}
	if math.Abs(c.InterestRate-14.9) > 1.5 {
		t.Fatalf("interest_rate %.2f want ~15%% on cost", c.InterestRate)
	}
	items := store.scheduleByContractLocked(contractID)
	if len(items) != 3 {
		t.Fatalf("schedule len %d want 3", len(items))
	}
	for _, item := range items {
		if item.Status == "paid" {
			t.Fatalf("expected no paid items after rebuild, got paid %s", item.ID)
		}
	}
	if c.TotalPaid != 0 {
		t.Fatalf("total_paid %d want 0", c.TotalPaid)
	}
}

func TestReconcileRasulR10PreservesTermFromProduct(t *testing.T) {
	productID := "p10"
	contractID := "c10"
	store := &Store{
		Products: map[string]*Product{
			productID: {
				ID:                   productID,
				Price:                Money(8222500),
				Cost:                 Money(7150000),
				MinInstallmentPeriod: 5,
				MaxInstallmentPeriod: 5,
				InstallmentTerms:     []ProductTerm{{Months: 5, MarkupPercent: 15}},
			},
		},
		Contracts: map[string]*Contract{
			contractID: {
				ID:             contractID,
				Number:         "R-10",
				ProductID:      productID,
				TermMonths:     4,
				MonthlyPayment: Money(1305625),
				TotalAmount:    Money(5222500),
				DownPayment:    Money(3000000),
				TotalPaid:      0,
				StartDate:      "2025-12-23",
				Notes:          "Импорт Excel «Расул». Внешний № 10.",
			},
		},
		Schedules: map[string]*ScheduleItem{},
	}
	for i := 1; i <= 4; i++ {
		store.Schedules[newID()] = &ScheduleItem{
			ID: contractID, ContractID: contractID, InstallmentNumber: i,
			TotalAmount: Money(1116000), Status: "pending",
		}
	}
	store.reconcileLocked()
	c := store.Contracts[contractID]
	if c.TermMonths != 5 {
		t.Fatalf("term_months %d want 5 after reconcile", c.TermMonths)
	}
	if c.TotalAmount != Money(5580000) {
		t.Fatalf("total_amount %d want 5580000 (85800-30000)", c.TotalAmount)
	}
}

func TestImportRasulContractR12PaidCount(t *testing.T) {
	path := "/Users/anonymous/Downloads/Расул Работа.xlsx"
	if _, err := os.Stat(path); err != nil {
		t.Skip("sample workbook not available")
	}
	file, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	const rowIdx = 14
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
	var c *Contract
	for _, x := range store.Contracts {
		if x.Number == "R-12" {
			c = x
			break
		}
	}
	if c == nil {
		t.Fatal("R-12 missing")
	}
	wantPaid := rasulPaidInstallmentCount(file, rowIdx)
	paid := 0
	for _, it := range store.scheduleByContractLocked(c.ID) {
		if it.Status == "paid" {
			paid++
		}
	}
	if paid != wantPaid {
		t.Fatalf("paid %d want %d term=%d total=%d payments=%d", paid, wantPaid, c.TermMonths, c.TotalAmount, len(store.Payments))
	}
}

func TestRasulImportDoesNotSkipWhenProductTermRangeNarrow(t *testing.T) {
	store := &Store{
		Users:     map[string]*User{},
		Merchants: map[string]*Merchant{},
		Investors: map[string]*Investor{},
		Products: map[string]*Product{
			"p1": {
				ID: "p1", MerchantID: "m1", Name: "iPhone 17 256gb white",
				Price: 1000000, MinInstallmentPeriod: 4, MaxInstallmentPeriod: 4,
				InstallmentTerms: []ProductTerm{{Months: 4, MarkupPercent: 10}},
			},
		},
		Contracts: map[string]*Contract{},
		Schedules: map[string]*ScheduleItem{},
		Payments:  map[string]*Payment{},
	}
	p := store.Products["p1"]
	rasulEnsureProductForImport(p, 5, rasulDealAmounts{
		SellingPrice: 1200000, Cost: 900000, TotalInstallment: 900000,
	}, 300000, 15)
	if p.MaxInstallmentPeriod != 5 {
		t.Fatalf("max period %d want 5", p.MaxInstallmentPeriod)
	}
	terms := rasulContractTermsFromExcel(rasulDeriveDealAmounts(900000, 1200000, 300000, 5), 5, 0)
	if terms.TotalAmount <= 0 {
		t.Fatal("expected terms from excel amounts")
	}
}

func TestImportRasulContractR10(t *testing.T) {
	path := "/Users/anonymous/Downloads/Расул Работа.xlsx"
	if _, err := os.Stat(path); err != nil {
		t.Skip("sample workbook not available")
	}
	file, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	const rowIdx = 12
	if got := rasulInstallmentMonthsFromDates(file, rowIdx); got != 5 {
		t.Fatalf("dates count: got %d want 5", got)
	}
	if got := rasulPaidInstallmentCount(file, rowIdx); got != 5 {
		t.Fatalf("paid count: got %d want 5", got)
	}
	if got := rasulMRMonths(file, rowIdx); got != 5 {
		t.Fatalf("MR: got %d want 5", got)
	}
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
	var c *Contract
	for _, x := range store.Contracts {
		if x.Number == "R-10" {
			c = x
			break
		}
	}
	if c == nil {
		t.Fatal("R-10 missing")
	}
	if c.TermMonths != 5 {
		t.Fatalf("term %d want 5", c.TermMonths)
	}
	paid := 0
	for _, it := range store.scheduleByContractLocked(c.ID) {
		if it.Status == "paid" {
			paid++
		}
	}
	if paid != 5 {
		t.Fatalf("paid schedule %d want 5", paid)
	}
}
