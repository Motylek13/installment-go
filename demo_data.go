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
	{"demo-product-6", "Стиральная машина Miele WCR870", 119_990, 3, 24, 12},
	{"demo-product-7", "Ноутбук Lenovo ThinkPad X1", 129_990, 3, 24, 10},
	{"demo-product-8", "Кофемашина De'Longhi Dinamica", 69_990, 3, 12, 8},
	{"demo-product-9", "Игровой ноутбук MSI Raider GE78", 259_990, 6, 36, 12},
	{"demo-product-10", "Пылесос Dyson V15 Detect", 54_990, 3, 12, 8},
}

// ─── Спецификации инвесторов ──────────────────────────────────────────────────

type demoInvestorSpec struct {
	id                   string
	name                 string
	email                string
	phone                string
	incomeMode           string
	defaultIncomePercent float64
	balanceRubles        int64
	earnedBalanceRubles  int64
}

var demoInvestorSpecs = []demoInvestorSpec{
	{
		id:                   "demo-investor-1",
		name:                 "Сергей Громов",
		email:                "s.gromov@mail.ru",
		phone:                "+79101234561",
		incomeMode:           "percentage",
		defaultIncomePercent: 8.0,
		balanceRubles:        3_000_000,
		earnedBalanceRubles:  240_000,
	},
	{
		id:                   "demo-investor-2",
		name:                 "Татьяна Белова",
		email:                "t.belova@gmail.com",
		phone:                "+79101234562",
		incomeMode:           "percentage",
		defaultIncomePercent: 7.5,
		balanceRubles:        2_000_000,
		earnedBalanceRubles:  156_000,
	},
	{
		id:                   "demo-investor-3",
		name:                 "Виктор Кузьмин",
		email:                "v.kuzmin@yandex.ru",
		phone:                "+79101234563",
		incomeMode:           "percentage",
		defaultIncomePercent: 9.0,
		balanceRubles:        1_500_000,
		earnedBalanceRubles:  98_000,
	},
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
	// 0-24 (demo-client-01..25)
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
	// 25-49 (demo-client-26..50)
	{"demo-client-26", "Максим", "Рогов", "+79166110026", "demo.cl26@demo.ru", "45 35 111126", "1987-04-11", "г. Москва, пр. Мира, д. 56"},
	{"demo-client-27", "Ирина", "Петухова", "+79167220027", "demo.cl27@demo.ru", "45 36 222227", "1993-09-23", "г. СПб, ул. Садовая, д. 3"},
	{"demo-client-28", "Владимир", "Корнеев", "+79168330028", "demo.cl28@demo.ru", "45 37 333328", "1980-12-07", "г. Краснодар, ул. Мира, д. 9"},
	{"demo-client-29", "Кристина", "Лобанова", "+79169440029", "demo.cl29@demo.ru", "45 38 444429", "1997-03-15", "г. Воронеж, пр. Революции, д. 11"},
	{"demo-client-30", "Павел", "Афанасьев", "+79160550030", "demo.cl30@demo.ru", "45 39 555530", "1984-07-28", "г. Самара, пр. Победы, д. 22"},
	{"demo-client-31", "Оксана", "Колесникова", "+79161660031", "demo.cl31@demo.ru", "45 40 666631", "1991-11-02", "г. Казань, ул. Пушкина, д. 7"},
	{"demo-client-32", "Александр", "Некрасов", "+79162770032", "demo.cl32@demo.ru", "45 41 777732", "1979-05-19", "г. Ростов-на-Дону, ул. Садовая, д. 15"},
	{"demo-client-33", "Нина", "Кириллова", "+79163880033", "demo.cl33@demo.ru", "45 42 888833", "1995-08-30", "г. Екатеринбург, пр. Ленина, д. 44"},
	{"demo-client-34", "Тимур", "Рашидов", "+79164990034", "demo.cl34@demo.ru", "45 43 999934", "1988-01-14", "г. Уфа, ул. Октябрьская, д. 6"},
	{"demo-client-35", "Зоя", "Богданова", "+79165101035", "demo.cl35@demo.ru", "45 44 000035", "1992-06-25", "г. Пермь, ул. Советская, д. 33"},
	{"demo-client-36", "Денис", "Кравцов", "+79166212036", "demo.cl36@demo.ru", "45 45 121136", "1983-10-08", "г. Омск, пр. Маркса, д. 18"},
	{"demo-client-37", "Алина", "Исаева", "+79167323037", "demo.cl37@demo.ru", "45 46 232237", "1996-02-17", "г. Новосибирск, ул. Гоголя, д. 25"},
	{"demo-client-38", "Кирилл", "Полянский", "+79168434038", "demo.cl38@demo.ru", "45 47 343338", "1981-04-03", "г. Красноярск, пр. Мира, д. 7"},
	{"demo-client-39", "Марина", "Соловьёва", "+79169545039", "demo.cl39@demo.ru", "45 48 454439", "1994-09-12", "г. Волгоград, ул. Ленина, д. 3"},
	{"demo-client-40", "Игорь", "Тарасов", "+79160656040", "demo.cl40@demo.ru", "45 49 565540", "1977-12-29", "г. Ижевск, пр. Кирова, д. 55"},
	{"demo-client-41", "Валентина", "Яковлева", "+79161767041", "demo.cl41@demo.ru", "45 50 676641", "1990-03-16", "г. Тольятти, ул. Революционная, д. 8"},
	{"demo-client-42", "Никита", "Шаповалов", "+79162878042", "demo.cl42@demo.ru", "45 51 787742", "1986-07-04", "г. Саратов, пр. Победы, д. 14"},
	{"demo-client-43", "Людмила", "Дорофеева", "+79163989043", "demo.cl43@demo.ru", "45 52 898843", "1998-11-21", "г. Астрахань, ул. Победы, д. 2"},
	{"demo-client-44", "Борис", "Гусев", "+79164090044", "demo.cl44@demo.ru", "45 53 909944", "1975-05-06", "г. Тюмень, пр. Ленина, д. 38"},
	{"demo-client-45", "Лариса", "Воробьёва", "+79165101045", "demo.cl45@demo.ru", "45 54 010045", "1993-08-13", "г. Хабаровск, ул. Карла Маркса, д. 21"},
	{"demo-client-46", "Станислав", "Калинин", "+79166212046", "demo.cl46@demo.ru", "45 55 121146", "1982-01-27", "г. Рязань, пр. Победы, д. 5"},
	{"demo-client-47", "Надежда", "Минаева", "+79167323047", "demo.cl47@demo.ru", "45 56 232247", "1997-06-09", "г. Барнаул, ул. Советская, д. 16"},
	{"demo-client-48", "Фёдор", "Митрофанов", "+79168434048", "demo.cl48@demo.ru", "45 57 343348", "1985-10-31", "г. Липецк, пр. Мира, д. 40"},
	{"demo-client-49", "Полина", "Захарова", "+79169545049", "demo.cl49@demo.ru", "45 58 454449", "1999-04-18", "г. Нижний Новгород, ул. Горького, д. 12"},
	{"demo-client-50", "Руслан", "Ибрагимов", "+79160656050", "demo.cl50@demo.ru", "45 59 565550", "1987-08-22", "г. Воронеж, пр. Ленина, д. 99"},
}

// demoClientCreatedAt возвращает дату создания клиента по его индексу (0-based).
func demoClientCreatedAt(idx int, firstOfCurrentMonth time.Time) time.Time {
	var monthsBack, day int
	switch {
	case idx < 10:
		monthsBack, day = 5, 3
	case idx < 20:
		monthsBack, day = 4, 5
	case idx < 30:
		monthsBack, day = 3, 7
	case idx < 40:
		monthsBack, day = 2, 4
	default:
		monthsBack, day = 1, 6
	}
	base := firstOfCurrentMonth.AddDate(0, -monthsBack, 0)
	return time.Date(base.Year(), base.Month(), day, 0, 0, 0, 0, time.UTC)
}

// ─── Спецификации договоров ────────────────────────────────────────────────────

type demoContractSpec struct {
	num         int
	clientIdx   int    // 0-based index into demoClientSpecs
	prodIdx     int    // 0-based index into demoProdSpecs
	termMonths  int
	downRubles  int64
	investorIdx int    // -1=none, 0/1/2 = index into demoInvestorSpecs
	startMonth  int    // months back from first of current month (0=current month)
	startDay    int    // day of that month (1-28)
	status      string // "active","completed","overdue","cancelled"
	paidMonths  int    // how many monthly installments already paid
}

var demoContractSpecs = []demoContractSpec{
	// ── Dec 2025 (startMonth=5, day=5) ──
	{1, 0, 8, 24, 0, 0, 5, 5, "active", 5},      // Иванов — MSI 24м, инвестор0
	{2, 1, 1, 12, 20000, 1, 5, 5, "active", 5},   // Петрова — MacBook 12м, инвестор1
	{3, 2, 3, 18, 30000, -1, 5, 5, "active", 5},  // Сидоров — ТВ LG 18м
	{4, 3, 0, 12, 0, -1, 5, 5, "active", 5},      // Козлова — iPhone 12м
	{5, 4, 6, 12, 0, 2, 5, 5, "active", 5},       // Новиков — Lenovo 12м, инвестор2
	{6, 5, 9, 3, 0, -1, 5, 5, "completed", 3},    // Морозова — Dyson 3м ЗАВЕРШЁН
	{7, 6, 2, 3, 0, -1, 5, 5, "completed", 3},    // Волков — Samsung 3м ЗАВЕРШЁН
	{8, 7, 4, 18, 0, 0, 5, 5, "active", 5},       // Лебедева — Bosch 18м, инвестор0

	// ── Jan 2026 (startMonth=4, day=10) ──
	{9, 8, 0, 12, 0, -1, 4, 10, "active", 4},      // Соколов — iPhone 12м
	{10, 9, 1, 18, 20000, 1, 4, 10, "active", 4},  // Попова — MacBook 18м, инвестор1
	{11, 10, 8, 24, 50000, 0, 4, 10, "active", 4}, // Зайцев — MSI 24м, инвестор0
	{12, 11, 3, 4, 30000, -1, 4, 10, "completed", 4}, // Смирнова — ТВ LG 4м ЗАВЕРШЁН
	{13, 12, 5, 12, 10000, -1, 4, 10, "active", 4},   // Кузнецов — Miele 12м
	{14, 13, 2, 4, 0, -1, 4, 10, "completed", 4},     // Орлова — Samsung 4м ЗАВЕРШЁН
	{15, 14, 6, 12, 0, 2, 4, 10, "active", 4},        // Фёдоров — Lenovo 12м, инвестор2
	{16, 15, 7, 12, 0, -1, 4, 10, "active", 4},       // Васильева — Кофемашина 12м
	{17, 16, 0, 18, 0, 0, 4, 10, "active", 4},        // Громов — iPhone 18м, инвестор0
	{18, 17, 1, 12, 20000, 1, 4, 10, "active", 4},    // Тихонова — MacBook 12м, инвестор1
	{19, 18, 9, 4, 0, -1, 4, 10, "completed", 4},     // Беляев — Dyson 4м ЗАВЕРШЁН
	{20, 19, 4, 12, 0, -1, 4, 10, "active", 4},       // Чернова — Bosch 12м

	// ── Feb 2026 (startMonth=3, day=15) ──
	{21, 20, 0, 12, 0, -1, 3, 15, "active", 3},       // Борисов — iPhone 12м
	{22, 21, 1, 24, 0, 0, 3, 15, "active", 3},        // Макарова — MacBook 24м, инвестор0
	{23, 22, 3, 18, 30000, 1, 3, 15, "active", 3},    // Комаров — ТВ LG 18м, инвестор1
	{24, 23, 8, 24, 0, 0, 3, 15, "active", 3},        // Степанова — MSI 24м, инвестор0
	{25, 24, 2, 3, 0, -1, 3, 15, "completed", 3},     // Панов — Samsung 3м ЗАВЕРШЁН
	{26, 25, 5, 12, 10000, -1, 3, 15, "active", 3},   // Рогов — Miele 12м
	{27, 26, 6, 18, 0, 2, 3, 15, "active", 3},        // Петухова — Lenovo 18м, инвестор2
	{28, 27, 0, 12, 0, 1, 3, 15, "active", 3},        // Корнеев — iPhone 12м, инвестор1
	{29, 28, 4, 12, 0, -1, 3, 15, "active", 3},       // Лобанова — Bosch 12м
	{30, 29, 7, 12, 0, -1, 3, 15, "active", 3},       // Афанасьев — Кофемашина 12м
	{31, 30, 1, 12, 0, 0, 3, 15, "active", 3},        // Колесникова — MacBook 12м, инвестор0
	{32, 31, 9, 3, 0, -1, 3, 15, "completed", 3},     // Некрасов — Dyson 3м ЗАВЕРШЁН
	{33, 32, 3, 24, 50000, 1, 3, 15, "active", 3},    // Кириллова — ТВ LG 24м, инвестор1
	{34, 33, 8, 24, 0, -1, 3, 15, "active", 3},       // Рашидов — MSI 24м
	{35, 34, 0, 12, 0, 0, 3, 15, "active", 3},        // Богданова — iPhone 12м, инвестор0

	// ── Mar 2026 (startMonth=2, day=20) ──
	{36, 35, 1, 24, 0, 1, 2, 20, "active", 2},        // Кравцов — MacBook 24м, инвестор1
	{37, 36, 0, 12, 0, -1, 2, 20, "active", 2},       // Исаева — iPhone 12м
	{38, 37, 8, 24, 50000, 0, 2, 20, "active", 2},    // Полянский — MSI 24м, инвестор0
	{39, 38, 3, 18, 30000, 1, 2, 20, "active", 2},    // Соловьёва — ТВ LG 18м, инвестор1
	{40, 39, 5, 12, 10000, -1, 2, 20, "active", 2},   // Тарасов — Miele 12м
	{41, 40, 6, 12, 0, 2, 2, 20, "active", 2},        // Яковлева — Lenovo 12м, инвестор2
	{42, 41, 2, 12, 0, -1, 2, 20, "active", 2},       // Шаповалов — Samsung 12м
	{43, 42, 7, 12, 0, -1, 2, 20, "active", 2},       // Дорофеева — Кофемашина 12м
	{44, 43, 0, 18, 20000, 0, 2, 20, "active", 2},    // Гусев — iPhone 18м, инвестор0
	{45, 44, 1, 12, 0, 1, 2, 20, "active", 2},        // Воробьёва — MacBook 12м, инвестор1
	{46, 45, 4, 12, 0, -1, 2, 20, "active", 2},       // Калинин — Bosch 12м
	{47, 46, 9, 12, 0, -1, 2, 20, "active", 2},       // Минаева — Dyson 12м
	{48, 47, 8, 12, 0, 0, 2, 20, "active", 2},        // Митрофанов — MSI 12м, инвестор0
	{49, 48, 3, 12, 50000, 2, 2, 20, "active", 2},    // Захарова — ТВ LG 12м, инвестор2
	{50, 49, 0, 12, 0, -1, 2, 20, "active", 2},       // Ибрагимов — iPhone 12м
	{51, 0, 6, 24, 0, 1, 2, 20, "active", 2},         // Иванов2 — Lenovo 24м, инвестор1
	{52, 1, 5, 12, 10000, -1, 2, 20, "active", 2},    // Петрова2 — Miele 12м
	{53, 2, 2, 12, 0, -1, 2, 20, "active", 2},        // Сидоров2 — Samsung 12м

	// ── Apr 2026 (startMonth=1, day=5) ──
	{54, 3, 0, 12, 0, -1, 1, 5, "active", 1},         // Козлова2 — iPhone 12м
	{55, 4, 1, 24, 0, 0, 1, 5, "active", 1},           // Новиков2 — MacBook 24м, инвестор0
	{56, 5, 8, 24, 50000, 1, 1, 5, "active", 1},       // Морозова2 — MSI 24м, инвестор1
	{57, 6, 3, 18, 30000, -1, 1, 5, "active", 1},      // Волков2 — ТВ LG 18м
	{58, 7, 2, 12, 0, 2, 1, 5, "active", 1},           // Лебедева2 — Samsung 12м, инвестор2
	{59, 8, 6, 12, 0, -1, 1, 5, "active", 1},          // Соколов2 — Lenovo 12м
	{60, 9, 7, 12, 0, -1, 1, 5, "active", 1},          // Попова2 — Кофемашина 12м
	{61, 10, 5, 12, 10000, 0, 1, 5, "active", 1},      // Зайцев2 — Miele 12м, инвестор0
	{62, 11, 0, 12, 0, 1, 1, 5, "active", 1},          // Смирнова2 — iPhone 12м, инвестор1
	{63, 12, 4, 18, 0, -1, 1, 5, "active", 1},         // Кузнецов2 — Bosch 18м
	{64, 13, 8, 24, 0, 2, 1, 5, "active", 1},          // Орлова2 — MSI 24м, инвестор2
	{65, 14, 1, 12, 20000, -1, 1, 5, "active", 1},     // Фёдоров2 — MacBook 12м
	{66, 15, 3, 24, 30000, 0, 1, 5, "active", 1},      // Васильева2 — ТВ LG 24м, инвестор0
	{67, 16, 2, 12, 0, -1, 1, 5, "active", 1},         // Громов2 — Samsung 12м
	{68, 17, 6, 12, 0, 1, 1, 5, "active", 1},          // Тихонова2 — Lenovo 12м, инвестор1
	{69, 18, 9, 12, 0, -1, 1, 5, "active", 1},         // Беляев2 — Dyson 12м
	{70, 19, 0, 18, 0, 2, 1, 5, "active", 1},          // Чернова2 — iPhone 18м, инвестор2
	{71, 20, 1, 12, 0, 0, 1, 5, "active", 1},          // Борисов2 — MacBook 12м, инвестор0
	{72, 21, 8, 24, 0, 1, 1, 5, "active", 1},          // Макарова2 — MSI 24м, инвестор1
	{73, 22, 5, 12, 10000, -1, 1, 5, "active", 1},     // Комаров2 — Miele 12м

	// ── May 2026 (startMonth=0, day=12) ──
	{74, 23, 0, 12, 0, -1, 0, 12, "active", 0},        // Степанова2 — iPhone 12м
	{75, 24, 8, 24, 0, 0, 0, 12, "active", 0},         // Панов2 — MSI 24м, инвестор0
	{76, 25, 1, 18, 20000, 1, 0, 12, "active", 0},     // Рогов2 — MacBook 18м, инвестор1
	{77, 26, 3, 24, 30000, -1, 0, 12, "active", 0},    // Петухова2 — ТВ LG 24м
	{78, 27, 2, 12, 0, 2, 0, 12, "active", 0},         // Корнеев2 — Samsung 12м, инвестор2
	{79, 28, 6, 12, 0, 0, 0, 12, "active", 0},         // Лобанова2 — Lenovo 12м, инвестор0
	{80, 29, 5, 12, 10000, -1, 0, 12, "active", 0},    // Афанасьев2 — Miele 12м
	{81, 30, 0, 12, 0, 1, 0, 12, "active", 0},         // Колесникова2 — iPhone 12м, инвестор1
	{82, 31, 7, 12, 0, -1, 0, 12, "active", 0},        // Некрасов2 — Кофемашина 12м
	{83, 32, 4, 18, 0, 2, 0, 12, "active", 0},         // Кириллова2 — Bosch 18м, инвестор2
	{84, 33, 8, 12, 0, -1, 0, 12, "active", 0},        // Рашидов2 — MSI 12м
	{85, 34, 1, 24, 0, 0, 0, 12, "active", 0},         // Богданова2 — MacBook 24м, инвестор0
	{86, 35, 3, 18, 30000, 1, 0, 12, "active", 0},     // Кравцов2 — ТВ LG 18м, инвестор1
	{87, 36, 0, 12, 0, -1, 0, 12, "active", 0},        // Исаева2 — iPhone 12м
	{88, 37, 6, 12, 0, 2, 0, 12, "active", 0},         // Полянский2 — Lenovo 12м, инвестор2

	// ── Overdue (просроченные) ──
	{89, 38, 0, 12, 0, -1, 3, 15, "overdue", 1},       // Соловьёва — iPhone 12м, 2 мес просроч
	{90, 39, 1, 12, 0, 0, 4, 10, "overdue", 2},        // Тарасов — MacBook, 2 мес просроч, инвестор0
	{91, 40, 3, 12, 30000, -1, 3, 15, "overdue", 1},   // Яковлева — ТВ LG, просроч
	{92, 41, 8, 24, 0, 1, 4, 10, "overdue", 2},        // Шаповалов — MSI 24м, инвестор1
	{93, 42, 2, 12, 0, -1, 5, 5, "overdue", 3},        // Дорофеева — Samsung, 2 мес просроч
	{94, 43, 5, 12, 10000, -1, 3, 15, "overdue", 1},   // Гусев — Miele, просроч
	{95, 44, 6, 12, 0, 2, 2, 20, "overdue", 0},        // Воробьёва — Lenovo, оба мес просроч, инвестор2
	{96, 45, 0, 12, 0, -1, 4, 10, "overdue", 2},       // Калинин — iPhone, просроч

	// ── Cancelled (расторгнутые) ──
	{97, 46, 8, 24, 0, -1, 3, 15, "cancelled", 2},     // Минаева — MSI 24м, 2 опл
	{98, 47, 1, 12, 0, 0, 4, 10, "cancelled", 3},      // Митрофанов — MacBook, 3 опл, инвестор0
	{99, 48, 0, 12, 0, -1, 2, 20, "cancelled", 1},     // Захарова — iPhone, 1 опл
	{100, 49, 3, 18, 30000, 1, 1, 5, "cancelled", 1},  // Ибрагимов — ТВ LG, инвестор1
	{101, 0, 6, 12, 0, -1, 3, 15, "cancelled", 1},     // Иванов3 — Lenovo 12м
}

// ─── Расчёт сумм договора ─────────────────────────────────────────────────────

type demoContractAmounts struct {
	principal   Money
	commission  Money
	totalAmount Money
	downPayment Money
	monthlyFirst Money
}

func calcDemoContractAmounts(priceRubles, downRubles int64, termMonths int, markupPct float64) demoContractAmounts {
	principal := Money((priceRubles-downRubles) * 100)
	commission := Money(math.Round(float64(principal) * markupPct / 100))
	total := principal + commission
	return demoContractAmounts{
		principal:    principal,
		commission:   commission,
		totalAmount:  total,
		downPayment:  Money(downRubles * 100),
		monthlyFirst: divideMoney(total, termMonths, 1),
	}
}

// ─── Заполнение данных ────────────────────────────────────────────────────────

// seedDemoDataLocked создаёт всех демо-клиентов, инвесторов, товары, договоры,
// график платежей и записи об оплатах.
// ВАЖНО: вызывается с удержанием store.mu.Lock().
func (a *App) seedDemoDataLocked(now time.Time) {
	s := a.store
	firstOfCurrentMonth := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)

	// --- Товары (upsert, не пропускать если уже есть) ---
	for _, ps := range demoProdSpecs {
		terms := make([]ProductTerm, 0)
		for m := ps.minTerm; m <= ps.maxTerm; m += 3 {
			terms = append(terms, ProductTerm{Months: m, MarkupPercent: ps.markupPct})
		}
		// Добавить maxTerm если не кратен 3 или не попал в цикл
		if ps.maxTerm%3 != 0 {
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

	// --- Инвесторы ---
	for _, inv := range demoInvestorSpecs {
		s.Investors[inv.id] = &Investor{
			ID:                   inv.id,
			MerchantID:           demoMerchantID,
			Name:                 inv.name,
			Email:                inv.email,
			Phone:                inv.phone,
			IncomeMode:           inv.incomeMode,
			DefaultIncomePercent: inv.defaultIncomePercent,
			Balance:              Money(inv.balanceRubles * 100),
			EarnedBalance:        Money(inv.earnedBalanceRubles * 100),
			IsTest:               true,
			CreatedAt:            now,
			UpdatedAt:            now,
		}
	}

	// --- Клиенты ---
	for idx, cs := range demoClientSpecs {
		if _, exists := s.Users[cs.id]; exists {
			continue
		}
		clientCreatedAt := demoClientCreatedAt(idx, firstOfCurrentMonth)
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
			CreatedAt:     clientCreatedAt,
			UpdatedAt:     clientCreatedAt,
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

		startBase := firstOfCurrentMonth.AddDate(0, -cs.startMonth, 0)
		startDate := time.Date(startBase.Year(), startBase.Month(), cs.startDay, 0, 0, 0, 0, time.UTC)
		endDate := startDate.AddDate(0, cs.termMonths, 0)

		// Инвестор
		var investorID string
		if cs.investorIdx >= 0 && cs.investorIdx < len(demoInvestorSpecs) {
			investorID = demoInvestorSpecs[cs.investorIdx].id
		}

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

		// Инвестор-финансирование: 80% principal
		if investorID != "" {
			investorShare := 80.0
			investorFunded := Money(math.Round(float64(amounts.principal) * investorShare / 100))
			contract.InvestorID = investorID
			contract.InvestorFunded = investorFunded
			contract.InvestorShare = investorShare
			contract.InvestorIncomePercent = 100.0
			contract.InvestorAllocations = []ContractInvestorAllocation{{
				InvestorID:    investorID,
				Amount:        investorFunded,
				IncomePercent: 100,
			}}
		}

		// Создаём график платежей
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

				// Расчёт investor/installment income для платежа
				var investorIncome Money
				var installmentIncome Money
				if investorID != "" {
					investorIncome = Money(math.Round(float64(interestPart) * 0.8))
					installmentIncome = interestPart - investorIncome
				} else {
					installmentIncome = interestPart
				}

				payID := fmt.Sprintf("demo-pay-%d-%d", cs.num, i)
				s.Payments[payID] = &Payment{
					ID:                payID,
					Number:            fmt.Sprintf("DEMO-P-%04d-%02d", cs.num, i),
					ContractID:        contractID,
					ClientID:          client.id,
					ScheduleID:        schedID,
					Amount:            itemTotal,
					Currency:          defaultCurrency,
					Type:              "installment",
					Method:            demoPaymentMethod(i),
					Status:            "completed",
					InvestorIncome:    investorIncome,
					InstallmentIncome: installmentIncome,
					PrincipalPaid:     principalPart,
					DueDate:           dueDateStr,
					PaidDate:          &dueDate,
					CreatedAt:         dueDate,
					UpdatedAt:         dueDate,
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
	methods := []string{"card", "card", "cash", "card", "transfer", "card"}
	return methods[(i-1)%len(methods)]
}

// ─── Удаление демо-данных ──────────────────────────────────────────────────────

// removeDemoDataLocked удаляет всех демо-клиентов, инвесторов, их договоры, графики и платежи.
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

	// Удаляем демо-инвесторов.
	for id := range s.Investors {
		if strings.HasPrefix(id, demoIDPrefix+"investor-") {
			delete(s.Investors, id)
		}
	}

	// Удаляем выплаты инвесторам, связанные с демо-инвесторами.
	demoInvestorIDs := make(map[string]bool, len(demoInvestorSpecs))
	for _, inv := range demoInvestorSpecs {
		demoInvestorIDs[inv.id] = true
	}
	for pid, payout := range s.InvestorPayouts {
		if demoInvestorIDs[payout.InvestorID] {
			delete(s.InvestorPayouts, pid)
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

	a.seedDemoDataLocked(now)
	log.Printf("demo: начальное заполнение данных завершено (%d договоров)", len(demoContractSpecs))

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
