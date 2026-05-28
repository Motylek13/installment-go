package main

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
)

const (
	rasulContractsSheet = "Договоры"
	rasulInvestorsSheet   = "И"
)

var (
	// Лист «Договоры» (ключевые колонки Excel «Расул»):
	//  1 — внешний №; 2 — ФИО; 3 — дата договора; 19 — ежемесячный платёж (МР в руб.);
	//  5–16 — даты графика (заполненные ячейки = число месяцев рассрочки);
	//  21,23,…,47 — суммы взносов (значение > 0 = взнос оплачен, подсветка FFFFD1 не считается);
	//  55 (BC) — срок МР (мес.); 56 — себестоимость; 57 — «Рассрочка» (цена с наценкой);
	//  58 — предоплата; 62 — товар; 63 — магазин.
	rasulInstallmentDateCols = []int{5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	rasulInstallmentAmtCols  = []int{21, 23, 25, 27, 29, 31, 33, 35, 37, 39, 41, 43, 45, 47}
)

type rasulInvestorProfile struct {
	Name                string
	Balance             Money
	ProfitSharePercent  float64
	CapitalSharePercent float64
}

// rasulDealAmounts — суммы по формуле Excel «Расул»:
// общая (кол. «Рассрочка») − первый взнос («Предопл.») = остаток; остаток ÷ срок (кол. «МР») = ежемесячный.
type rasulDealAmounts struct {
	Cost             Money
	SellingPrice     Money
	DownPayment      Money
	Principal        Money
	TotalInstallment Money
	Commission       Money
	MarkupPercent    float64
}

type rasulContractTerms struct {
	Principal      Money
	Commission     Money
	TotalAmount    Money
	MonthlyPayment Money
}

func rasulContractTermsFromExcel(amounts rasulDealAmounts, termMonths int, monthly Money) rasulContractTerms {
	monthlyPayment := monthly
	if monthlyPayment <= 0 {
		monthlyPayment = divideMoney(amounts.TotalInstallment, termMonths, 1)
	}
	return rasulContractTerms{
		Principal:      amounts.Principal,
		Commission:     amounts.Commission,
		TotalAmount:    amounts.TotalInstallment,
		MonthlyPayment: monthlyPayment,
	}
}

// rasulEnsureProductForImport — товар в каталоге общий по названию; срок и взнос подстраиваем под строку Excel.
func rasulEnsureProductForImport(p *Product, termMonths int, amounts rasulDealAmounts, down Money, rate float64) {
	if p == nil || termMonths < 1 {
		return
	}
	p.Price = amounts.SellingPrice
	p.Cost = amounts.Cost
	if down > 0 && (p.MinDownPayment <= 0 || down < p.MinDownPayment) {
		p.MinDownPayment = down
	}
	if p.MinInstallmentPeriod <= 0 || p.MaxInstallmentPeriod <= 0 {
		p.MinInstallmentPeriod = termMonths
		p.MaxInstallmentPeriod = termMonths
	} else {
		if termMonths < p.MinInstallmentPeriod {
			p.MinInstallmentPeriod = termMonths
		}
		if termMonths > p.MaxInstallmentPeriod {
			p.MaxInstallmentPeriod = termMonths
		}
	}
	seen := false
	for i, t := range p.InstallmentTerms {
		if t.Months == termMonths {
			p.InstallmentTerms[i].MarkupPercent = rate
			seen = true
			break
		}
	}
	if !seen {
		p.InstallmentTerms = append(p.InstallmentTerms, ProductTerm{Months: termMonths, MarkupPercent: rate})
	}
	p.InstallmentAvailable = true
	p.Active = true
}

func rasulDeriveDealAmounts(cost, totalRassrochka, down Money, termMonths int) rasulDealAmounts {
	out := rasulDealAmounts{Cost: cost, DownPayment: down}
	if termMonths < 1 {
		termMonths = 1
	}

	selling := totalRassrochka
	if selling <= 0 && cost > 0 {
		selling = cost
	}

	installmentTotal := selling - down
	if installmentTotal < 0 {
		installmentTotal = 0
	}

	principal := Money(0)
	if cost > down {
		principal = cost - down
	} else if cost > 0 {
		principal = cost
	}

	commission := installmentTotal - principal
	if commission < 0 {
		commission = 0
	}
	rate := 0.0
	if principal > 0 && commission > 0 {
		rate = math.Round(float64(commission)/float64(principal)*10000) / 100
	}

	out.SellingPrice = selling
	out.Principal = principal
	out.TotalInstallment = installmentTotal
	out.Commission = commission
	out.MarkupPercent = rate
	return out
}

// rasulScheduleCellFilled — в ячейке графика (кол. 5–16) есть дата платежа (предстоящий взнос).
func rasulScheduleCellFilled(file *excelize.File, rowIdx, col int) bool {
	return strings.TrimSpace(rasulCellDisplayed(file, rasulContractsSheet, rowIdx, col)) != ""
}

// rasulInstallmentMonthsFromDates — срок рассрочки = число заполненных ячеек графика (кол. 5–16).
func rasulInstallmentMonthsFromDates(file *excelize.File, rowIdx int) int {
	n := 0
	for _, col := range rasulInstallmentDateCols {
		if rasulScheduleCellFilled(file, rowIdx, col) {
			n++
		}
	}
	return n
}

// rasulPaidInstallmentCount — оплаченные взносы: колонки сумм 21,23,… (в Excel они зелёные).
func rasulPaidInstallmentCount(file *excelize.File, rowIdx int) int {
	n := 0
	for _, col := range rasulInstallmentAmtCols {
		if rasulMoney(file, rasulContractsSheet, rowIdx, col) > 0 {
			n++
		}
	}
	return n
}

func rasulIsInstallmentPaidInExcel(file *excelize.File, rowIdx, slotIdx int) bool {
	if slotIdx < 0 || slotIdx >= len(rasulInstallmentAmtCols) {
		return false
	}
	return rasulMoney(file, rasulContractsSheet, rowIdx, rasulInstallmentAmtCols[slotIdx]) > 0
}

func rasulMRMonths(file *excelize.File, rowIdx int) int {
	raw := strings.TrimSpace(rasulCell(file, rasulContractsSheet, rowIdx, 55))
	if raw == "" {
		return 0
	}
	if n, err := strconv.Atoi(raw); err == nil && n >= 1 && n <= 36 {
		return n
	}
	if f := parseFloat(raw); f >= 1 && f <= 36 {
		return int(f)
	}
	return 0
}

func rasulTermMonths(file *excelize.File, rowIdx int, totalRassrochka, down, monthly Money) int {
	fromDates := rasulInstallmentMonthsFromDates(file, rowIdx)
	mr := rasulMRMonths(file, rowIdx)
	if fromDates >= 1 && fromDates <= 36 && mr >= 1 && mr <= 36 {
		if mr > fromDates {
			// Заполнено меньше дат, чем МР (кол. 55) — срок берём из МР.
			return mr
		}
		return fromDates
	}
	if fromDates >= 1 && fromDates <= 36 {
		return fromDates
	}
	if mr >= 1 && mr <= 36 {
		return mr
	}
	remainder := totalRassrochka - down
	if monthly > 0 && remainder > 0 {
		n := int(math.Round(float64(remainder) / float64(monthly)))
		if n >= 1 && n <= 36 {
			return n
		}
	}
	return 1
}

func rasulCostMarkupPercent(cost, totalRassrochka Money) float64 {
	if cost <= 0 || totalRassrochka <= cost {
		return 0
	}
	return math.Round(float64(totalRassrochka-cost)/float64(cost)*10000) / 100
}

// rasulAmountLooksLikeCostMarkup — сумма похожа на «Рассрочку» из Excel (кол. 57): себестоимость + наценка %.
func rasulAmountLooksLikeCostMarkup(cost, amount Money, minPct float64) bool {
	if cost <= 0 || amount <= cost {
		return false
	}
	return rasulCostMarkupPercent(cost, amount) >= minPct
}

// rasulFixTotalAmountIfFullPriceStored — старый импорт клал в total_amount значение кол. 57 (цена целиком),
// а не (кол.57 − предоплата). Тогда на сайте «рассрочка» = взнос + total_amount завышалась.
func rasulFixTotalAmountIfFullPriceStored(contract *Contract, product *Product) bool {
	if contract == nil || contract.DownPayment <= 0 || contract.TotalAmount <= 0 {
		return false
	}
	cost := Money(0)
	if product != nil {
		cost = product.Cost
	}
	if cost <= 0 || !rasulAmountLooksLikeCostMarkup(cost, contract.TotalAmount, 12) {
		return false
	}
	remainder := contract.TotalAmount - contract.DownPayment
	if remainder <= 0 || remainder >= contract.TotalAmount {
		return false
	}
	contract.TotalAmount = remainder
	return true
}

// rasulFullSellingPrice — кол. «Рассрочка» (57): предоплата + тело рассрочки после взноса.
func rasulFullSellingPrice(contract *Contract, product *Product) Money {
	if contract != nil && contract.DownPayment > 0 && contract.TotalAmount > 0 {
		return contract.DownPayment + contract.TotalAmount
	}
	if product != nil && product.Price > 0 {
		return product.Price
	}
	if contract != nil {
		return contract.TotalAmount
	}
	return 0
}

func rasulInstallmentDueDates(file *excelize.File, rowIdx int) []time.Time {
	out := make([]time.Time, 0, len(rasulInstallmentDateCols))
	for _, col := range rasulInstallmentDateCols {
		if !rasulScheduleCellFilled(file, rowIdx, col) {
			continue
		}
		if t, ok := rasulCellDate(file, rasulContractsSheet, rowIdx, col); ok {
			out = append(out, t)
		}
	}
	return out
}

// rasulCanonicalSellingPrice — кол. «Рассрочка» (57): себестоимость × (1+наценка%) или взнос+тело, без завышения каталога.
func rasulCanonicalSellingPrice(contract *Contract, product *Product) Money {
	if contract != nil {
		rasulFixTotalAmountIfFullPriceStored(contract, product)
	}
	fromDeal := rasulFullSellingPrice(contract, product)
	cost := Money(0)
	if product != nil {
		cost = product.Cost
	}
	if cost <= 0 {
		if product != nil && product.Price > 0 {
			return product.Price
		}
		return fromDeal
	}
	markup := 0.0
	if contract != nil {
		markup = contract.InterestRate
	}
	if contract != nil && product != nil && contract.TermMonths > 0 {
		for _, term := range product.InstallmentTerms {
			if term.Months == contract.TermMonths && term.MarkupPercent > 0 {
				markup = term.MarkupPercent
				break
			}
		}
	}
	if markup <= 0 && product != nil && product.Price > cost {
		markup = rasulCostMarkupPercent(cost, product.Price)
	}
	if markup <= 0 {
		return fromDeal
	}
	fromCost := Money(math.Round(float64(cost) * (1 + markup/100)))
	if fromDeal <= 0 {
		return fromCost
	}
	// Старый баг: product.price / total_amount давали 51 800 вместо 49 400 (кол. 57).
	if fromDeal > fromCost {
		pctDeal := rasulCostMarkupPercent(cost, fromDeal)
		if markup > 0 && pctDeal > markup+3 {
			return fromCost
		}
		if float64(fromDeal-fromCost) > float64(cost)*0.015 {
			return fromCost
		}
	}
	return fromDeal
}

func rasulMaxSellingFromMRColumns(contract *Contract, product *Product) Money {
	if product == nil || product.Cost <= 0 || contract == nil {
		return 0
	}
	capPct := contract.InterestRate + 5
	if capPct < 18 {
		capPct = 20
	}
	return Money(math.Round(float64(product.Cost) * (1 + capPct/100)))
}

// rasulSellingEstimateFromMR — оценка кол. 57 по взносу и ежемесячному из Excel/графика.
func rasulSellingEstimateFromMR(contract *Contract, product *Product, monthlyHint Money) Money {
	if contract == nil || contract.DownPayment <= 0 {
		return 0
	}
	monthlyForMR := monthlyHint
	if monthlyForMR <= 0 {
		monthlyForMR = contract.MonthlyPayment
	}
	if monthlyForMR <= 0 {
		return 0
	}
	term := 0
	if product != nil && product.MinInstallmentPeriod >= 1 && product.MinInstallmentPeriod == product.MaxInstallmentPeriod {
		term = product.MinInstallmentPeriod
	} else if contract.TermMonths >= 1 && contract.TermMonths <= 36 {
		term = contract.TermMonths
	}
	if term < 1 {
		return 0
	}
	if contract.MonthlyPayment > 0 {
		fromStored := contract.DownPayment + contract.MonthlyPayment*Money(term)
		base := rasulCanonicalSellingPrice(contract, product)
		if fromStored <= base {
			monthlyForMR = contract.MonthlyPayment
		}
	}
	if monthlyHint > 0 && contract.MonthlyPayment > 0 && monthlyHint > contract.MonthlyPayment {
		return 0
	}
	return contract.DownPayment + monthlyForMR*Money(term)
}

// rasulSellingPriceForReconcile — кол. «Рассрочка» (57) для сверки и срока.
func rasulSellingPriceForReconcile(contract *Contract, product *Product, monthlyHint Money) Money {
	base := rasulCanonicalSellingPrice(contract, product)
	mr := rasulSellingEstimateFromMR(contract, product, monthlyHint)
	if mr <= base {
		return base
	}
	maxMR := rasulMaxSellingFromMRColumns(contract, product)
	if maxMR > 0 && mr > maxMR {
		return base
	}
	return mr
}

func rasulMonthlyHintFromSchedule(items []*ScheduleItem) Money {
	var hint Money
	for _, item := range items {
		if item.TotalAmount > hint {
			hint = item.TotalAmount
		}
	}
	return hint
}

func inferRasulTermMonthsFromAmounts(contract *Contract, product *Product, monthlyHint Money) int {
	totalRassrochka := rasulSellingPriceForReconcile(contract, product, monthlyHint)
	if totalRassrochka > contract.DownPayment {
		remainder := totalRassrochka - contract.DownPayment
		for _, monthly := range []Money{monthlyHint, contract.MonthlyPayment} {
			if monthly <= 0 {
				continue
			}
			n := int(math.Round(float64(remainder) / float64(monthly)))
			if n >= 1 && n <= 36 {
				return n
			}
		}
	}
	if contract.TermMonths >= 1 && contract.TermMonths <= 36 {
		return contract.TermMonths
	}
	return 1
}

func (s *Store) reconcileRasulContractLocked(contract *Contract, product *Product) int {
	if product == nil || !strings.Contains(contract.Notes, "Импорт Excel «Расул»") {
		return 0
	}
	fixed := 0
	if rasulFixTotalAmountIfFullPriceStored(contract, product) {
		fixed++
	}
	cost := product.Cost
	if cost <= 0 {
		cost = product.Price
	}
	scheduleItems := s.scheduleByContractLocked(contract.ID)
	monthlyHint := rasulMonthlyHintFromSchedule(scheduleItems)
	if monthlyHint <= 0 {
		monthlyHint = contract.MonthlyPayment
	}
	totalRassrochka := rasulSellingPriceForReconcile(contract, product, monthlyHint)
	termMonths := product.MinInstallmentPeriod
	if termMonths < 1 || product.MaxInstallmentPeriod != termMonths {
		if len(product.InstallmentTerms) == 1 && product.InstallmentTerms[0].Months >= 1 {
			termMonths = product.InstallmentTerms[0].Months
		} else {
			termMonths = inferRasulTermMonthsFromAmounts(contract, product, monthlyHint)
		}
	}
	amounts := rasulDeriveDealAmounts(cost, totalRassrochka, contract.DownPayment, termMonths)
	monthly := divideMoney(amounts.TotalInstallment, termMonths, 1)
	if monthlyHint > 0 {
		diffHint := monthlyHint - monthly
		if diffHint < 0 {
			diffHint = -diffHint
		}
		diffStored := contract.MonthlyPayment - monthly
		if diffStored < 0 {
			diffStored = -diffStored
		}
		if contract.MonthlyPayment <= 0 || diffHint <= diffStored {
			monthly = monthlyHint
		}
	} else if contract.MonthlyPayment > 0 {
		monthly = contract.MonthlyPayment
	}
	costRate := rasulCostMarkupPercent(cost, amounts.SellingPrice)
	if product.Cost != amounts.Cost {
		product.Cost = amounts.Cost
		fixed++
	}
	if product.Price != amounts.SellingPrice {
		product.Price = amounts.SellingPrice
		fixed++
	}
	if product.MinInstallmentPeriod != termMonths {
		product.MinInstallmentPeriod = termMonths
		fixed++
	}
	if product.MaxInstallmentPeriod != termMonths {
		product.MaxInstallmentPeriod = termMonths
		fixed++
	}
	if len(product.InstallmentTerms) != 1 || product.InstallmentTerms[0].Months != termMonths {
		rate := costRate
		if rate <= 0 {
			rate = amounts.MarkupPercent
		}
		product.InstallmentTerms = []ProductTerm{{Months: termMonths, MarkupPercent: rate}}
		fixed++
	}
	if contract.TermMonths != termMonths {
		contract.TermMonths = termMonths
		fixed++
	}
	if costRate > 0 && contract.InterestRate != costRate {
		contract.InterestRate = costRate
		fixed++
	} else if contract.InterestRate != amounts.MarkupPercent && costRate <= 0 {
		contract.InterestRate = amounts.MarkupPercent
		fixed++
	}
	if contract.Commission != amounts.Commission {
		contract.Commission = amounts.Commission
		fixed++
	}
	if product.Price != amounts.SellingPrice {
		product.Price = amounts.SellingPrice
		fixed++
	}
	if contract.TotalAmount != amounts.TotalInstallment {
		contract.TotalAmount = amounts.TotalInstallment
		fixed++
	}
	if contract.MonthlyPayment != monthly {
		contract.MonthlyPayment = monthly
		fixed++
	}
	start, err := parseDateOrToday(contract.StartDate)
	if err == nil {
		contract.EndDate = start.AddDate(0, termMonths, 0).Format("2006-01-02")
	}
	return fixed
}

func isRasulWorkbook(file *excelize.File) bool {
	for _, name := range file.GetSheetList() {
		if name != rasulContractsSheet {
			continue
		}
		rows, err := file.GetRows(name)
		if err != nil || len(rows) == 0 {
			continue
		}
		for _, cell := range rows[0] {
			if strings.Contains(strings.ToLower(strings.TrimSpace(cell)), "фио") {
				return true
			}
		}
	}
	return false
}

func (s *Store) importRasulWorkbook(file *excelize.File, viewer *User) map[string]any {
	result := map[string]any{
		"investors":          0,
		"investors_updated":  0,
		"clients":            0,
		"clients_linked":     0,
		"products":           0,
		"contracts":          0,
		"contracts_updated":  0,
		"payments":           0,
		"skipped":            0,
		"warnings":           []string{},
	}
	warnings := []string{}

	merchant := s.merchantForUserLocked(viewer.ID)
	merchantID := ""
	if merchant != nil {
		merchantID = merchant.ID
	}

	knownClientIDs := map[string]bool{}
	for id := range s.Users {
		knownClientIDs[id] = true
	}

	existingNumbers := map[string]bool{}
	for _, contract := range s.Contracts {
		existingNumbers[contract.Number] = true
	}

	productByKey := map[string]string{}
	for _, product := range s.Products {
		if product.MerchantID != merchantID && merchantID != "" {
			continue
		}
		productByKey[rasulProductKey(product.MerchantID, product.Name)] = product.ID
	}

	rows, err := file.GetRows(rasulContractsSheet)
	if err != nil || len(rows) < 3 {
		warnings = append(warnings, "лист «Договоры» пуст или не найден")
		result["warnings"] = warnings
		return result
	}
	// Предсброс договоров из файла (без дублирования платежей при повторном импорте).
	for rowIdx := 3; rowIdx <= len(rows); rowIdx++ {
		if strings.TrimSpace(rasulCell(file, rasulContractsSheet, rowIdx, 2)) == "" {
			continue
		}
		externalNo := rasulCell(file, rasulContractsSheet, rowIdx, 1)
		contractNumber := "R-" + firstNonEmpty(externalNo, strconv.Itoa(rowIdx-2))
		if contract, _ := s.rasulContractForImportLocked(merchantID, contractNumber); contract != nil {
			s.resetRasulContractForImportLocked(contract)
		}
	}

	investorProfiles := parseRasulInvestorSheet(file)
	investorIDByName := map[string]string{}
	for _, profile := range investorProfiles {
		investor, created, err := s.findOrCreateInvestorRasulLocked(merchantID, profile, viewer)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("инвестор %s: %v", profile.Name, err))
			continue
		}
		investorIDByName[strings.ToLower(strings.TrimSpace(profile.Name))] = investor.ID
		if created {
			result["investors"] = result["investors"].(int) + 1
		} else {
			result["investors_updated"] = result["investors_updated"].(int) + 1
		}
	}

	for rowIdx := 3; rowIdx <= len(rows); rowIdx++ {
		fio := rasulCell(file, rasulContractsSheet, rowIdx, 2)
		if fio == "" {
			continue
		}

		externalNo := rasulCell(file, rasulContractsSheet, rowIdx, 1)
		contractNumber := "R-" + firstNonEmpty(externalNo, strconv.Itoa(rowIdx-2))

		firstName, lastName := splitFIO(fio)
		client, err := s.findOrCreateClientLocked(ClientInput{
			FirstName:           firstName,
			LastName:            lastName,
			Phone:               normalizePhone(rasulCell(file, rasulContractsSheet, rowIdx, 66)),
			Passport:            rasulCell(file, rasulContractsSheet, rowIdx, 65),
			Address:             rasulCell(file, rasulContractsSheet, rowIdx, 71),
			BirthDate:           formatExcelDateString(rasulCell(file, rasulContractsSheet, rowIdx, 70)),
			RegistrationAddress: rasulCell(file, rasulContractsSheet, rowIdx, 71),
		}, viewer)
		if err != nil || client == nil {
			warnings = append(warnings, fmt.Sprintf("строка %d: клиент — %v", rowIdx, err))
			result["skipped"] = result["skipped"].(int) + 1
			continue
		}
		if viewer != nil && !s.isTestUserLocked(viewer) {
			client.IsTest = false
		}
		if !knownClientIDs[client.ID] {
			result["clients"] = result["clients"].(int) + 1
		}
		knownClientIDs[client.ID] = true

		productName := firstNonEmpty(rasulCell(file, rasulContractsSheet, rowIdx, 62), "Товар без названия")
		cost := rasulMoney(file, rasulContractsSheet, rowIdx, 56)
		totalRassrochka := rasulMoney(file, rasulContractsSheet, rowIdx, 57)
		down := rasulMoney(file, rasulContractsSheet, rowIdx, 58)
		monthly := rasulMoney(file, rasulContractsSheet, rowIdx, 19)

		termMonths := rasulTermMonths(file, rowIdx, totalRassrochka, down, monthly)

		amounts := rasulDeriveDealAmounts(cost, totalRassrochka, down, termMonths)
		if amounts.SellingPrice > 0 && down >= amounts.SellingPrice {
			down = 0
			amounts = rasulDeriveDealAmounts(cost, totalRassrochka, down, termMonths)
		}

		productKey := rasulProductKey(merchantID, productName)
		productID, ok := productByKey[productKey]
		if !ok {
			now := time.Now().UTC()
			productID = newID()
			s.Products[productID] = &Product{
				ID:                   productID,
				MerchantID:           merchantID,
				Name:                 productName,
				Description:          firstNonEmpty(rasulCell(file, rasulContractsSheet, rowIdx, 63), "Импорт из Excel «Расул»"),
				Price:                amounts.SellingPrice,
				Cost:                 amounts.Cost,
				Currency:             defaultCurrency,
				MinInstallmentPeriod: termMonths,
				MaxInstallmentPeriod: termMonths,
				MinDownPayment:       down,
				InstallmentTerms:     []ProductTerm{{Months: termMonths, MarkupPercent: 0}},
				InstallmentAvailable: true,
				Active:               true,
				CreatedAt:            now,
				UpdatedAt:            now,
			}
			productByKey[productKey] = productID
			result["products"] = result["products"].(int) + 1
		}

		rate := rasulCostMarkupPercent(cost, amounts.SellingPrice)
		if rate <= 0 {
			rate = amounts.MarkupPercent
		}
		if p := s.Products[productID]; p != nil {
			rasulEnsureProductForImport(p, termMonths, amounts, down, rate)
			p.Price = amounts.SellingPrice
			p.Cost = amounts.Cost
		}
		terms := rasulContractTermsFromExcel(amounts, termMonths, monthly)

		start, err := parseDateOrToday(formatExcelDateString(rasulCell(file, rasulContractsSheet, rowIdx, 3)))
		if err != nil {
			start = time.Now().UTC()
		}

		guarantorName := rasulCell(file, rasulContractsSheet, rowIdx, 72)
		guarantorPhone := normalizePhone(rasulCell(file, rasulContractsSheet, rowIdx, 74))
		guarantorAddr := rasulCell(file, rasulContractsSheet, rowIdx, 77)
		notes := strings.TrimSpace(fmt.Sprintf("Импорт Excel «Расул». Внешний № %s.", firstNonEmpty(externalNo, "—")))
		if shop := rasulCell(file, rasulContractsSheet, rowIdx, 63); shop != "" {
			notes += fmt.Sprintf(" Магазин: %s.", shop)
		}

		now := time.Now().UTC()
		dueDates := rasulInstallmentDueDates(file, rowIdx)
		contract, updated := s.rasulContractForImportLocked(merchantID, contractNumber)
		if contract == nil {
			contract = &Contract{
				ID:        newID(),
				Number:    contractNumber,
				CreatedAt: now,
				Status:    "active",
			}
			s.Contracts[contract.ID] = contract
			updated = false
		} else {
			s.resetRasulContractForImportLocked(contract)
		}

		contract.ClientID = client.ID
		contract.MerchantID = merchantID
		contract.ProductID = productID
		contract.TotalAmount = terms.TotalAmount
		if down > 0 && contract.TotalAmount == totalRassrochka && totalRassrochka > down {
			contract.TotalAmount = totalRassrochka - down
		}
		contract.Currency = defaultCurrency
		contract.TermMonths = termMonths
		contract.MonthlyPayment = terms.MonthlyPayment
		contract.DownPayment = down
		contract.InterestRate = rate
		contract.Commission = terms.Commission
		contract.StartDate = start.Format("2006-01-02")
		contract.EndDate = start.AddDate(0, termMonths, 0).Format("2006-01-02")
		contract.Remaining = terms.TotalAmount
		contract.Notes = notes
		contract.UpdatedAt = now

		principal := amounts.Principal
		allocations, allocErr := s.buildRasulInvestorAllocationsLocked(principal, investorProfiles, investorIDByName, false)
		if allocErr != nil {
			warnings = append(warnings, fmt.Sprintf("строка %d: инвесторы — %v", rowIdx, allocErr))
		} else if len(allocations) > 0 {
			contract.InvestorAllocations = allocations
			syncContractInvestorSummary(contract)
		}

		existingNumbers[contractNumber] = true

		if guarantorName != "" {
			first, last := splitPersonName(guarantorName)
			if g, err := s.upsertGuarantorForContractLocked(contract.ID, GuarantorInput{
				FirstName:           first,
				LastName:            last,
				Phone:               guarantorPhone,
				RegistrationAddress: guarantorAddr,
			}); err == nil && g != nil {
				contract.GuarantorID = g.ID
			}
		}

		schedule := buildSchedule(contract, start)
		adjustScheduleMonthly(schedule, contract.TotalAmount, contract.MonthlyPayment)
		applyRasulScheduleDueDates(schedule, dueDates)
		for _, item := range schedule {
			s.Schedules[item.ID] = item
		}
		if updated {
			result["contracts_updated"] = result["contracts_updated"].(int) + 1
		} else {
			result["contracts"] = result["contracts"].(int) + 1
		}

		paymentsApplied := applyRasulPaidInstallments(s, contract, schedule, file, rowIdx)
		result["payments"] = result["payments"].(int) + paymentsApplied

		var totalPaid Money
		for _, item := range s.scheduleByContractLocked(contract.ID) {
			totalPaid += minMoney(item.PaidAmount, item.TotalAmount+item.PenaltyAmount)
		}
		contract.TotalPaid = totalPaid
		contract.Remaining = contract.TotalAmount - contract.TotalPaid
		if contract.Remaining <= 0 {
			contract.Remaining = 0
			contract.TotalPaid = contract.TotalAmount
			contract.Status = "completed"
		} else {
			contract.Status = "active"
			s.refreshOverdueLocked(contract.ID)
		}
		contract.UpdatedAt = time.Now().UTC()
	}

	result["clients_linked"] = len(s.clientsRelatedToSellerLocked(viewer))
	result["warnings"] = warnings
	s.applyRasulInvestorSheetBalancesLocked(investorProfiles, investorIDByName)
	s.syncInvestorEarnedBalancesLocked()
	return result
}

// rasulContractForImportLocked находит договор по номеру R-… для продавца и удаляет дубликаты номера.
func (s *Store) rasulContractForImportLocked(merchantID, contractNumber string) (*Contract, bool) {
	if contractNumber == "" || s.Contracts == nil {
		return nil, false
	}
	var found *Contract
	dupIDs := make([]string, 0)
	for id, contract := range s.Contracts {
		if contract == nil || contract.Number != contractNumber {
			continue
		}
		if merchantID != "" && contract.MerchantID != "" && contract.MerchantID != merchantID {
			continue
		}
		if found == nil {
			found = contract
			continue
		}
		// Детерминированно оставляем один договор (стабильный id), остальные — дубликаты.
		if contract.ID < found.ID {
			dupIDs = append(dupIDs, found.ID)
			found = contract
		} else {
			dupIDs = append(dupIDs, id)
		}
	}
	for _, id := range dupIDs {
		dup := s.Contracts[id]
		s.resetRasulContractForImportLocked(dup)
		delete(s.Contracts, id)
	}
	return found, found != nil
}

func (s *Store) resetRasulContractForImportLocked(contract *Contract) {
	if contract == nil {
		return
	}
	for _, item := range s.scheduleByContractLocked(contract.ID) {
		delete(s.Schedules, item.ID)
	}
	s.clearContractRasulImportLocked(contract)
	contract.TotalPaid = 0
	if contract.TotalAmount > 0 {
		contract.Remaining = contract.TotalAmount
	}
}

// applyRasulInvestorSheetBalancesLocked — баланс с листа «И» уже учитывает возвраты по договорам;
// после импорта платежей (без повторного начисления на Balance) восстанавливаем его из Excel.
func (s *Store) applyRasulInvestorSheetBalancesLocked(profiles []rasulInvestorProfile, investorIDByName map[string]string) {
	for _, profile := range profiles {
		key := strings.ToLower(strings.TrimSpace(profile.Name))
		id := investorIDByName[key]
		if id == "" {
			continue
		}
		investor := s.Investors[id]
		if investor == nil {
			continue
		}
		investor.Balance = profile.Balance
		investor.UpdatedAt = time.Now().UTC()
	}
}

func parseRasulInvestorSheet(file *excelize.File) []rasulInvestorProfile {
	if !sheetExists(file, rasulInvestorsSheet) {
		return nil
	}
	// Месячные блоки: дата в col, сумма/доля прибыли/доля капитала в col+1..+3 (шаг 4, с col 9).
	lastBlockStart := 0
	for col := 9; col <= 200; col += 4 {
		if _, ok := rasulCellDate(file, rasulInvestorsSheet, 1, col); ok {
			lastBlockStart = col
		}
	}
	if lastBlockStart == 0 {
		return nil
	}
	sumCol := lastBlockStart + 1
	profitCol := lastBlockStart + 2
	capCol := lastBlockStart + 3

	byName := map[string]*rasulInvestorProfile{}
	for row := 4; row <= 120; row++ {
		name := rasulCell(file, rasulInvestorsSheet, row, 8)
		if !rasulInvestorNameValid(name) {
			continue
		}
		balance := rasulMoney(file, rasulInvestorsSheet, row, sumCol)
		profitPct := parseSharePercent(rasulCell(file, rasulInvestorsSheet, row, profitCol))
		capPct := parseSharePercent(rasulCell(file, rasulInvestorsSheet, row, capCol))
		key := strings.ToLower(strings.TrimSpace(name))
		cur, ok := byName[key]
		if !ok {
			byName[key] = &rasulInvestorProfile{
				Name:                strings.TrimSpace(name),
				Balance:             balance,
				ProfitSharePercent:  profitPct,
				CapitalSharePercent: capPct,
			}
			continue
		}
		if balance > cur.Balance {
			cur.Balance = balance
		}
		if profitPct > 0 {
			cur.ProfitSharePercent = profitPct
		}
		if capPct > 0 {
			cur.CapitalSharePercent = capPct
		}
	}
	out := make([]rasulInvestorProfile, 0, len(byName))
	for _, profile := range byName {
		if profile.Balance <= 0 && profile.CapitalSharePercent <= 0 && profile.ProfitSharePercent <= 0 {
			continue
		}
		out = append(out, *profile)
	}
	return out
}

func rasulInvestorNameValid(name string) bool {
	name = strings.TrimSpace(name)
	if len(name) < 2 {
		return false
	}
	lower := strings.ToLower(name)
	switch lower {
	case "наш", "жанетта", "жаннетта":
		return true
	}
	for _, skip := range []string{"капитал", "прибыль", "инкасса", "расход", "приход", "доля", "сумма"} {
		if strings.Contains(lower, skip) {
			return false
		}
	}
	if strings.ContainsAny(name, "0123456789") && len(name) < 12 {
		return false
	}
	return true
}

func (s *Store) findOrCreateInvestorRasulLocked(merchantID string, profile rasulInvestorProfile, viewer *User) (*Investor, bool, error) {
	key := strings.ToLower(strings.TrimSpace(profile.Name))
	for _, investor := range s.Investors {
		if strings.ToLower(strings.TrimSpace(investor.Name)) != key {
			continue
		}
		if merchantID != "" && investor.MerchantID != "" && investor.MerchantID != merchantID {
			continue
		}
		if merchantID != "" && investor.MerchantID == "" {
			investor.MerchantID = merchantID
		}
		investor.Balance = profile.Balance
		investor.UpdatedAt = time.Now().UTC()
		return investor, false, nil
	}
	now := time.Now().UTC()
	investor := &Investor{
		ID:            newID(),
		MerchantID:    merchantID,
		Name:          strings.TrimSpace(profile.Name),
		Balance:       profile.Balance,
		EarnedBalance: 0,
		IsTest:        viewer != nil && s.isTestUserLocked(viewer),
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if s.Investors == nil {
		s.Investors = map[string]*Investor{}
	}
	s.Investors[investor.ID] = investor
	return investor, true, nil
}

func (s *Store) buildRasulInvestorAllocationsLocked(
	principal Money,
	profiles []rasulInvestorProfile,
	investorIDByName map[string]string,
	checkBalance bool,
) ([]ContractInvestorAllocation, error) {
	if principal <= 0 || len(profiles) == 0 {
		return nil, nil
	}
	var capTotal float64
	for _, profile := range profiles {
		if profile.CapitalSharePercent > 0 {
			capTotal += profile.CapitalSharePercent
		}
	}
	if capTotal <= 0 {
		return nil, nil
	}
	out := make([]ContractInvestorAllocation, 0, len(profiles))
	var allocated Money
	for _, profile := range profiles {
		if profile.CapitalSharePercent <= 0 {
			continue
		}
		investorID := investorIDByName[strings.ToLower(strings.TrimSpace(profile.Name))]
		if investorID == "" {
			continue
		}
		investor := s.Investors[investorID]
		if investor == nil {
			continue
		}
		amount := Money(math.Round(float64(principal) * profile.CapitalSharePercent / capTotal))
		if amount <= 0 {
			continue
		}
		if checkBalance && investor.Balance < amount {
			return nil, fmt.Errorf("у инвестора %s недостаточно средств (нужно %s)", investor.Name, formatRublesDisplay(amount))
		}
		incomePct := profile.ProfitSharePercent
		if incomePct <= 0 {
			incomePct = 100
		}
		out = append(out, ContractInvestorAllocation{
			InvestorID:    investorID,
			Amount:        amount,
			IncomePercent: normalizedIncomePercent(incomePct),
		})
		allocated += amount
	}
	if len(out) == 0 {
		return nil, nil
	}
	if allocated > principal {
		return nil, errors.New("сумма вложений инвесторов больше тела рассрочки")
	}
	return out, nil
}

func rasulProductKey(merchantID, name string) string {
	return strings.ToLower(strings.TrimSpace(merchantID)) + "|" + strings.ToLower(strings.TrimSpace(name))
}

func sheetExists(file *excelize.File, sheet string) bool {
	for _, name := range file.GetSheetList() {
		if name == sheet {
			return true
		}
	}
	return false
}

func parseSharePercent(value string) float64 {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	parsed := parseFloat(value)
	if parsed <= 0 {
		return 0
	}
	if parsed <= 1 {
		return parsed * 100
	}
	return parsed
}

func applyRasulScheduleDueDates(items []*ScheduleItem, dueDates []time.Time) {
	for i, item := range items {
		if i < len(dueDates) {
			item.DueDate = dueDates[i].Format("2006-01-02")
		}
	}
}

func adjustScheduleMonthly(items []*ScheduleItem, total, monthly Money) {
	if len(items) == 0 || monthly <= 0 {
		return
	}
	remaining := total
	for i, item := range items {
		amount := monthly
		if i == len(items)-1 {
			amount = remaining
		} else if amount > remaining {
			amount = remaining
		}
		remaining -= amount
		ratio := 1.0
		if item.TotalAmount > 0 {
			ratio = float64(amount) / float64(item.TotalAmount)
		}
		item.TotalAmount = amount
		item.PrincipalAmount = Money(math.Round(float64(item.PrincipalAmount) * ratio))
		item.InterestAmount = amount - item.PrincipalAmount
		if item.InterestAmount < 0 {
			item.InterestAmount = 0
			item.PrincipalAmount = amount
		}
	}
}

func (s *Store) applyRasulInstallmentPaidLocked(contract *Contract, item *ScheduleItem, amount Money, paidAt time.Time) paymentSummary {
	if contract == nil || item == nil || item.Status == "paid" {
		return paymentSummary{}
	}
	due := item.TotalAmount + item.PenaltyAmount - item.PaidAmount
	payAmount := amount
	if payAmount <= 0 {
		payAmount = due
	}
	if due > 0 && payAmount > due {
		payAmount = due
	}
	if payAmount <= 0 {
		return paymentSummary{}
	}
	paidDate := paidAt.Format("2006-01-02")
	item.PaidAmount = item.TotalAmount + item.PenaltyAmount
	item.Status = "paid"
	item.PaidDate = &paidDate
	summary := paymentSummary{PrincipalPaid: minMoney(item.PrincipalAmount, payAmount)}
	if payAmount > summary.PrincipalPaid {
		interestPaid := payAmount - summary.PrincipalPaid
		earned := s.investorInterestEarnedOnContractLocked(contract.ID)
		investorIncome := investorIncomeFromInterestPaid(contract, interestPaid, earned)
		summary.InvestorIncome = investorIncome
		summary.InstallmentIncome = interestPaid - investorIncome
	}
	// Баланс инвестора берётся с листа «И», не накапливаем возвраты повторно при импорте.
	return summary
}

func applyRasulPaidInstallments(s *Store, contract *Contract, schedule []*ScheduleItem, file *excelize.File, rowIdx int) int {
	paid := 0
	byNumber := map[int]*ScheduleItem{}
	for _, item := range schedule {
		byNumber[item.InstallmentNumber] = item
	}

	applyOne := func(number int, paidAt time.Time, amount Money) {
		item := byNumber[number]
		if item == nil || item.Status == "paid" {
			return
		}
		s.clearRasulImportPaymentForScheduleLocked(contract.ID, item.ID)
		summary := s.applyRasulInstallmentPaidLocked(contract, item, amount, paidAt)
		payAmount := summary.PrincipalPaid + summary.InstallmentIncome + summary.InvestorIncome + summary.PenaltyPaid
		if payAmount <= 0 {
			return
		}
		now := paidAt
		payment := &Payment{
			ID:                newID(),
			Number:            "P-IMP-" + strings.ToUpper(randomHex(4)),
			ContractID:        contract.ID,
			ClientID:          contract.ClientID,
			ScheduleID:        item.ID,
			Amount:            payAmount,
			Currency:          contract.Currency,
			Type:              "installment",
			Method:            "import",
			Status:            "completed",
			DueDate:           item.DueDate,
			PaidDate:          &now,
			InvestorIncome:    summary.InvestorIncome,
			InstallmentIncome: summary.InstallmentIncome,
			PrincipalPaid:     summary.PrincipalPaid,
			PenaltyPaid:       summary.PenaltyPaid,
			Notes:             "Импорт Excel «Расул»",
			CreatedAt:         now,
			UpdatedAt:         now,
		}
		s.Payments[payment.ID] = payment
		paid++
	}

	// Оплаченные взносы — только где в Excel заполнена сумма (кол. 21,23,…); даты в 5–16 без суммы — предстоящие.
	for i, amtCol := range rasulInstallmentAmtCols {
		amount := rasulMoney(file, rasulContractsSheet, rowIdx, amtCol)
		if amount <= 0 {
			continue
		}
		paidAt := time.Now().UTC()
		if i < len(rasulInstallmentDateCols) {
			if t, ok := rasulCellDate(file, rasulContractsSheet, rowIdx, rasulInstallmentDateCols[i]); ok {
				paidAt = t
			}
		}
		dateCol := amtCol + 1
		if t, ok := rasulCellDate(file, rasulContractsSheet, rowIdx, dateCol); ok {
			paidAt = t
		}
		applyOne(i+1, paidAt, amount)
	}

	return paid
}

func (s *Store) clearRasulImportPaymentForScheduleLocked(contractID, scheduleID string) {
	if s.Payments == nil || contractID == "" || scheduleID == "" {
		return
	}
	for id, payment := range s.Payments {
		if payment == nil || payment.ContractID != contractID || payment.ScheduleID != scheduleID {
			continue
		}
		if payment.Method != "import" {
			continue
		}
		delete(s.Payments, id)
	}
}

func rasulCellDisplayed(file *excelize.File, sheet string, row, col int) string {
	cell, _ := excelize.CoordinatesToCellName(col, row)
	value, err := file.GetCellValue(sheet, cell)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(value)
}

func rasulCell(file *excelize.File, sheet string, row, col int) string {
	cell, _ := excelize.CoordinatesToCellName(col, row)
	value, err := file.GetCellValue(sheet, cell, excelize.Options{RawCellValue: true})
	if err != nil {
		return ""
	}
	return strings.TrimSpace(value)
}

func rasulMoney(file *excelize.File, sheet string, row, col int) Money {
	raw := rasulCell(file, sheet, row, col)
	if amount := parseMoney(raw); amount > 0 {
		return amount
	}
	return parseMoneyLoose(rasulCellFormatted(file, sheet, row, col))
}

func rasulCellFormatted(file *excelize.File, sheet string, row, col int) string {
	cell, _ := excelize.CoordinatesToCellName(col, row)
	value, err := file.GetCellValue(sheet, cell)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(value)
}

func parseMoneyLoose(value string) Money {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	value = strings.ReplaceAll(value, "₽", "")
	value = strings.ReplaceAll(value, "руб.", "")
	value = strings.ReplaceAll(value, " ", "")
	value = strings.ReplaceAll(value, "\u00a0", "")
	if strings.Count(value, ",") == 1 && !strings.Contains(value, ".") {
		value = strings.ReplaceAll(value, ",", ".")
	}
	value = strings.ReplaceAll(value, ",", "")
	parsed, err := strconv.ParseFloat(value, 64)
	if err != nil {
		return 0
	}
	return Money(math.Round(parsed * 100))
}

func rasulCellDate(file *excelize.File, sheet string, row, col int) (time.Time, bool) {
	cell, _ := excelize.CoordinatesToCellName(col, row)
	value, err := file.GetCellValue(sheet, cell, excelize.Options{RawCellValue: true})
	if err != nil || strings.TrimSpace(value) == "" {
		return time.Time{}, false
	}
	if t, err := time.Parse("2006-01-02", strings.TrimSpace(value)); err == nil {
		return t, true
	}
	if t, err := time.Parse("01-02-06", strings.TrimSpace(value)); err == nil {
		return t, true
	}
	if t, err := time.Parse("02/01/06", strings.TrimSpace(value)); err == nil {
		return t, true
	}
	if t, err := time.Parse("2/1/2006", strings.TrimSpace(value)); err == nil {
		return t, true
	}
	if t, err := time.Parse("02/01/2006", strings.TrimSpace(value)); err == nil {
		return t, true
	}
	if serial, err := strconv.ParseFloat(strings.TrimSpace(value), 64); err == nil {
		if t, err := excelize.ExcelDateToTime(serial, false); err == nil {
			return t, true
		}
	}
	if t, err := time.Parse(time.RFC3339, value); err == nil {
		return t, true
	}
	return time.Time{}, false
}

func splitFIO(fio string) (string, string) {
	parts := strings.Fields(strings.TrimSpace(fio))
	if len(parts) == 0 {
		return "", ""
	}
	if len(parts) == 1 {
		return parts[0], "—"
	}
	return strings.Join(parts[:len(parts)-1], " "), parts[len(parts)-1]
}

func normalizePhone(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	digits := strings.Builder{}
	for _, r := range value {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	phone := digits.String()
	if len(phone) == 11 && phone[0] == '8' {
		phone = "7" + phone[1:]
	}
	if len(phone) == 10 {
		phone = "7" + phone
	}
	return phone
}

func formatExcelDateString(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if t, err := time.Parse("2006-01-02", value); err == nil {
		return t.Format("2006-01-02")
	}
	if serial, err := strconv.ParseFloat(value, 64); err == nil {
		if t, err := excelize.ExcelDateToTime(serial, false); err == nil {
			return t.Format("2006-01-02")
		}
	}
	return value
}
