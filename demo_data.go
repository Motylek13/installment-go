// demo_data.go — публичный демо-аккаунт продавца: начальное заполнение,
// ежедневный сброс данных и фоновый воркер сброса в полночь по UTC.
package main

import (
	"context"
	"fmt"
	"log"
	"math"
	"strings"
	"time"
)

// ─── Константы ───────────────────────────────────────────────────────────────

const (
	// DemoSellerEmail / DemoSellerPassword — публичные учётные данные демо-аккаунта.
	// Любой может войти и проверить работу платформы.
	DemoSellerEmail    = "demo@demo.ru"
	DemoSellerPassword = "demo123"

	demoSellerID   = "demo-seller-1"
	demoMerchantID = "demo-merchant-1"
	demoIDPrefix   = "demo-"
)

// isDemoAccount сообщает, является ли u защищённым демо-аккаунтом продавца.
// Для такого аккаунта заблокированы: смена пароля, смена email, удаление и деактивация.
func isDemoAccount(u *User) bool {
	if u == nil {
		return false
	}
	return u.ID == demoSellerID || strings.EqualFold(u.Email, DemoSellerEmail)
}

// ─── Спецификации товаров ─────────────────────────────────────────────────────

type demoProdSpec struct {
	id          string
	name        string
	priceRubles int64
	minTerm     int
	maxTerm     int
	markupPct   float64
}

var demoProdSpecs = []demoProdSpec{
	{"demo-product-1", "iPhone 15 Pro 256 ГБ", 119_990, 3, 24, 10},
	{"demo-product-2", "MacBook Air M2 8/256 ГБ", 149_990, 3, 24, 8},
	{"demo-product-3", "Samsung Galaxy S24 Ultra 256 ГБ", 99_990, 3, 18, 12},
	{"demo-product-4", "Телевизор LG OLED65C3RLA 65\"", 189_990, 6, 36, 15},
	{"demo-product-5", "Холодильник Bosch KGN56LWF0N", 89_990, 3, 18, 10},
	{"demo-product-6", "Стиральная машина Miele WCR870 WPS", 119_990, 3, 24, 12},
	{"demo-product-7", "Ноутбук Lenovo ThinkPad X1 Carbon Gen 11", 129_990, 3, 24, 10},
	{"demo-product-8", "Кофемашина De'Longhi Dinamica Plus ECAM 370.85", 69_990, 3, 12, 8},
}

// ─── Спецификации клиентов ────────────────────────────────────────────────────

type demoClientSpec struct {
	id        string
	firstName string
	lastName  string
	phone     string
	email     string
	passport  string
	birthDate string
	address   string
}

var demoClientSpecs = []demoClientSpec{
	{"demo-client-01", "Алексей", "Иванов", "+79161110001", "demo.cl01@demo.ru", "45 10 123456", "1985-03-12", "г. Москва, ул. Ленина, д. 1, кв. 10"},
	{"demo-client-02", "Мария", "Петрова", "+79162220002", "demo.cl02@demo.ru", "45 11 234567", "1990-07-24", "г. Санкт-Петербург, пр. Невский, д. 55, кв. 8"},
	{"demo-client-03", "Дмитрий", "Сидоров", "+79163330003", "demo.cl03@demo.ru", "45 12 345678", "1982-11-05", "г. Казань, ул. Баумана, д. 12"},
	{"demo-client-04", "Елена", "Козлова", "+79164440004", "demo.cl04@demo.ru", "45 13 456789", "1995-01-18", "г. Екатеринбург, ул. Мира, д. 3, кв. 25"},
	{"demo-client-05", "Андрей", "Новиков", "+79165550005", "demo.cl05@demo.ru", "45 14 567890", "1988-06-30", "г. Новосибирск, ул. Красный пр., д. 7"},
	{"demo-client-06", "Ольга", "Морозова", "+79166660006", "demo.cl06@demo.ru", "45 15 678901", "1992-04-14", "г. Нижний Новгород, ул. Большая, д. 20, кв. 4"},
	{"demo-client-07", "Сергей", "Волков", "+79167770007", "demo.cl07@demo.ru", "45 16 789012", "1979-09-03", "г. Самара, пр. Ленина, д. 45"},
	{"demo-client-08", "Наталья", "Лебедева", "+79168880008", "demo.cl08@demo.ru", "45 17 890123", "1993-12-21", "г. Омск, ул. Гагарина, д. 8, кв. 12"},
	{"demo-client-09", "Павел", "Соколов", "+79169990009", "demo.cl09@demo.ru", "45 18 901234", "1986-02-07", "г. Ростов-на-Дону, пр. Ворошиловский, д. 2"},
	{"demo-client-10", "Анна", "Попова", "+79160000010", "demo.cl10@demo.ru", "45 19 012345", "1997-08-16", "г. Уфа, ул. Советская, д. 33"},
	{"demo-client-11", "Михаил", "Зайцев", "+79161110011", "demo.cl11@demo.ru", "45 20 123456", "1983-05-25", "г. Красноярск, ул. Мира, д. 15, кв. 7"},
	{"demo-client-12", "Екатерина", "Смирнова", "+79162220012", "demo.cl12@demo.ru", "45 21 234567", "1991-10-09", "г. Пермь, ул. Ленина, д. 58"},
	{"demo-client-13", "Николай", "Кузнецов", "+79163330013", "demo.cl13@demo.ru", "45 22 345678", "1978-07-17", "г. Воронеж, пр. Революции, д. 40"},
	{"demo-client-14", "Татьяна", "Орлова", "+79164440014", "demo.cl14@demo.ru", "45 23 456789", "1994-03-28", "г. Волгоград, пр. Ленина, д. 10, кв. 3"},
	{"demo-client-15", "Иван", "Фёдоров", "+79165550015", "demo.cl15@demo.ru", "45 24 567890", "1987-11-11", "г. Краснодар, ул. Красная, д. 22"},
	{"demo-client-16", "Юлия", "Васильева", "+79166660016", "demo.cl16@demo.ru", "45 25 678901", "1996-06-04", "г. Саратов, ул. Кирова, д. 5"},
	{"demo-client-17", "Антон", "Громов", "+79167770017", "demo.cl17@demo.ru", "45 26 789012", "1984-01-22", "г. Тюмень, ул. Республики, д. 44"},
	{"demo-client-18", "Светлана", "Тихонова", "+79168880018", "demo.cl18@demo.ru", "45 27 890123", "1989-09-15", "г. Тольятти, Автозаводское ш., д. 9"},
	{"demo-client-19", "Роман", "Беляев", "+79169990019", "demo.cl19@demo.ru", "45 28 901234", "1981-04-30", "г. Ижевск, ул. Пушкинская, д. 17"},
	{"demo-client-20", "Вера", "Чернова", "+79160000020", "demo.cl20@demo.ru", "45 29 012345", "1998-12-06", "г. Барнаул, пр. Ленина, д. 51"},
	{"demo-client-21", "Константин", "Борисов", "+79161110021", "demo.cl21@demo.ru", "45 30 123456", "1980-08-19", "г. Хабаровск, ул. Муравьёва-Амурского, д. 6"},
	{"demo-client-22", "Людмила", "Макарова", "+79162220022", "demo.cl22@demo.ru", "45 31 234567", "1993-02-13", "г. Новокузнецк, пр. Металлургов, д. 28"},
	{"demo-client-23", "Виктор", "Комаров", "+79163330023", "demo.cl23@demo.ru", "45 32 345678", "1976-06-24", "г. Рязань, ул. Ленина, д. 36"},
	{"demo-client-24", "Галина", "Степанова", "+79164440024", "demo.cl24@demo.ru", "45 33 456789", "1990-11-02", "г. Астрахань, ул. Советская, д. 14"},
	{"demo-client-25", "Артём", "Панов", "+79165550025", "demo.cl25@demo.ru", "45 34 567890", "1986-07-08", "г. Липецк, пр. Победы, д. 3"},
}

// ─── Спецификации договоров ────────────────────────────────────────────────────
//
// clientIdx/prodIdx — 0-based индексы в demoClientSpecs/demoProdSpecs.
// startMonthsAgo   — как давно начался договор (AddDate(0, -N, 0) от now).
// paidMonths       — сколько ежемесячных платежей уже оплачено.
// Для статуса "active":    paidMonths = startMonthsAgo - 1 (текущий месяц pending).
// Для статуса "overdue":   paidMonths < startMonthsAgo - 1 (есть просроченные платежи).
// Для статуса "completed": paidMonths = termMonths (всё оплачено).
// Для статуса "cancelled": любой paidMonths; reconcile не трогает статус cancelled.

type demoContractSpec struct {
	num            int
	clientIdx      int
	prodIdx        int
	termMonths     int
	downRubles     int64
	startMonthsAgo int
	status         string
	paidMonths     int
}

var demoContractSpecs = []demoContractSpec{
	// ── Завершённые (15) ──────────────────────────────────────────────────────
	{1, 0, 0, 12, 0, 13, "completed", 12},       // Иванов — iPhone 15 Pro, 12 мес.
	{2, 1, 1, 12, 20_000, 13, "completed", 12},  // Петрова — MacBook Air, 12 мес., аванс 20к
	{3, 2, 2, 6, 0, 7, "completed", 6},           // Сидоров — Samsung S24, 6 мес.
	{4, 3, 3, 18, 30_000, 19, "completed", 18},  // Козлова — Телевизор LG, 18 мес., аванс 30к
	{5, 4, 0, 12, 0, 13, "completed", 12},        // Новиков — iPhone 15 Pro, 12 мес.
	{6, 5, 6, 12, 0, 13, "completed", 12},        // Морозова — Lenovo ThinkPad, 12 мес.
	{7, 6, 1, 24, 0, 25, "completed", 24},        // Волков — MacBook Air, 24 мес.
	{8, 7, 4, 12, 0, 13, "completed", 12},        // Лебедева — Холодильник Bosch, 12 мес.
	{9, 8, 5, 12, 10_000, 13, "completed", 12},  // Соколов — Стиральная Miele, 12 мес., аванс 10к
	{10, 9, 7, 6, 0, 7, "completed", 6},          // Попова — Кофемашина De'Longhi, 6 мес.
	{11, 10, 2, 12, 0, 13, "completed", 12},      // Зайцев — Samsung S24, 12 мес.
	{12, 11, 0, 6, 0, 7, "completed", 6},         // Смирнова — iPhone 15 Pro, 6 мес.
	{13, 12, 6, 12, 10_000, 13, "completed", 12}, // Кузнецов — Lenovo ThinkPad, 12 мес., аванс 10к
	{14, 13, 3, 12, 50_000, 13, "completed", 12}, // Орлова — ТВ LG, 12 мес., аванс 50к
	{15, 14, 1, 6, 0, 7, "completed", 6},         // Фёдоров — MacBook Air, 6 мес.

	// ── Активные (20) ─────────────────────────────────────────────────────────
	{16, 15, 0, 12, 0, 4, "active", 3},            // Васильева — iPhone 15 Pro, 12 мес., 3 оплачено
	{17, 16, 1, 18, 20_000, 5, "active", 4},       // Громов — MacBook Air, 18 мес., 4 оплачено
	{18, 17, 2, 12, 0, 3, "active", 2},             // Тихонова — Samsung S24, 12 мес., 2 оплачено
	{19, 18, 3, 24, 30_000, 6, "active", 5},       // Беляев — ТВ LG, 24 мес., 5 оплачено
	{20, 19, 4, 12, 0, 2, "active", 1},             // Чернова — Bosch, 12 мес., 1 оплачен
	{21, 20, 5, 12, 10_000, 4, "active", 3},       // Борисов — Miele, 12 мес., 3 оплачено
	{22, 21, 6, 24, 0, 7, "active", 6},             // Макарова — Lenovo, 24 мес., 6 оплачено
	{23, 22, 7, 12, 0, 3, "active", 2},             // Комаров — De'Longhi, 12 мес., 2 оплачено
	{24, 23, 0, 18, 20_000, 5, "active", 4},       // Степанова — iPhone 15 Pro, 18 мес., 4 оплачено
	{25, 24, 1, 12, 0, 4, "active", 3},             // Панов — MacBook Air, 12 мес., 3 оплачено
	{26, 0, 6, 12, 0, 3, "active", 2},              // Иванов — Lenovo ThinkPad (2-й договор), 2 оплачено
	{27, 1, 3, 18, 30_000, 6, "active", 5},        // Петрова — ТВ LG, 18 мес., 5 оплачено
	{28, 2, 0, 12, 0, 5, "active", 4},              // Сидоров — iPhone 15 Pro (2-й), 4 оплачено
	{29, 3, 5, 12, 0, 2, "active", 1},              // Козлова — Miele (2-й), 1 оплачен
	{30, 4, 2, 6, 0, 3, "active", 2},               // Новиков — Samsung S24, 6 мес., 2 оплачено
	{31, 5, 4, 12, 15_000, 4, "active", 3},        // Морозова — Bosch, 12 мес., аванс 15к, 3 оплачено
	{32, 6, 1, 24, 30_000, 6, "active", 5},        // Волков — MacBook Air, 24 мес., аванс 30к, 5 оплачено
	{33, 7, 0, 6, 0, 3, "active", 2},               // Лебедева — iPhone 15 Pro, 6 мес., 2 оплачено
	{34, 8, 7, 12, 0, 4, "active", 3},              // Соколов — Кофемашина, 12 мес., 3 оплачено
	{35, 9, 6, 12, 0, 5, "active", 4},              // Попова — Lenovo ThinkPad, 12 мес., 4 оплачено

	// ── С просрочкой (12) ──────────────────────────────────────────────────────
	{36, 10, 0, 12, 0, 5, "overdue", 3},            // Зайцев — iPhone, 3 опл., 4-5 просрочены
	{37, 11, 1, 12, 0, 4, "overdue", 2},             // Смирнова — MacBook, 2 опл., 3-4 просрочены
	{38, 12, 2, 6, 0, 4, "overdue", 2},              // Кузнецов — Samsung, 6 мес., 2 опл.
	{39, 13, 3, 12, 30_000, 5, "overdue", 3},       // Орлова — ТВ LG, аванс 30к, 3 опл.
	{40, 14, 4, 12, 0, 5, "overdue", 3},             // Фёдоров — Bosch, 3 опл.
	{41, 15, 5, 6, 0, 3, "overdue", 1},              // Васильева — Miele, 6 мес., 1 опл.
	{42, 16, 6, 12, 0, 3, "overdue", 1},             // Громов — Lenovo, 1 оплачен
	{43, 17, 7, 12, 0, 4, "overdue", 2},             // Тихонова — Кофемашина, 2 опл.
	{44, 18, 0, 6, 0, 3, "overdue", 1},              // Беляев — iPhone, 6 мес., 1 опл.
	{45, 19, 2, 12, 0, 5, "overdue", 3},             // Чернова — Samsung, 3 опл.
	{46, 20, 1, 6, 0, 4, "overdue", 2},              // Борисов — MacBook, 6 мес., 2 опл.
	{47, 21, 4, 6, 0, 3, "overdue", 1},              // Макарова — Bosch, 6 мес., 1 опл.

	// ── Расторгнутые (5) ─────────────────────────────────────────────────────
	{48, 22, 0, 12, 0, 4, "cancelled", 1},           // Комаров — iPhone, 1 оплачен
	{49, 23, 3, 12, 50_000, 5, "cancelled", 2},      // Степанова — ТВ LG, аванс 50к, 2 опл.
	{50, 24, 1, 6, 0, 5, "cancelled", 1},             // Панов — MacBook, 6 мес., 1 опл.
	{51, 0, 2, 12, 0, 4, "cancelled", 1},             // Иванов — Samsung (3-й договор), 1 опл.
	{52, 1, 6, 12, 0, 5, "cancelled", 2},             // Петрова — Lenovo (2-й), 2 опл.
}

// ─── Расчёт сумм договора ─────────────────────────────────────────────────────

type demoContractAmounts struct {
	principal    Money
	commission   Money
	totalAmount  Money
	downPayment  Money
	monthlyFirst Money // первый платёж (divideMoney index 1)
}

func calcDemoContractAmounts(priceRubles, downRubles int64, termMonths int, markupPct float64) demoContractAmounts {
	price := Money(priceRubles * 100)
	down := Money(downRubles * 100)
	principal := price - down
	commission := Money(math.Round(float64(principal) * markupPct / 100))
	total := principal + commission
	return demoContractAmounts{
		principal:    principal,
		commission:   commission,
		totalAmount:  total,
		downPayment:  down,
		monthlyFirst: divideMoney(total, termMonths, 1),
	}
}

// ─── Заполнение данных ────────────────────────────────────────────────────────

// seedDemoDataLocked создаёт всех демо-клиентов, товары, договоры,
// график платежей и записи об оплатах.
// ВАЖНО: вызывается с удержанием store.mu.Lock().
func (a *App) seedDemoDataLocked(now time.Time) {
	s := a.store

	// --- Товары ---
	for _, ps := range demoProdSpecs {
		if _, exists := s.Products[ps.id]; exists {
			continue
		}
		terms := make([]ProductTerm, 0)
		for m := ps.minTerm; m <= ps.maxTerm; m += 3 {
			terms = append(terms, ProductTerm{Months: m, MarkupPercent: ps.markupPct})
		}
		if ps.maxTerm%3 != 0 || ps.maxTerm < ps.minTerm {
			terms = append(terms, ProductTerm{Months: ps.maxTerm, MarkupPercent: ps.markupPct})
		}
		s.Products[ps.id] = &Product{
			ID:                   ps.id,
			MerchantID:           demoMerchantID,
			Name:                 ps.name,
			Price:                Money(ps.priceRubles * 100),
			Currency:             defaultCurrency,
			MinInstallmentPeriod: ps.minTerm,
			MaxInstallmentPeriod: ps.maxTerm,
			MinDownPayment:       0,
			InstallmentTerms:     terms,
			InstallmentAvailable: true,
			Active:               true,
			CreatedAt:            now,
			UpdatedAt:            now,
		}
	}

	// --- Клиенты ---
	for _, cs := range demoClientSpecs {
		if _, exists := s.Users[cs.id]; exists {
			// При сбросе клиенты удаляются и пересоздаются; но на случай повторного bootstrap:
			continue
		}
		s.Users[cs.id] = &User{
			ID:            cs.id,
			Email:         cs.email,
			Role:          "buyer",
			FirstName:     cs.firstName,
			LastName:      cs.lastName,
			Phone:         cs.phone,
			Phones:        []string{cs.phone},
			Passport:      cs.passport,
			BirthDate:     cs.birthDate,
			Address:       cs.address,
			EmailVerified: true,
			IsTest:        true,
			CreatedAt:     now,
			UpdatedAt:     now,
		}
	}

	// --- Договоры, графики, платежи ---
	for _, cs := range demoContractSpecs {
		contractID := fmt.Sprintf("demo-contract-%d", cs.num)
		if _, exists := s.Contracts[contractID]; exists {
			continue
		}

		prod := demoProdSpecs[cs.prodIdx]
		client := demoClientSpecs[cs.clientIdx]
		amounts := calcDemoContractAmounts(prod.priceRubles, cs.downRubles, cs.termMonths, prod.markupPct)

		startDate := now.AddDate(0, -cs.startMonthsAgo, 0).UTC().Truncate(24 * time.Hour)
		endDate := startDate.AddDate(0, cs.termMonths, 0)

		contract := &Contract{
			ID:             contractID,
			Number:         fmt.Sprintf("DEMO-%04d", cs.num),
			ClientID:       client.id,
			MerchantID:     demoMerchantID,
			ProductID:      prod.id,
			TotalAmount:    amounts.totalAmount,
			Currency:       defaultCurrency,
			TermMonths:     cs.termMonths,
			MonthlyPayment: amounts.monthlyFirst,
			DownPayment:    amounts.downPayment,
			InterestRate:   prod.markupPct,
			Commission:     amounts.commission,
			Status:         cs.status,
			StartDate:      startDate.Format("2006-01-02"),
			EndDate:        endDate.Format("2006-01-02"),
			CreatedAt:      startDate,
			UpdatedAt:      now,
		}

		// Создаём график платежей.
		var totalPaid Money
		for i := 1; i <= cs.termMonths; i++ {
			schedID := fmt.Sprintf("demo-si-%d-%d", cs.num, i)
			dueDate := startDate.AddDate(0, i, 0)
			dueDateStr := dueDate.Format("2006-01-02")

			principalPart := divideMoney(amounts.principal, cs.termMonths, i)
			interestPart := divideMoney(amounts.commission, cs.termMonths, i)
			itemTotal := principalPart + interestPart

			item := &ScheduleItem{
				ID:                schedID,
				ContractID:        contractID,
				InstallmentNumber: i,
				PrincipalAmount:   principalPart,
				InterestAmount:    interestPart,
				TotalAmount:       itemTotal,
				Currency:          defaultCurrency,
				DueDate:           dueDateStr,
				Status:            "pending",
			}

			if i <= cs.paidMonths {
				item.Status = "paid"
				item.PaidAmount = itemTotal
				paidDateStr := dueDateStr
				item.PaidDate = &paidDateStr
				totalPaid += itemTotal

				// Создаём запись об оплате.
				payID := fmt.Sprintf("demo-pay-%d-%d", cs.num, i)
				paidAt := dueDate
				s.Payments[payID] = &Payment{
					ID:             payID,
					Number:         fmt.Sprintf("DEMO-P-%04d-%d", cs.num, i),
					ContractID:     contractID,
					ClientID:       client.id,
					ScheduleID:     schedID,
					Amount:         itemTotal,
					Currency:       defaultCurrency,
					Type:           "installment",
					Method:         demoPaymentMethod(i),
					Status:         "paid",
					DueDate:        dueDateStr,
					PaidDate:       &paidAt,
					PrincipalPaid:  principalPart,
					CreatedAt:      dueDate,
					UpdatedAt:      dueDate,
				}
			}

			s.Schedules[schedID] = item
		}

		contract.TotalPaid = totalPaid
		contract.Remaining = amounts.totalAmount - totalPaid
		if contract.Remaining < 0 {
			contract.Remaining = 0
		}

		s.Contracts[contractID] = contract
	}
}

// demoPaymentMethod возвращает метод оплаты для i-го платежа (для разнообразия данных).
func demoPaymentMethod(i int) string {
	methods := []string{"card", "cash", "card", "card", "cash", "card"}
	return methods[(i-1)%len(methods)]
}

// ─── Удаление демо-данных ──────────────────────────────────────────────────────

// removeDemoDataLocked удаляет всех демо-клиентов, их договоры, графики и платежи.
// Продавец, магазин и товары при этом НЕ удаляются (только обновляются при сбросе).
// ВАЖНО: вызывается с удержанием store.mu.Lock().
func (a *App) removeDemoDataLocked() {
	s := a.store

	// Удаляем договоры, графики, платежи, связанные с демо-магазином.
	for id, contract := range s.Contracts {
		if contract.MerchantID != demoMerchantID {
			continue
		}
		contractID := id
		// Графики.
		for sid, item := range s.Schedules {
			if item.ContractID == contractID {
				delete(s.Schedules, sid)
			}
		}
		// Платежи.
		for pid, pay := range s.Payments {
			if pay.ContractID == contractID {
				delete(s.Payments, pid)
			}
		}
		delete(s.Contracts, contractID)
	}

	// Удаляем демо-клиентов (buyer с ID demo-client-*).
	for id := range s.Users {
		if strings.HasPrefix(id, demoIDPrefix+"client-") {
			// Убираем связанные SellerClientLinks, ClientPortalShares, ClientDataChanges.
			for lid, link := range s.SellerClientLinks {
				if link.ClientID == id {
					delete(s.SellerClientLinks, lid)
				}
			}
			for sid, share := range s.ClientPortalShares {
				if share.ClientID == id {
					delete(s.ClientPortalShares, sid)
				}
			}
			for cid, change := range s.ClientDataChanges {
				if change.ClientID == id {
					delete(s.ClientDataChanges, cid)
				}
			}
			delete(s.Users, id)
		}
	}
}

// ─── Bootstrap и Reset ────────────────────────────────────────────────────────

// bootstrapDemo создаёт демо-продавца и магазин (если ещё не существуют),
// а затем заполняет тестовые данные при первом запуске.
func (a *App) bootstrapDemo() {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()

	now := time.Now().UTC()

	// Создаём демо-продавца.
	seller := a.store.Users[demoSellerID]
	if seller == nil {
		seller = &User{
			ID:            demoSellerID,
			Email:         DemoSellerEmail,
			PasswordHash:  hashPassword(DemoSellerPassword),
			Role:          "seller",
			FirstName:     "Демо",
			LastName:      "Продавец",
			EmailVerified: true,
			IsTest:        true,
			CreatedAt:     now,
			UpdatedAt:     now,
		}
		a.store.Users[demoSellerID] = seller
		log.Printf("demo: создан продавец %s", DemoSellerEmail)
	} else {
		// Гарантируем корректность флагов при обновлении.
		seller.Role = "seller"
		seller.IsTest = true
		seller.EmailVerified = true
	}

	// Создаём демо-магазин.
	if _, exists := a.store.Merchants[demoMerchantID]; !exists {
		a.store.Merchants[demoMerchantID] = &Merchant{
			ID:        demoMerchantID,
			UserID:    demoSellerID,
			Code:      "DEMO",
			Name:      "Магазин техники «Элемент»",
			Email:     DemoSellerEmail,
			Active:    true,
			IsTest:    true,
			CreatedAt: now,
			UpdatedAt: now,
		}
		log.Printf("demo: создан магазин %s", demoMerchantID)
	}

	// Заполняем тестовые данные только если договоров нет.
	hasContracts := false
	for _, c := range a.store.Contracts {
		if c.MerchantID == demoMerchantID {
			hasContracts = true
			break
		}
	}
	if !hasContracts {
		a.seedDemoDataLocked(now)
		log.Printf("demo: начальное заполнение данных завершено (%d договоров)", len(demoContractSpecs))
	}

	if err := a.store.persistLocked(); err != nil {
		log.Printf("demo: bootstrap persist error: %v", err)
	}
}

// resetDemoData сбрасывает все демо-данные до начального состояния:
// удаляет клиентов, договоры, графики, платежи и заново их создаёт.
// Пароль продавца тоже сбрасывается (на случай если кто-то обошёл защиту).
func (a *App) resetDemoData() {
	a.store.mu.Lock()
	defer a.store.mu.Unlock()

	now := time.Now().UTC()

	// Сброс пароля продавца.
	if seller := a.store.Users[demoSellerID]; seller != nil {
		seller.PasswordHash = hashPassword(DemoSellerPassword)
		seller.PendingEmail = ""
		seller.UpdatedAt = now
	}

	// Удаляем старые данные и заново заполняем.
	a.removeDemoDataLocked()
	a.seedDemoDataLocked(now)

	if err := a.store.persistLocked(); err != nil {
		log.Printf("demo: reset persist error: %v", err)
		return
	}
	log.Printf("demo: данные сброшены в %s", now.Format(time.RFC3339))
}

// ─── Ночной воркер сброса ──────────────────────────────────────────────────────

// startDemoResetWorker запускает фоновую горутину, которая каждую ночь
// в 00:00 UTC сбрасывает демо-данные до начального состояния.
func (a *App) startDemoResetWorker(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(30 * time.Minute)
		defer ticker.Stop()
		var lastReset string
		for {
			select {
			case <-ctx.Done():
				return
			case t := <-ticker.C:
				utc := t.UTC()
				if utc.Hour() != 0 {
					continue
				}
				today := utc.Format("2006-01-02")
				if lastReset == today {
					continue
				}
				lastReset = today
				log.Printf("demo: запуск ночного сброса данных (%s)", today)
				a.resetDemoData()
			}
		}
	}()
	log.Printf("background worker: demo reset (daily at 00:00 UTC)")
}
