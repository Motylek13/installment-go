package main

import (
	"bytes"
	"context"
	"crypto/rand"
	"database/sql"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "github.com/lib/pq"
	"github.com/xuri/excelize/v2"
)

const defaultCurrency = "RUB"

//go:embed web/*
var webFiles embed.FS

type Money int64

// defaultCreditLimitRubles — лимит скоринга, если в запросе не указан или 0 (в рублях).
const defaultCreditLimitRubles = 500_000

func creditLimitOrDefault(limit Money) Money {
	if limit <= 0 {
		return Money(defaultCreditLimitRubles * 100)
	}
	return limit
}

func (m Money) MarshalJSON() ([]byte, error) {
	return []byte(fmt.Sprintf("%.2f", float64(m)/100)), nil
}

func (m *Money) UnmarshalJSON(data []byte) error {
	var amount float64
	if err := json.Unmarshal(data, &amount); err != nil {
		return err
	}
	*m = Money(math.Round(amount * 100))
	return nil
}

func (m Money) IsPositive() bool {
	return m > 0
}

// formatRublesDisplay formats kopecks as rubles with space thousands separator.
func formatRublesDisplay(m Money) string {
	rub := float64(m) / 100
	negative := rub < 0
	if negative {
		rub = -rub
	}
	whole := int64(rub)
	frac := int64(math.Round((rub - float64(whole)) * 100))
	if frac >= 100 {
		whole++
		frac -= 100
	}
	return formatIntGroupedSign(whole, frac, negative)
}

func formatIntGroupedSign(whole, frac int64, negative bool) string {
	s := strconv.FormatInt(whole, 10)
	if len(s) > 3 {
		var out []byte
		for i, c := range s {
			if i > 0 && (len(s)-i)%3 == 0 {
				out = append(out, ' ')
			}
			out = append(out, byte(c))
		}
		s = string(out)
	}
	body := fmt.Sprintf("%s,%02d", s, frac)
	if negative {
		return "−" + body
	}
	return body
}

// User is the internal account record persisted to the JSON store.
//
// SECURITY: PasswordHash, MFASecret and SessionVersion intentionally use
// json:"…,omitempty" rather than json:"-" so the persistence layer can
// round-trip them through json.Marshal / json.Unmarshal.  They must NEVER
// appear in an HTTP response.  Always sanitize with publicUser() or
// publicClient() before calling writeJSON.  A regression test in
// security_query_test.go enforces this invariant.
type User struct {
	ID                  string    `json:"id"`
	Email               string    `json:"email"`
	PasswordHash        string    `json:"password_hash,omitempty"`
	SessionVersion      int       `json:"session_version,omitempty"`
	MFASecret           string    `json:"mfa_secret,omitempty"`
	MFAEnabled          bool      `json:"mfa_enabled,omitempty"`
	Role                string    `json:"role"`
	FirstName           string    `json:"first_name"`
	LastName            string    `json:"last_name"`
	Phone               string    `json:"phone,omitempty"`
	Phones              []string  `json:"phones,omitempty"`
	Passport            string    `json:"passport,omitempty"`
	PassportIssuedBy    string    `json:"passport_issued_by,omitempty"`
	PassportIssueDate   string    `json:"passport_issue_date,omitempty"`
	RegistrationAddress string    `json:"registration_address,omitempty"`
	Address             string    `json:"address,omitempty"`
	BirthDate           string    `json:"birth_date,omitempty"`
	Notes               string    `json:"notes,omitempty"`
	IsTest              bool      `json:"is_test,omitempty"`
	EmailVerified       bool      `json:"email_verified,omitempty"`
	PendingEmail        string    `json:"pending_email,omitempty"`
	GoogleID            string    `json:"google_id,omitempty"`
	GoogleEmailLinked   bool      `json:"google_email_linked,omitempty"`
	TelegramID          string    `json:"telegram_id,omitempty"`
	VKID                  string     `json:"vk_id,omitempty"`
	SubscriptionPaidUntil *time.Time `json:"subscription_paid_until,omitempty"`
	SubscriptionFree      bool       `json:"subscription_free,omitempty"`
	InvitePending         bool       `json:"invite_pending,omitempty"`
	Deactivated           bool       `json:"deactivated,omitempty"`
	DeletionScheduledAt   *time.Time `json:"deletion_scheduled_at,omitempty"`
	DeletionRequestedBy   string     `json:"deletion_requested_by,omitempty"`
	CreatedAt             time.Time  `json:"created_at"`
	UpdatedAt             time.Time  `json:"updated_at"`
}

type AuthCode struct {
	ID        string    `json:"id"`
	UserID    string    `json:"user_id"`
	Email     string    `json:"email"`
	Code      string    `json:"code"`
	Purpose   string    `json:"purpose"`
	ExpiresAt time.Time `json:"expires_at"`
	CreatedAt time.Time `json:"created_at"`
}

type Merchant struct {
	ID                          string    `json:"id"`
	UserID                      string    `json:"user_id"`
	Code                        string    `json:"code"`
	Name                        string    `json:"name"`
	Description                 string    `json:"description,omitempty"`
	Email                       string    `json:"email,omitempty"`
	Phone                       string    `json:"phone,omitempty"`
	Active                      bool      `json:"active"`
	IsTest                      bool      `json:"is_test,omitempty"`
	YooKassaShopID              string    `json:"yookassa_shop_id,omitempty"`
	YooKassaSecretKey           string    `json:"-"`
	YooKassaInstallmentsEnabled bool      `json:"yookassa_installments_enabled,omitempty"`
	TelegramBotToken            string    `json:"-"`
	TelegramBotUsername         string    `json:"telegram_bot_username,omitempty"`
	TelegramBotWebhookSecret    string    `json:"-"`
	TelegramAllowedUserIDs      []string  `json:"telegram_allowed_user_ids,omitempty"`
	ClientRemindersEnabled      bool      `json:"client_reminders_enabled,omitempty"`
	ClientReminderDaysBefore    int       `json:"client_reminder_days_before,omitempty"`
	ClientReminderChannels      []string  `json:"client_reminder_channels,omitempty"`
	ClientReminderSendOverdue   bool      `json:"client_reminder_send_overdue,omitempty"`
	CreatedAt                   time.Time `json:"created_at"`
	UpdatedAt                   time.Time `json:"updated_at"`
}

type Product struct {
	ID                   string        `json:"id"`
	MerchantID           string        `json:"merchant_id"`
	Name                 string        `json:"name"`
	Description          string        `json:"description,omitempty"`
	Price                Money         `json:"price"`
	Cost                 Money         `json:"cost,omitempty"`
	Currency             string        `json:"currency"`
	MinInstallmentPeriod int           `json:"min_installment_period"`
	MaxInstallmentPeriod int           `json:"max_installment_period"`
	MinDownPayment       Money         `json:"min_down_payment"`
	InstallmentTerms     []ProductTerm `json:"installment_terms,omitempty"`
	InstallmentAvailable bool          `json:"installment_available"`
	Active               bool          `json:"active"`
	CreatedAt            time.Time     `json:"created_at"`
	UpdatedAt            time.Time     `json:"updated_at"`
}

type ProductTerm struct {
	Months        int     `json:"months"`
	MarkupPercent float64 `json:"markup_percent"`
}

type ClientInput struct {
	ID                  string `json:"id"`
	Email               string `json:"email"`
	FirstName           string `json:"first_name"`
	LastName            string `json:"last_name"`
	Phone               string   `json:"phone"`
	Phones              []string `json:"phones"`
	Scope               string   `json:"scope,omitempty"` // private | global
	SellerNotes         string   `json:"seller_notes,omitempty"`
	Passport            string   `json:"passport"`
	PassportIssuedBy    string   `json:"passport_issued_by"`
	PassportIssueDate   string `json:"passport_issue_date"`
	RegistrationAddress string `json:"registration_address"`
	Address             string `json:"address"`
	BirthDate           string `json:"birth_date"`
	Notes               string `json:"notes"`
}

type PassportDocument struct {
	ID                      string      `json:"id"`
	ClientID                string      `json:"client_id,omitempty"`
	MainPageFileName        string      `json:"main_page_file_name,omitempty"`
	RegistrationFileName    string      `json:"registration_file_name,omitempty"`
	MainPageContentType     string      `json:"main_page_content_type,omitempty"`
	RegistrationContentType string      `json:"registration_content_type,omitempty"`
	MainPageBase64          string      `json:"-"`
	RegistrationBase64      string      `json:"-"`
	DocType                 string      `json:"doc_type,omitempty"`
	Extracted               ClientInput `json:"extracted"`
	MissingFields           []string    `json:"missing_fields"`
	Hints                   []string    `json:"hints,omitempty"`
	CreatedAt               time.Time   `json:"created_at"`
}

type Investor struct {
	ID                   string    `json:"id"`
	MerchantID           string    `json:"merchant_id,omitempty"`
	Name                 string    `json:"name"`
	Email                string    `json:"email,omitempty"`
	Phone                string    `json:"phone,omitempty"`
	Balance              Money     `json:"balance"`
	EarnedBalance        Money     `json:"earned_balance,omitempty"`
	IncomeMode           string    `json:"income_mode,omitempty"`
	DefaultIncomePercent float64   `json:"default_income_percent,omitempty"`
	FixedIncomeAmount    Money     `json:"fixed_income_amount,omitempty"`
	IsTest               bool      `json:"is_test,omitempty"`
	CreatedAt            time.Time `json:"created_at"`
	UpdatedAt            time.Time `json:"updated_at"`
}

type ClientReview struct {
	ID           string    `json:"id"`
	ClientID     string    `json:"client_id"`
	MerchantID   string    `json:"merchant_id"`
	SellerID     string    `json:"seller_id"`
	ContractID   string    `json:"contract_id,omitempty"`
	Rating       int       `json:"rating"`
	Text         string    `json:"text"`
	SellerName   string    `json:"seller_name,omitempty"`
	MerchantName string    `json:"merchant_name,omitempty"`
	CreatedAt    time.Time `json:"created_at"`
}

type Contract struct {
	ID             string    `json:"id"`
	Number         string    `json:"number"`
	ClientID       string    `json:"client_id"`
	MerchantID     string    `json:"merchant_id"`
	ProductID      string    `json:"product_id"`
	InvestorID     string    `json:"investor_id,omitempty"`
	TotalAmount    Money     `json:"total_amount"`
	Currency       string    `json:"currency"`
	TermMonths     int       `json:"term_months"`
	MonthlyPayment Money     `json:"monthly_payment"`
	DownPayment    Money     `json:"down_payment"`
	InterestRate   float64   `json:"interest_rate"`
	Commission     Money     `json:"commission"`
	InvestorShare          float64                      `json:"investor_share"`
	InvestorFunded         Money                        `json:"investor_funded"`
	InvestorIncomePercent  float64                      `json:"investor_income_percent"`
	InvestorAllocations    []ContractInvestorAllocation `json:"investor_allocations,omitempty"`
	Status         string    `json:"status"`
	StartDate      string    `json:"start_date"`
	EndDate        string    `json:"end_date"`
	TotalPaid      Money     `json:"total_paid"`
	Remaining      Money     `json:"remaining_amount"`
	Notes          string    `json:"notes,omitempty"`
	GuarantorID    string    `json:"guarantor_id,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type ScheduleItem struct {
	ID                string  `json:"id"`
	ContractID        string  `json:"contract_id"`
	InstallmentNumber int     `json:"installment_number"`
	PrincipalAmount   Money   `json:"principal_amount"`
	InterestAmount    Money   `json:"interest_amount"`
	TotalAmount       Money   `json:"total_amount"`
	Currency          string  `json:"currency"`
	DueDate           string  `json:"due_date"`
	PaidDate          *string `json:"paid_date,omitempty"`
	Status            string  `json:"status"`
	PaidAmount        Money   `json:"paid_amount"`
	PenaltyAmount     Money   `json:"penalty_amount"`
	DaysOverdue       int     `json:"days_overdue"`
	IsEarlyPayment    bool    `json:"is_early_payment"`
}

type Payment struct {
	ID                string     `json:"id"`
	Number            string     `json:"number"`
	ContractID        string     `json:"contract_id"`
	ClientID          string     `json:"client_id"`
	ScheduleID        string     `json:"schedule_id"`
	Amount            Money      `json:"amount"`
	Currency          string     `json:"currency"`
	Type              string     `json:"type"`
	Method            string     `json:"method"`
	Status            string     `json:"status"`
	DueDate           string     `json:"due_date"`
	PaidDate          *time.Time `json:"paid_date,omitempty"`
	InvestorIncome    Money      `json:"investor_income"`
	InstallmentIncome Money      `json:"installment_income"`
	PrincipalPaid     Money      `json:"principal_paid"`
	PenaltyPaid       Money      `json:"penalty_paid"`
	OverpaymentMode   string     `json:"overpayment_mode,omitempty"`
	Notes             string     `json:"notes,omitempty"`
	CreatedAt         time.Time  `json:"created_at"`
	UpdatedAt         time.Time  `json:"updated_at"`
}

type Store struct {
	mu                sync.RWMutex
	sessionMu         sync.Mutex
	path              string
	db                *sql.DB
	useDB             bool
	Users             map[string]*User             `json:"users"`
	Merchants         map[string]*Merchant         `json:"merchants"`
	Investors         map[string]*Investor         `json:"investors"`
	Products          map[string]*Product          `json:"products"`
	Contracts         map[string]*Contract         `json:"contracts"`
	Schedules         map[string]*ScheduleItem     `json:"schedules"`
	Payments          map[string]*Payment          `json:"payments"`
	PassportDocuments map[string]*PassportDocument `json:"passport_documents"`
	ClientReviews     map[string]*ClientReview     `json:"client_reviews"`
	ClientDataChanges         map[string]*ClientDataChange         `json:"client_data_changes"`
	SellerClientLinks         map[string]*SellerClientLink         `json:"seller_client_links"`
	GlobalClientVerifications map[string]*GlobalClientVerification `json:"global_client_verifications"`
	ClientPortalShares        map[string]*ClientPortalShare        `json:"client_portal_shares"`
	SellerReviews             map[string]*SellerReview             `json:"seller_reviews"`
	Guarantors                map[string]*Guarantor                `json:"guarantors"`
	AuthCodes                 map[string]*AuthCode                 `json:"auth_codes"`
	AuthSessions              map[string]*AuthSession              `json:"auth_sessions,omitempty"`
	CheckoutPayments  map[string]*CheckoutPayment  `json:"checkout_payments"`
	InvestorPayouts   map[string]*InvestorPayout   `json:"investor_payouts"`
	CashEntries       map[string]*CashEntry        `json:"cash_entries,omitempty"`
	CashSettings      map[string]*CashSettings     `json:"cash_settings,omitempty"`
	CardEntries       map[string]*CardEntry        `json:"card_entries,omitempty"`
	MerchantMembers   map[string]*MerchantMember   `json:"merchant_members,omitempty"`
	SupportReports      map[string]*SupportReport      `json:"support_reports,omitempty"`
	IdempotencyRecords  map[string]*IdempotencyRecord  `json:"idempotency_records,omitempty"`
	MobileDeviceTokens  map[string]*MobileDeviceToken  `json:"mobile_device_tokens,omitempty"`
	ClientReminderLogs  map[string]*ClientReminderLog  `json:"client_reminder_logs,omitempty"`
	EntityAuditLogs     map[string]*EntityAuditEntry   `json:"entity_audit_logs,omitempty"`
	PlatformFeatures    *PlatformFeatures              `json:"platform_features,omitempty"`
	Dashboards          map[string]*Dashboard          `json:"dashboards,omitempty"`
	indexStale          bool                           `json:"-"`
}

type App struct {
	store           *Store
	events          *eventHub
	secret          []byte
	shared         sharedKV
	trustedProxies []*net.IPNet
	persistMu       sync.Mutex
	persistWG       sync.WaitGroup
}

func main() {
	if len(os.Args) >= 3 && os.Args[1] == "-smtp-test" {
		to := strings.TrimSpace(os.Args[2])
		if to == "" {
			log.Fatal("usage: installment-go -smtp-test recipient@example.com")
		}
		if err := sendSMTPEmail(to, "Installment Go — тест SMTP", "Если вы видите это письмо, исходящая почта настроена."); err != nil {
			log.Fatalf("smtp: %v", err)
		}
		log.Printf("smtp test sent to %s", to)
		return
	}

	dataPath := getenv("INSTALLMENT_DATA", filepath.Join("data", "store.json"))
	store, err := loadStore(dataPath)
	if err != nil {
		log.Fatalf("load store: %v", err)
	}
	store.mu.Lock()
	sanitizePassportDocuments(store.PassportDocuments)
	report := store.reconcileLocked()
	if err := store.persistLocked(); err != nil {
		store.mu.Unlock()
		log.Fatalf("save reconciled store: %v", err)
	}
	store.mu.Unlock()
	log.Printf("data reconciled: %+v", report)
	logStoreLoaded(store)

	if store.useDB && (entityTablesEnabled() || entityRowTablesEnabled()) {
		store.mu.Lock()
		if entityTablesEnabled() {
			store.syncEntityIndexTablesLocked()
		}
		if entityRowTablesEnabled() {
			store.syncEntityRowTablesLocked()
		}
		store.indexStale = false
		store.mu.Unlock()
		log.Printf("entity sync: startup complete")
	}
	if store.useDB && appStateSnapshotsEnabled() {
		store.mu.RLock()
		store.runAppStateSnapshotRLocked()
		store.mu.RUnlock()
	}

	secret := []byte(getenv("INSTALLMENT_SECRET", "dev-secret-change-me"))
	validateSecurityConfig(secret)
	if err := validateRussianDocsOCRURL(russianDocsOCRURL()); err != nil {
		log.Fatalf("passport OCR URL: %v", err)
	}

	app := &App{
		store:          store,
		events:         newEventHub(256),
		secret:         secret,
		shared:         initSharedKV(),
		trustedProxies: parseTrustedProxies(),
	}
	if store.AuthSessions == nil {
		store.AuthSessions = map[string]*AuthSession{}
	}
	app.ensureBootstrapAdmin()
	app.bootstrapDemo()

	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	app.startBackgroundWorkers(ctx)
	app.startDemoResetWorker(ctx)

	addr := getenv("ADDR", ":8080")
	log.Printf("installment service listening on %s (APP_ENV=%s)", addr, appEnv())
	if store.useDB {
		log.Printf("data store: postgres")
	} else {
		log.Printf("data file: %s", dataPath)
	}
	handler := app.metricsMiddleware(app.securityMiddleware(http.HandlerFunc(app.route)))
	server := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 20,
	}
	app.runGracefulShutdown(stop)

	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			log.Printf("http shutdown: %v", err)
		}
	}()

	if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func (a *App) route(w http.ResponseWriter, r *http.Request) {
	parts := splitPath(r.URL.Path)

	if r.URL.Path == "/" || isWebAsset(r.URL.Path) {
		switch r.Method {
		case http.MethodGet, http.MethodHead:
			a.serveWeb(w, r)
			return
		case http.MethodPost:
			// Случайная отправка формы входа на / — отдаём SPA, не JSON 404.
			a.serveWeb(w, r)
			return
		}
	}

	if a.handleHealthRoutes(w, r) {
		return
	}

	if r.URL.Path == "/vk-oauth-callback" {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		dest := "/api/auth/oauth/vk/callback"
		if r.URL.RawQuery != "" {
			dest += "?" + r.URL.RawQuery
		}
		http.Redirect(w, r, dest, http.StatusFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	if len(parts) < 2 || parts[0] != "api" {
		writeError(w, http.StatusNotFound, "not found")
		return
	}

	if parts[1] == "auth" {
		a.handleAuth(w, r, parts)
		return
	}
	if parts[1] == "yookassa" {
		a.handleYooKassaPublic(w, r, parts)
		return
	}
	if parts[1] == "telegram" {
		a.handleTelegramPublic(w, r, parts)
		return
	}
	if parts[1] == "public" {
		if len(parts) >= 3 && parts[2] == "support" {
			a.handlePublicSupport(w, r, parts)
			return
		}
		a.handlePublic(w, r, parts)
		return
	}

	user, err := a.requireUser(r)
	if err != nil {
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}
	if !userPlatformReady(user) {
		writeJSON(w, http.StatusForbidden, map[string]any{
			"error":   "email_verification_required",
			"message": "Привяжите и подтвердите Gmail для работы на платформе",
		})
		return
	}

	switch parts[1] {
	case "users":
		a.handleUsers(w, r, parts, user)
	case "clients":
		a.handleClients(w, r, parts, user)
	case "reviews":
		a.handleReviews(w, r, parts, user)
	case "merchants":
		a.handleMerchants(w, r, parts, user)
	case "investors":
		a.handleInvestors(w, r, parts, user)
	case "analytics":
		a.handleAnalytics(w, r, parts, user)
	case "dashboards":
		a.handleDashboards(w, r, parts, user)
	case "products":
		a.handleProducts(w, r, parts, user)
	case "contracts":
		a.handleContracts(w, r, parts, user)
	case "payments":
		a.handlePayments(w, r, parts, user)
	case "scoring":
		a.handleScoring(w, r, parts, user)
	case "stats":
		a.handleStats(w, r, parts, user)
	case "earnings":
		a.handleEarnings(w, r, parts, user)
	case "notifications":
		a.handleNotifications(w, r, parts, user)
	case "client":
		a.handleClientPortal(w, r, parts, user)
	case "passport":
		a.handlePassport(w, r, parts, user)
	case "export":
		a.handleExport(w, r, parts, user)
	case "import":
		a.handleImport(w, r, parts, user)
	case "admin":
		a.handleAdmin(w, r, parts, user)
	case "subscription":
		a.handleSubscription(w, r, parts, user)
	case "checkout":
		a.handleCheckout(w, r, parts, user)
	case "settings":
		a.handleSettings(w, r, parts, user)
	case "mobile":
		a.handleMobile(w, r, parts, user)
	case "finance":
		a.handleFinance(w, r, parts, user)
	case "seller":
		a.handleSeller(w, r, parts, user)
	case "search":
		a.handleSearch(w, r, parts, user)
	case "events":
		a.handleEvents(w, r, parts, user)
	default:
		writeError(w, http.StatusNotFound, "not found")
	}
}

func isWebAsset(path string) bool {
	switch filepath.Ext(path) {
	case ".html", ".css", ".js", ".svg", ".png", ".jpg", ".jpeg", ".webp", ".ico", ".woff2", ".woff", ".ttf":
		return true
	default:
		return false
	}
}

func (a *App) serveWeb(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimPrefix(r.URL.Path, "/")
	if name == "" {
		name = "index.html"
	}
	data, err := webFiles.ReadFile("web/" + name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	switch filepath.Ext(name) {
	case ".html":
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
	case ".css":
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
	case ".js":
		w.Header().Set("Content-Type", "application/javascript; charset=utf-8")
	case ".svg":
		w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	case ".png":
		w.Header().Set("Content-Type", "image/png")
	case ".jpg", ".jpeg":
		w.Header().Set("Content-Type", "image/jpeg")
	case ".webp":
		w.Header().Set("Content-Type", "image/webp")
	case ".ico":
		w.Header().Set("Content-Type", "image/x-icon")
	case ".woff2":
		w.Header().Set("Content-Type", "font/woff2")
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	case ".woff":
		w.Header().Set("Content-Type", "font/woff")
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	case ".ttf":
		w.Header().Set("Content-Type", "font/ttf")
	}
	_, _ = w.Write(data)
}

func (a *App) handleUsers(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if !isAdmin(user) {
		writeError(w, http.StatusForbidden, "admin only")
		return
	}
	if len(parts) == 4 && parts[3] == "resend-invite" && r.Method == http.MethodPost {
		a.handleResendInvite(w, r, user, parts[2])
		return
	}
	if len(parts) == 2 && r.Method == http.MethodGet {
		a.store.mu.RLock()
		defer a.store.mu.RUnlock()
		list := make([]*User, 0, len(a.store.Users))
		for _, u := range a.store.Users {
			if !a.store.visibleForViewerLocked(user, a.store.isTestUserLocked(u)) {
				continue
			}
			if !adminPlatformUser(u) {
				continue
			}
			list = append(list, u)
		}
		sort.Slice(list, func(i, j int) bool {
			return list[i].CreatedAt.After(list[j].CreatedAt)
		})
		summary := r.URL.Query().Get("summary") == "1"
		if summary {
			out := make([]*User, 0, len(list))
			for _, u := range list {
				out = append(out, publicUser(u))
			}
			writeJSON(w, http.StatusOK, out)
			return
		}
		users := make([]map[string]any, 0, len(list))
		for _, u := range list {
			users = append(users, a.store.userAdminPayloadLocked(u))
		}
		writeJSON(w, http.StatusOK, users)
		return
	}
	if len(parts) == 3 && r.Method == http.MethodGet {
		a.store.mu.RLock()
		defer a.store.mu.RUnlock()
		found := a.store.Users[parts[2]]
		if found == nil {
			writeError(w, http.StatusNotFound, "user not found")
			return
		}
		writeJSON(w, http.StatusOK, publicUser(found))
		return
	}
	if len(parts) == 2 && r.Method == http.MethodPost {
		var req struct {
			Email            string `json:"email"`
			Password         string `json:"password"`
			FirstName        string `json:"first_name"`
			LastName         string `json:"last_name"`
			Phone            string `json:"phone"`
			Role             string `json:"role"`
			StoreName        string `json:"store_name"`
			SendInvite       bool   `json:"send_invite"`
			SubscriptionFree bool   `json:"subscription_free"`
		}
		if !decode(w, r, &req) {
			return
		}
		email := strings.ToLower(strings.TrimSpace(req.Email))
		if !isValidEmail(email) {
			writeError(w, http.StatusBadRequest, "укажите корректный email")
			return
		}
		// Если не приглашение — пароль обязателен и проходит парольную политику.
		if !req.SendInvite {
			if err := validatePasswordPolicy(strings.TrimSpace(req.Password)); err != nil {
				writeError(w, http.StatusBadRequest, err.Error()+" (или включите «Отправить приглашение»)")
				return
			}
		}
		role := strings.ToLower(strings.TrimSpace(req.Role))
		if role == "" {
			role = "seller"
		}
		if role != "seller" && role != "buyer" && role != "admin" {
			writeError(w, http.StatusBadRequest, "роль: seller, buyer или admin")
			return
		}
		a.store.mu.Lock()
		defer a.store.mu.Unlock()
		for _, u := range a.store.Users {
			if strings.EqualFold(u.Email, email) {
				writeError(w, http.StatusConflict, "email already in use")
				return
			}
		}
		now := time.Now().UTC()
		passwordHash := ""
		if !req.SendInvite {
			passwordHash = hashPassword(req.Password)
		}
		created := &User{
			ID:               newID(),
			Email:            email,
			PasswordHash:     passwordHash,
			Role:             role,
			FirstName:        strings.TrimSpace(req.FirstName),
			LastName:         strings.TrimSpace(req.LastName),
			Phone:            strings.TrimSpace(req.Phone),
			EmailVerified:    !req.SendInvite,
			InvitePending:    req.SendInvite,
			SubscriptionFree: req.SubscriptionFree,
			CreatedAt:        now,
			UpdatedAt:        now,
		}
		if isTestEmail(email) {
			created.IsTest = true
		}
		a.store.Users[created.ID] = created
		if role == "seller" {
			a.createSellerMerchantLocked(created, req.StoreName, email, req.Phone, now)
		}
		// Выпустить и отправить инвайт-токен.
		var inviteToken string
		var inviteErr error
		if req.SendInvite {
			inviteToken, inviteErr = a.issueInviteCodeLocked(created.ID, email)
			if inviteErr != nil {
				log.Printf("create invite code error: %v", inviteErr)
			}
		}
		if err := a.store.persistLocked(); err != nil {
			writeError(w, http.StatusInternalServerError, "не удалось сохранить данные")
			return
		}
		a.store.mu.Unlock()
		// Отправляем письмо после разблокировки мьютекса.
		if req.SendInvite && inviteToken != "" {
			a.sendInviteEmail(email, created.FirstName, inviteToken)
		}
		a.store.mu.Lock() // вернуть для defer
		writeJSON(w, http.StatusCreated, publicUser(created))
		return
	}
	if len(parts) == 3 && r.Method == http.MethodDelete {
		targetID := parts[2]
		if targetID == user.ID {
			writeError(w, http.StatusBadRequest, "нельзя удалить свой аккаунт здесь — используйте настройки")
			return
		}
		a.store.mu.Lock()
		defer a.store.mu.Unlock()
		if err := a.store.deleteUserLocked(targetID); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := a.store.persistLocked(); err != nil {
			writeError(w, http.StatusInternalServerError, "не удалось сохранить данные")
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if len(parts) == 3 && r.Method == http.MethodPatch {
		var req struct {
			Role                 string `json:"role"`
			Email                string `json:"email"`
			EmailVerified        *bool  `json:"email_verified"`
			Password             string `json:"password"`
			FirstName            string `json:"first_name"`
			LastName             string `json:"last_name"`
			Deactivated          *bool  `json:"deactivated"`
			SubscriptionFree     *bool  `json:"subscription_free"`
			ScheduleDeletionDays *int   `json:"schedule_deletion_days"` // >0 — запланировать, 0 — отменить
		}
		if !decode(w, r, &req) {
			return
		}
		a.store.mu.Lock()
		defer a.store.mu.Unlock()
		found := a.store.Users[parts[2]]
		if found == nil {
			writeError(w, http.StatusNotFound, "user not found")
			return
		}
		if req.Deactivated != nil {
			if err := a.store.setUserDeactivatedLocked(found.ID, *req.Deactivated); err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
		}
		if req.SubscriptionFree != nil {
			found.SubscriptionFree = *req.SubscriptionFree
		}
		if req.ScheduleDeletionDays != nil {
			if *req.ScheduleDeletionDays == 0 {
				if err := a.store.cancelUserDeletionLocked(found.ID); err != nil {
					writeError(w, http.StatusBadRequest, err.Error())
					return
				}
			} else {
				if err := a.store.scheduleUserDeletionLocked(found.ID, user.ID, *req.ScheduleDeletionDays); err != nil {
					writeError(w, http.StatusBadRequest, err.Error())
					return
				}
			}
		}
		if req.Role != "" {
			role := strings.ToLower(strings.TrimSpace(req.Role))
			if role != "seller" && role != "buyer" && role != "admin" {
				writeError(w, http.StatusBadRequest, "роль: seller, buyer или admin")
				return
			}
			found.Role = role
		}
		if strings.TrimSpace(req.Email) != "" {
			oldEmail := found.Email
			if err := a.store.adminSetUserEmailLocked(found, req.Email); err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
			auditLog("admin_user_email", "info", "admin changed user email", r, user.ID, map[string]any{
				"target_user_id": found.ID,
				"old_email":      oldEmail,
				"new_email":      found.Email,
			})
		}
		if req.EmailVerified != nil {
			found.EmailVerified = *req.EmailVerified
		}
		if strings.TrimSpace(req.Password) != "" {
			if err := validatePasswordPolicy(strings.TrimSpace(req.Password)); err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
			found.PasswordHash = hashPassword(req.Password)
		}
		if strings.TrimSpace(req.FirstName) != "" {
			found.FirstName = strings.TrimSpace(req.FirstName)
		}
		if strings.TrimSpace(req.LastName) != "" {
			found.LastName = strings.TrimSpace(req.LastName)
		}
		found.UpdatedAt = time.Now().UTC()
		if err := a.store.persistLocked(); err != nil {
			writeError(w, http.StatusInternalServerError, "не удалось сохранить данные")
			return
		}
		writeJSON(w, http.StatusOK, a.store.userAdminPayloadLocked(found))
		return
	}
	writeError(w, http.StatusNotFound, "not found")
}

func (a *App) handleClients(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if len(parts) == 2 && r.Method == http.MethodPost {
		a.withIdempotency(w, r, user, func(w http.ResponseWriter) {
		if !a.requirePaidSubscription(w, user, "Добавление клиентов доступно по тарифу 500 ₽/мес") {
			return
		}
		var req ClientInput
		if !decode(w, r, &req) {
			return
		}
		a.store.mu.Lock()
		defer a.store.mu.Unlock()
		client, created, err := a.store.findOrCreateClientForSellerLocked(req, user)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		scope := a.store.scopeForSellerClientLocked(client, user, created, req.Scope)
		link, err := a.store.registerSellerClientLocked(client, user, scope, req.SellerNotes)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := a.store.saveLocked(); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"client": publicClient(client), "link": link})
		})
		return
	}

	if len(parts) == 3 && parts[2] == "search" && r.Method == http.MethodGet {
		if !a.requirePaidSubscription(w, user, "Поиск клиентов по общей базе доступен по тарифу 500 ₽/мес") {
			return
		}
		query := strings.TrimSpace(r.URL.Query().Get("q"))
		if len([]rune(query)) < 2 {
			writeError(w, http.StatusBadRequest, "search query must be at least 2 characters")
			return
		}
		a.store.mu.RLock()
		defer a.store.mu.RUnlock()
		writeJSON(w, http.StatusOK, a.store.searchClientsGloballyLocked(user, query, 20))
		return
	}

	if len(parts) == 2 && r.Method == http.MethodGet {
		if paginatedClientsRequested(r) {
			page, limit := parsePageLimit(r)
			since := parseUpdatedSince(r)
			// Delta-sync (updated_since) обслуживается из памяти: index-таблицы не хранят updated_at.
			if since.IsZero() && a.store.useDB && entityTablesEnabled() {
				result, err := a.store.listClientsFromIndexDB(user, page, limit)
				if err != nil {
					writeError(w, http.StatusInternalServerError, err.Error())
					return
				}
				writeJSON(w, http.StatusOK, result)
				return
			}
			a.store.mu.RLock()
			result := a.store.listClientsPaginatedLocked(user, since, page, limit)
			a.store.mu.RUnlock()
			writeJSON(w, http.StatusOK, result)
			return
		}
		a.store.mu.RLock()
		defer a.store.mu.RUnlock()
		writeJSON(w, http.StatusOK, a.store.clientsListForSellerLocked(user))
		return
	}

	if len(parts) == 4 && parts[3] == "share-link" && r.Method == http.MethodPost {
		a.handleClientPortalShare(w, r, parts, user)
		return
	}

	if len(parts) == 3 && parts[2] != "search" && r.Method == http.MethodGet {
		a.handleClientProfile(w, r, parts, user)
		return
	}

	if len(parts) == 3 && (r.Method == http.MethodPut || r.Method == http.MethodPatch) {
		if !a.requirePaidSubscription(w, user, "Редактирование клиентов доступно по тарифу 500 ₽/мес") {
			return
		}
		var req ClientInput
		if !decode(w, r, &req) {
			return
		}
		a.store.mu.Lock()
		defer a.store.mu.Unlock()
		client := a.store.Users[parts[2]]
		if client == nil || client.Role != "buyer" {
			writeError(w, http.StatusNotFound, "client not found")
			return
		}
		if !a.store.sellerCanAccessClientLocked(user, client.ID) {
			writeError(w, http.StatusForbidden, "client is not linked to your sales")
			return
		}
		merchant := a.store.merchantForUserLocked(user.ID)
		merchantID := ""
		if merchant != nil {
			merchantID = merchant.ID
		}
		change, err := a.store.updateClientLocked(client, req, user, merchantID)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if link := a.store.sellerClientLinkLocked(user.ID, client.ID); link != nil && strings.TrimSpace(req.SellerNotes) != "" {
			link.Notes = strings.TrimSpace(req.SellerNotes)
			link.UpdatedAt = time.Now().UTC()
		}
		if err := a.store.saveLocked(); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		resp := map[string]any{"client": publicClient(client), "phones": a.store.clientPhonesLocked(client)}
		if change != nil {
			resp["pending_change"] = change
			resp["message"] = "Паспорт, прописка и телефоны отправлены на проверку командой (обычно до " + strconv.Itoa(int(clientDataReviewHours()/time.Hour)) + " ч)."
		}
		writeJSON(w, http.StatusOK, resp)
		return
	}

	if len(parts) == 4 && parts[3] == "reviews" && r.Method == http.MethodPost {
		if !a.requirePaidSubscription(w, user, "Отзывы доступны по тарифу 500 ₽/мес") {
			return
		}
		clientID := parts[2]
		var req struct {
			ContractID string `json:"contract_id"`
			Rating     int    `json:"rating"`
			Text       string `json:"text"`
		}
		if !decode(w, r, &req) {
			return
		}
		if req.Rating < 0 || req.Rating > 5 {
			writeError(w, http.StatusBadRequest, "rating must be between 0 and 5")
			return
		}
		a.store.mu.Lock()
		defer a.store.mu.Unlock()
		client := a.store.Users[clientID]
		if client == nil || client.Role != "buyer" {
			writeError(w, http.StatusNotFound, "client not found")
			return
		}
		if !a.store.sellerCanAccessClientLocked(user, clientID) && !isAdmin(user) {
			writeError(w, http.StatusForbidden, "client is not linked to your sales")
			return
		}
		merchantID := ""
		if req.ContractID != "" {
			contract := a.store.Contracts[req.ContractID]
			if contract == nil || contract.ClientID != clientID {
				writeError(w, http.StatusBadRequest, "contract not found for this client")
				return
			}
			if !a.store.userOwnsMerchantLocked(user, contract.MerchantID) {
				writeError(w, http.StatusForbidden, "contract belongs to another seller")
				return
			}
			merchantID = contract.MerchantID
			for _, review := range a.store.ClientReviews {
				if review.ContractID == req.ContractID && review.SellerID == user.ID {
					writeError(w, http.StatusConflict, "review for this contract already exists")
					return
				}
			}
		} else {
			merchant := a.store.merchantForUserLocked(user.ID)
			if merchant == nil {
				writeError(w, http.StatusBadRequest, "merchant not found")
				return
			}
			merchantID = merchant.ID
		}
		now := time.Now().UTC()
		review := &ClientReview{
			ID:         newID(),
			ClientID:   clientID,
			MerchantID: merchantID,
			SellerID:   user.ID,
			ContractID: req.ContractID,
			Rating:     req.Rating,
			Text:       strings.TrimSpace(req.Text),
			CreatedAt:  now,
		}
		a.store.ClientReviews[review.ID] = review
		if err := a.store.saveLocked(); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, a.store.enrichClientReviewLocked(review))
		return
	}

	if len(parts) == 4 && parts[3] == "reviews" && r.Method == http.MethodGet {
		clientID := parts[2]
		a.store.mu.RLock()
		defer a.store.mu.RUnlock()
		if client := a.store.Users[clientID]; client == nil || client.Role != "buyer" {
			writeError(w, http.StatusNotFound, "client not found")
			return
		}
		reviews := a.store.reviewsForClientLocked(user, clientID)
		out := make([]*ClientReview, 0, len(reviews))
		for _, review := range reviews {
			out = append(out, a.store.enrichClientReviewLocked(review))
		}
		writeJSON(w, http.StatusOK, out)
		return
	}

	writeError(w, http.StatusNotFound, "not found")
}

func (a *App) handleReviews(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if len(parts) != 2 || r.Method != http.MethodGet {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	clientID := r.URL.Query().Get("client_id")
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	reviews := make([]*ClientReview, 0)
	for _, review := range a.store.ClientReviews {
		if clientID != "" && review.ClientID != clientID {
			continue
		}
		merchant := a.store.Merchants[review.MerchantID]
		client := a.store.Users[review.ClientID]
		if !a.store.visibleMerchantLocked(user, merchant) || !a.store.visibleClientLocked(user, client) {
			continue
		}
		reviews = append(reviews, review)
	}
	sort.Slice(reviews, func(i, j int) bool { return reviews[i].CreatedAt.After(reviews[j].CreatedAt) })
	writeJSON(w, http.StatusOK, reviews)
}

func (a *App) handleMerchants(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if len(parts) == 2 && r.Method == http.MethodPost {
		if user.Role == "seller" {
			writeError(w, http.StatusConflict, "merchant is created automatically on registration")
			return
		}
		var req struct {
			UserID      string `json:"user_id"`
			Name        string `json:"name"`
			Description string `json:"description"`
			Email       string `json:"email"`
			Phone       string `json:"phone"`
		}
		if !decode(w, r, &req) {
			return
		}
		if req.UserID == "" {
			req.UserID = user.ID
		}
		if strings.TrimSpace(req.Name) == "" {
			writeError(w, http.StatusBadRequest, "name is required")
			return
		}

		a.store.mu.Lock()
		defer a.store.mu.Unlock()
		if a.store.Users[req.UserID] == nil {
			writeError(w, http.StatusBadRequest, "user_id does not exist")
			return
		}
		for _, merchant := range a.store.Merchants {
			if merchant.UserID == req.UserID {
				writeError(w, http.StatusConflict, "merchant already exists for user")
				return
			}
		}
		now := time.Now().UTC()
		merchant := &Merchant{
			ID:          newID(),
			UserID:      req.UserID,
			Code:        "M-" + time.Now().UTC().Format("20060102150405"),
			Name:        strings.TrimSpace(req.Name),
			Description: strings.TrimSpace(req.Description),
			Email:       strings.TrimSpace(req.Email),
			Phone:       strings.TrimSpace(req.Phone),
			Active:      true,
			CreatedAt:   now,
			UpdatedAt:   now,
		}
		a.store.Merchants[merchant.ID] = merchant
		if err := a.store.saveLocked(); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, merchant)
		return
	}

	if len(parts) == 2 && r.Method == http.MethodGet {
		a.store.mu.RLock()
		defer a.store.mu.RUnlock()
		merchants := make([]*Merchant, 0, len(a.store.Merchants))
		for _, merchant := range a.store.Merchants {
			if !a.store.userOwnsMerchantLocked(user, merchant.ID) {
				continue
			}
			merchants = append(merchants, merchant)
		}
		out := make([]*Merchant, 0, len(merchants))
		for _, merchant := range merchants {
			out = append(out, merchantPublic(merchant))
		}
		writeJSON(w, http.StatusOK, out)
		return
	}

	if len(parts) == 3 && r.Method == http.MethodGet {
		a.store.mu.RLock()
		defer a.store.mu.RUnlock()
		merchant := a.store.Merchants[parts[2]]
		if merchant == nil || !a.store.userOwnsMerchantLocked(user, merchant.ID) {
			writeError(w, http.StatusNotFound, "merchant not found")
			return
		}
		writeJSON(w, http.StatusOK, merchantPublic(merchant))
		return
	}

	if len(parts) >= 4 && parts[3] == "members" {
		a.handleMerchantMembers(w, r, parts, user)
		return
	}

	if len(parts) == 3 && (r.Method == http.MethodPut || r.Method == http.MethodPatch) {
		var req struct {
			Name        string `json:"name"`
			Description string `json:"description"`
			Email       string `json:"email"`
			Phone       string `json:"phone"`
			Active      *bool  `json:"active"`
		}
		if !decode(w, r, &req) {
			return
		}
		a.store.mu.Lock()
		defer a.store.mu.Unlock()
		merchant := a.store.Merchants[parts[2]]
		if merchant == nil || !a.store.userCanAccessMerchantLocked(user, merchant.ID) {
			writeError(w, http.StatusNotFound, "merchant not found")
			return
		}
		if !a.store.requireMerchantPermLocked(w, user, merchant.ID, PermSettings) {
			return
		}
		if strings.TrimSpace(req.Name) != "" {
			merchant.Name = strings.TrimSpace(req.Name)
		}
		merchant.Description = strings.TrimSpace(req.Description)
		merchant.Email = strings.TrimSpace(req.Email)
		merchant.Phone = strings.TrimSpace(req.Phone)
		if req.Active != nil {
			merchant.Active = *req.Active
		}
		merchant.UpdatedAt = time.Now().UTC()
		if err := a.store.saveLocked(); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, merchantPublic(merchant))
		return
	}

	writeError(w, http.StatusNotFound, "not found")
}

func (a *App) handleInvestors(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if len(parts) == 2 && r.Method == http.MethodPost {
		if !a.requirePaidSubscription(w, user, "Инвесторы доступны по тарифу 500 ₽/мес") {
			return
		}
		var req struct {
			Name                 string  `json:"name"`
			Email                string  `json:"email"`
			Phone                string  `json:"phone"`
			Balance              Money   `json:"balance"`
			IncomeMode           string  `json:"income_mode"`
			DefaultIncomePercent float64 `json:"default_income_percent"`
			FixedIncomeAmount    Money   `json:"fixed_income_amount"`
		}
		if !decode(w, r, &req) {
			return
		}
		if strings.TrimSpace(req.Name) == "" || req.Balance < 0 {
			writeError(w, http.StatusBadRequest, "name is required and balance cannot be negative")
			return
		}
		creatorIsTest := a.store.isTestUserLocked(user)
		investorIsTest := isTestEmail(req.Email) || isDemoName(req.Name)
		if !creatorIsTest && investorIsTest {
			writeError(w, http.StatusBadRequest, "укажите реальные имя и email инвестора (не демо-значения из формы: Investor One, investor@example.com)")
			return
		}
		now := time.Now().UTC()
		a.store.mu.Lock()
		defer a.store.mu.Unlock()
		merchant := a.store.merchantForUserLocked(user.ID)
		if user.Role == "seller" && merchant == nil {
			writeError(w, http.StatusBadRequest, "merchant profile is not configured")
			return
		}
		mode := normalizedInvestorIncomeMode(req.IncomeMode)
		if mode == InvestorIncomeFixedAmount && req.FixedIncomeAmount <= 0 {
			writeError(w, http.StatusBadRequest, "укажите фиксированную сумму дохода по договору")
			return
		}
		investor := &Investor{
			ID:                   newID(),
			MerchantID:           "",
			Name:                 strings.TrimSpace(req.Name),
			Email:                strings.TrimSpace(req.Email),
			Phone:                strings.TrimSpace(req.Phone),
			Balance:              req.Balance,
			IncomeMode:           mode,
			DefaultIncomePercent: normalizedIncomePercent(req.DefaultIncomePercent),
			FixedIncomeAmount:    req.FixedIncomeAmount,
			IsTest:               creatorIsTest || investorIsTest,
			CreatedAt:            now,
			UpdatedAt:            now,
		}
		if mode == InvestorIncomeFixedAmount {
			investor.DefaultIncomePercent = 0
		} else if investor.DefaultIncomePercent <= 0 {
			investor.DefaultIncomePercent = 100
		}
		if merchant != nil {
			investor.MerchantID = merchant.ID
		}
		a.store.Investors[investor.ID] = investor
		if err := a.store.persistLocked(); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, investorAPIPayloadLocked(a.store, investor, user, 0))
		return
	}

	if len(parts) == 3 && parts[2] == "overview" && r.Method == http.MethodGet {
		a.handleInvestorsOverview(w, r, user)
		return
	}

	if len(parts) == 2 && r.Method == http.MethodGet {
		months := parseForecastMonths(r)
		a.store.mu.RLock()
		defer a.store.mu.RUnlock()
		investors := make([]map[string]any, 0, len(a.store.Investors))
		for _, investor := range a.store.Investors {
			if !a.store.investorAccessibleLocked(user, investor) {
				continue
			}
			investors = append(investors, investorAPIPayloadLocked(a.store, investor, user, months))
		}
		writeJSON(w, http.StatusOK, investors)
		return
	}

	if len(parts) == 4 && parts[3] == "payout" && r.Method == http.MethodPost {
		a.handleInvestorPayout(w, r, parts, user)
		return
	}

	if len(parts) == 4 && parts[3] == "payouts" && r.Method == http.MethodGet {
		a.handleInvestorPayoutsList(w, r, parts, user)
		return
	}

	if len(parts) == 3 && (r.Method == http.MethodPut || r.Method == http.MethodPatch) {
		if !a.requirePaidSubscription(w, user, "Инвесторы доступны по тарифу 500 ₽/мес") {
			return
		}
		var req struct {
			Name                 string  `json:"name"`
			Email                string  `json:"email"`
			Phone                string  `json:"phone"`
			Balance              *Money  `json:"balance"`
			IncomeMode           string  `json:"income_mode"`
			DefaultIncomePercent float64 `json:"default_income_percent"`
			FixedIncomeAmount    Money   `json:"fixed_income_amount"`
		}
		if !decode(w, r, &req) {
			return
		}
		a.store.mu.Lock()
		defer a.store.mu.Unlock()
		investor := a.store.Investors[parts[2]]
		if investor == nil || !a.store.investorAccessibleLocked(user, investor) {
			writeError(w, http.StatusNotFound, "investor not found")
			return
		}
		if strings.TrimSpace(req.Name) != "" {
			investor.Name = strings.TrimSpace(req.Name)
		}
		investor.Email = strings.TrimSpace(req.Email)
		investor.Phone = strings.TrimSpace(req.Phone)
		if req.Balance != nil {
			newBalance := *req.Balance
			if newBalance < 0 {
				writeError(w, http.StatusBadRequest, "balance cannot be negative")
				return
			}
			if newBalance < investor.EarnedBalance {
				writeError(w, http.StatusBadRequest, "баланс не может быть меньше начисленного дохода; сначала оформите выплату")
				return
			}
			investor.Balance = newBalance
		}
		if strings.TrimSpace(req.IncomeMode) != "" {
			mode := normalizedInvestorIncomeMode(req.IncomeMode)
			if mode == InvestorIncomeFixedAmount && req.FixedIncomeAmount <= 0 && investor.FixedIncomeAmount <= 0 {
				writeError(w, http.StatusBadRequest, "укажите фиксированную сумму дохода")
				return
			}
			investor.IncomeMode = mode
			if mode == InvestorIncomeFixedAmount {
				if req.FixedIncomeAmount > 0 {
					investor.FixedIncomeAmount = req.FixedIncomeAmount
				}
				investor.DefaultIncomePercent = 0
			} else {
				investor.FixedIncomeAmount = 0
				if req.DefaultIncomePercent > 0 {
					investor.DefaultIncomePercent = normalizedIncomePercent(req.DefaultIncomePercent)
				} else if investor.DefaultIncomePercent <= 0 {
					investor.DefaultIncomePercent = 100
				}
			}
		} else if req.DefaultIncomePercent > 0 {
			investor.DefaultIncomePercent = normalizedIncomePercent(req.DefaultIncomePercent)
		} else if req.FixedIncomeAmount > 0 {
			investor.IncomeMode = InvestorIncomeFixedAmount
			investor.FixedIncomeAmount = req.FixedIncomeAmount
		}
		investor.UpdatedAt = time.Now().UTC()
		if err := a.store.persistLocked(); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, investorAPIPayloadLocked(a.store, investor, user, 0))
		return
	}

	if len(parts) == 3 && r.Method == http.MethodDelete {
		if !a.requirePaidSubscription(w, user, "Инвесторы доступны по тарифу 500 ₽/мес") {
			return
		}
		a.store.mu.Lock()
		defer a.store.mu.Unlock()
		investor := a.store.Investors[parts[2]]
		if investor == nil || !a.store.investorAccessibleLocked(user, investor) {
			writeError(w, http.StatusNotFound, "investor not found")
			return
		}
		if err := a.store.deleteInvestorLocked(parts[2]); err != nil {
			msg := err.Error()
			if strings.Contains(msg, "not found") {
				writeError(w, http.StatusNotFound, msg)
				return
			}
			writeError(w, http.StatusConflict, msg)
			return
		}
		if err := a.store.persistLocked(); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
		return
	}

	writeError(w, http.StatusNotFound, "not found")
}

func (a *App) handleProducts(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if len(parts) == 2 && r.Method == http.MethodPost {
		if !a.requirePaidSubscription(w, user, "Каталог товаров доступен по тарифу 500 ₽/мес") {
			return
		}
		var req struct {
			MerchantID           string        `json:"merchant_id"`
			Name                 string        `json:"name"`
			Description          string        `json:"description"`
			Price                Money         `json:"price"`
			Currency             string        `json:"currency"`
			MinInstallmentPeriod int           `json:"min_installment_period"`
			MaxInstallmentPeriod int           `json:"max_installment_period"`
			MinDownPayment       Money         `json:"min_down_payment"`
			InstallmentTerms     []ProductTerm `json:"installment_terms"`
			InstallmentAvailable *bool         `json:"installment_available"`
		}
		if !decode(w, r, &req) {
			return
		}
		if req.Currency == "" {
			req.Currency = defaultCurrency
		}
		if req.MinInstallmentPeriod == 0 {
			req.MinInstallmentPeriod = 3
		}
		if req.MaxInstallmentPeriod == 0 {
			req.MaxInstallmentPeriod = 12
		}
		available := true
		if req.InstallmentAvailable != nil {
			available = *req.InstallmentAvailable
		}
		if req.MerchantID == "" || strings.TrimSpace(req.Name) == "" || !req.Price.IsPositive() {
			writeError(w, http.StatusBadRequest, "merchant_id, name and positive price are required")
			return
		}
		if req.MinInstallmentPeriod <= 0 || req.MaxInstallmentPeriod < req.MinInstallmentPeriod {
			writeError(w, http.StatusBadRequest, "invalid installment period range")
			return
		}
		if len(req.InstallmentTerms) == 0 {
			for months := req.MinInstallmentPeriod; months <= req.MaxInstallmentPeriod; months++ {
				req.InstallmentTerms = append(req.InstallmentTerms, ProductTerm{Months: months, MarkupPercent: 0})
			}
		}
		if err := validateTerms(req.InstallmentTerms, req.MinInstallmentPeriod, req.MaxInstallmentPeriod); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}

		a.store.mu.Lock()
		defer a.store.mu.Unlock()
		if a.store.Merchants[req.MerchantID] == nil {
			writeError(w, http.StatusBadRequest, "merchant_id does not exist")
			return
		}
		if !a.store.userOwnsMerchantLocked(user, req.MerchantID) {
			writeError(w, http.StatusForbidden, "cannot create product for another seller")
			return
		}
		now := time.Now().UTC()
		product := &Product{
			ID:                   newID(),
			MerchantID:           req.MerchantID,
			Name:                 strings.TrimSpace(req.Name),
			Description:          strings.TrimSpace(req.Description),
			Price:                req.Price,
			Currency:             strings.ToUpper(req.Currency),
			MinInstallmentPeriod: req.MinInstallmentPeriod,
			MaxInstallmentPeriod: req.MaxInstallmentPeriod,
			MinDownPayment:       req.MinDownPayment,
			InstallmentTerms:     req.InstallmentTerms,
			InstallmentAvailable: available,
			Active:               true,
			CreatedAt:            now,
			UpdatedAt:            now,
		}
		a.store.Products[product.ID] = product
		if err := a.store.saveLocked(); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusCreated, product)
		return
	}

	if len(parts) == 2 && r.Method == http.MethodGet {
		merchantID := r.URL.Query().Get("merchant_id")
		onlyInstallment := r.URL.Query().Get("installment_available") == "true"
		a.store.mu.RLock()
		defer a.store.mu.RUnlock()
		products := make([]*Product, 0, len(a.store.Products))
		for _, product := range a.store.Products {
			if merchantID != "" && product.MerchantID != merchantID {
				continue
			}
			if !a.store.userOwnsMerchantLocked(user, product.MerchantID) {
				continue
			}
			if onlyInstallment && !product.InstallmentAvailable {
				continue
			}
			products = append(products, product)
		}
		writeJSON(w, http.StatusOK, products)
		return
	}

	if len(parts) == 3 && r.Method == http.MethodGet {
		a.store.mu.RLock()
		defer a.store.mu.RUnlock()
		product := a.store.Products[parts[2]]
		if product == nil || !a.store.userOwnsMerchantLocked(user, product.MerchantID) {
			writeError(w, http.StatusNotFound, "product not found")
			return
		}
		writeJSON(w, http.StatusOK, product)
		return
	}

	if len(parts) == 4 && parts[3] == "calculate" && r.Method == http.MethodPost {
		var req struct {
			TermMonths   int     `json:"term_months"`
			DownPayment  Money   `json:"down_payment"`
			InterestRate float64 `json:"interest_rate"`
		}
		if !decode(w, r, &req) {
			return
		}
		a.store.mu.RLock()
		product := a.store.Products[parts[2]]
		accessible := product != nil && a.store.userOwnsMerchantLocked(user, product.MerchantID)
		a.store.mu.RUnlock()
		if !accessible {
			writeError(w, http.StatusNotFound, "product not found")
			return
		}
		result, err := calculateTerms(product, req.TermMonths, req.DownPayment, req.InterestRate, true)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, result)
		return
	}

	if len(parts) == 3 && (r.Method == http.MethodPut || r.Method == http.MethodPatch) {
		if !a.requirePaidSubscription(w, user, "Каталог товаров доступен по тарифу 500 ₽/мес") {
			return
		}
		var req struct {
			MerchantID           string        `json:"merchant_id"`
			Name                 string        `json:"name"`
			Description          string        `json:"description"`
			Price                Money         `json:"price"`
			MinInstallmentPeriod int           `json:"min_installment_period"`
			MaxInstallmentPeriod int           `json:"max_installment_period"`
			MinDownPayment       Money         `json:"min_down_payment"`
			InstallmentTerms     []ProductTerm `json:"installment_terms"`
			Active               *bool         `json:"active"`
		}
		if !decode(w, r, &req) {
			return
		}
		a.store.mu.Lock()
		defer a.store.mu.Unlock()
		product := a.store.Products[parts[2]]
		if product == nil || !a.store.userOwnsMerchantLocked(user, product.MerchantID) {
			writeError(w, http.StatusNotFound, "product not found")
			return
		}
		if req.MerchantID != "" {
			if a.store.Merchants[req.MerchantID] == nil {
				writeError(w, http.StatusBadRequest, "merchant_id does not exist")
				return
			}
			if !a.store.userOwnsMerchantLocked(user, req.MerchantID) {
				writeError(w, http.StatusForbidden, "cannot move product to another seller")
				return
			}
			product.MerchantID = req.MerchantID
		}
		if strings.TrimSpace(req.Name) != "" {
			product.Name = strings.TrimSpace(req.Name)
		}
		product.Description = strings.TrimSpace(req.Description)
		if req.Price > 0 {
			product.Price = req.Price
		}
		if req.MinInstallmentPeriod > 0 {
			product.MinInstallmentPeriod = req.MinInstallmentPeriod
		}
		if req.MaxInstallmentPeriod > 0 {
			product.MaxInstallmentPeriod = req.MaxInstallmentPeriod
		}
		if req.MinDownPayment >= 0 {
			product.MinDownPayment = req.MinDownPayment
		}
		if len(req.InstallmentTerms) > 0 {
			if err := validateTerms(req.InstallmentTerms, product.MinInstallmentPeriod, product.MaxInstallmentPeriod); err != nil {
				writeError(w, http.StatusBadRequest, err.Error())
				return
			}
			product.InstallmentTerms = req.InstallmentTerms
		}
		if req.Active != nil {
			product.Active = *req.Active
		}
		product.Currency = defaultCurrency
		product.UpdatedAt = time.Now().UTC()
		report := a.store.reconcileLocked()
		if err := a.store.saveLocked(); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"product": product, "reconcile": report})
		return
	}

	writeError(w, http.StatusNotFound, "not found")
}

func (a *App) handleContracts(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if len(parts) == 2 && r.Method == http.MethodPost {
		a.withIdempotency(w, r, user, func(w http.ResponseWriter) {
		var req struct {
			ClientID            string                        `json:"client_id"`
			Client              ClientInput                   `json:"client"`
			ProductID           string                        `json:"product_id"`
			AdHocProductName    string                        `json:"adhoc_product_name"`
			AdHocProductPrice   Money                         `json:"adhoc_product_price"`
			AdHocMarkupPercent  float64                       `json:"adhoc_markup_percent"`
			InvestorID            string                        `json:"investor_id"`
			InvestorShare         float64                       `json:"investor_share"`
			InvestorIncomePercent float64                       `json:"investor_income_percent"`
			InvestorAllocations   []contractInvestorAmountInput `json:"investor_allocations"`
			TermMonths         int         `json:"term_months"`
			DownPayment        Money       `json:"down_payment"`
			InterestRate       float64     `json:"interest_rate"`
			StartDate          string      `json:"start_date"`
			CreditLimit        Money       `json:"credit_limit"`
			SkipScoring        bool           `json:"skip_scoring"`
			Notes              string         `json:"notes"`
			Guarantor          GuarantorInput `json:"guarantor"`
		}
		if !decode(w, r, &req) {
			return
		}
		if req.ClientID != "" {
			req.Client.ID = req.ClientID
		}
		if !a.checkTrialContractCreate(w, user, req.ClientID, req.Client) {
			return
		}
		if !hasActiveSubscription(user) {
			if req.InvestorID != "" || len(req.InvestorAllocations) > 0 {
				a.writeSubscriptionRequired(w, "Инвесторы в договоре доступны по тарифу 500 ₽/мес")
				return
			}
			if req.ProductID != "" {
				a.writeSubscriptionRequired(w, "На пробном тарифе используйте разовый товар с ручным вводом клиента")
				return
			}
		}

		a.store.mu.Lock()
		defer a.store.mu.Unlock()
		sellerMerchant := a.store.merchantForUserLocked(user.ID)
		if user.Role == "seller" && sellerMerchant == nil {
			writeError(w, http.StatusBadRequest, "merchant profile is not configured")
			return
		}
		client, created, err := a.store.findOrCreateClientForSellerLocked(req.Client, user)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if client == nil {
			client = user
		}
		clientScope := a.store.scopeForSellerClientLocked(client, user, created, req.Client.Scope)
		if _, err := a.store.registerSellerClientLocked(client, user, clientScope, req.Client.SellerNotes); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}

		product := a.store.Products[req.ProductID]
		if product == nil {
			if strings.TrimSpace(req.AdHocProductName) == "" || !req.AdHocProductPrice.IsPositive() {
				writeError(w, http.StatusBadRequest, "select product or provide adhoc_product_name and adhoc_product_price")
				return
			}
			if req.TermMonths <= 0 {
				writeError(w, http.StatusBadRequest, "term_months is required for adhoc product")
				return
			}
			adhocMerchantID := ""
			if sellerMerchant != nil {
				adhocMerchantID = sellerMerchant.ID
			}
			product = &Product{
				ID:                   newID(),
				MerchantID:           adhocMerchantID,
				Name:                 strings.TrimSpace(req.AdHocProductName),
				Description:          "Разовый товар, созданный при оформлении рассрочки",
				Price:                req.AdHocProductPrice,
				Currency:             defaultCurrency,
				MinInstallmentPeriod: req.TermMonths,
				MaxInstallmentPeriod: req.TermMonths,
				InstallmentTerms:     []ProductTerm{{Months: req.TermMonths, MarkupPercent: req.AdHocMarkupPercent}},
				InstallmentAvailable: true,
				Active:               true,
				CreatedAt:            time.Now().UTC(),
				UpdatedAt:            time.Now().UTC(),
			}
			a.store.Products[product.ID] = product
			req.ProductID = product.ID
		} else {
			if !product.Active || !product.InstallmentAvailable {
				writeError(w, http.StatusBadRequest, "product is not available for installment")
				return
			}
			if user.Role == "seller" && !a.store.userOwnsMerchantLocked(user, product.MerchantID) {
				writeError(w, http.StatusForbidden, "product belongs to another seller")
				return
			}
			if markup, ok := markupForTerm(product, req.TermMonths); ok && req.InterestRate == 0 {
				req.InterestRate = markup
			}
		}
		var merchant *Merchant
		if product.MerchantID != "" {
			merchant = a.store.Merchants[product.MerchantID]
			if merchant == nil || !merchant.Active {
				writeError(w, http.StatusBadRequest, "merchant is not active")
				return
			}
			if !a.store.requireMerchantPermLocked(w, user, merchant.ID, PermContractWrite) {
				return
			}
		} else if sellerMerchant != nil && !a.store.requireMerchantPermLocked(w, user, sellerMerchant.ID, PermContractWrite) {
			return
		}
		terms, err := calculateTerms(product, req.TermMonths, req.DownPayment, req.InterestRate, true)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		req.CreditLimit = creditLimitOrDefault(req.CreditLimit)
		if !req.SkipScoring {
			currentDebt := a.store.clientDebtLocked(client.ID)
			if currentDebt+terms.TotalAmount > req.CreditLimit {
				writeError(w, http.StatusUnprocessableEntity, "scoring rejected: credit limit exceeded")
				return
			}
		}

		start, err := parseDateOrToday(req.StartDate)
		if err != nil {
			writeError(w, http.StatusBadRequest, "start_date must be YYYY-MM-DD")
			return
		}
		now := time.Now().UTC()
		investorAllocations, err := a.store.resolveContractInvestorAllocations(user, terms.Principal, req.InvestorAllocations, req.InvestorID, req.InvestorShare, req.InvestorIncomePercent)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if err := a.store.fundContractInvestorsLocked(investorAllocations, now); err != nil {
			writeError(w, http.StatusUnprocessableEntity, err.Error())
			return
		}
		contract := &Contract{
			ID:                  newID(),
			Number:              "C-" + now.Format("20060102") + "-" + strings.ToUpper(randomHex(3)),
			ClientID:            client.ID,
			MerchantID:          product.MerchantID,
			ProductID:           product.ID,
			InvestorAllocations: investorAllocations,
			TotalAmount:         terms.TotalAmount,
			Currency:            product.Currency,
			TermMonths:          req.TermMonths,
			MonthlyPayment:      terms.MonthlyPayment,
			DownPayment:         req.DownPayment,
			InterestRate:        req.InterestRate,
			Commission:          terms.Commission,
			Status:         "active",
			StartDate:      start.Format("2006-01-02"),
			EndDate:        start.AddDate(0, req.TermMonths, 0).Format("2006-01-02"),
			Remaining:      terms.TotalAmount,
			Notes:          strings.TrimSpace(req.Notes),
			CreatedAt:      now,
			UpdatedAt: now,
		}
		syncContractInvestorSummary(contract)
		a.store.Contracts[contract.ID] = contract
		for _, item := range buildSchedule(contract, start) {
			a.store.Schedules[item.ID] = item
		}
		if g, err := a.store.upsertGuarantorForContractLocked(contract.ID, req.Guarantor); err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		} else if g != nil {
			contract.GuarantorID = g.ID
		}
		if err := a.store.saveLocked(); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		a.store.recordEntityAuditLocked(r, user, contract.MerchantID, "contract", contract.ID, "created",
			fmt.Sprintf("Создан договор %s", contract.Number),
			map[string]any{"client_id": client.ID, "product_id": product.ID, "total_amount": contract.TotalAmount})
		payload := map[string]any{
			"contract":     contract,
			"guarantor":    a.store.guarantorByContractIDLocked(contract.ID),
			"client_id":    client.ID,
			"client_scope": clientScope,
		}
		if v := a.store.globalVerificationLocked(client.ID); v != nil {
			payload["client_global_status"] = v.Status
		}
		writeJSON(w, http.StatusCreated, payload)
		})
		return
	}

	if len(parts) == 2 && r.Method == http.MethodGet {
		status := r.URL.Query().Get("status")
		if paginatedContractsRequested(r) {
			page, limit := parsePageLimit(r)
			since := parseUpdatedSince(r)
			if since.IsZero() {
				if result, err, ok := a.store.listContractsPageDB(user, status, page, limit); ok {
					if err != nil {
						writeError(w, http.StatusInternalServerError, err.Error())
						return
					}
					writeJSON(w, http.StatusOK, result)
					return
				}
			}
			a.store.mu.RLock()
			result := a.store.listContractsPaginatedLocked(user, status, since, page, limit)
			a.store.mu.RUnlock()
			writeJSON(w, http.StatusOK, result)
			return
		}
		a.store.mu.RLock()
		defer a.store.mu.RUnlock()
		contracts := make([]*Contract, 0, len(a.store.Contracts))
		for _, contract := range a.store.Contracts {
			if status != "" && contract.Status != status {
				continue
			}
			if !a.store.userOwnsMerchantLocked(user, contract.MerchantID) {
				continue
			}
			contracts = append(contracts, contract)
		}
		writeJSON(w, http.StatusOK, contracts)
		return
	}

	if len(parts) == 3 && r.Method == http.MethodGet {
		a.refreshOverduePersist(user)
		a.store.mu.RLock()
		contract := a.store.Contracts[parts[2]]
		if contract == nil || !a.store.userOwnsMerchantLocked(user, contract.MerchantID) {
			a.store.mu.RUnlock()
			writeError(w, http.StatusNotFound, "contract not found")
			return
		}
		writeJSON(w, http.StatusOK, contract)
		a.store.mu.RUnlock()
		return
	}

	if len(parts) == 4 && parts[2] == "client" && r.Method == http.MethodGet {
		clientID := parts[3]
		a.store.mu.RLock()
		defer a.store.mu.RUnlock()
		contracts := make([]*Contract, 0)
		for _, contract := range a.store.Contracts {
			if contract.ClientID == clientID && a.store.userOwnsMerchantLocked(user, contract.MerchantID) {
				contracts = append(contracts, contract)
			}
		}
		writeJSON(w, http.StatusOK, contracts)
		return
	}

	if len(parts) == 4 && parts[3] == "schedule" && r.Method == http.MethodGet {
		contractID := parts[2]
		a.store.mu.Lock()
		defer a.store.mu.Unlock()
		if a.store.Contracts[contractID] == nil || !a.store.userOwnsMerchantLocked(user, a.store.Contracts[contractID].MerchantID) {
			writeError(w, http.StatusNotFound, "contract not found")
			return
		}
		a.store.refreshOverdueLocked(contractID)
		_ = a.store.saveLocked()
		writeJSON(w, http.StatusOK, a.store.scheduleByContractLocked(contractID))
		return
	}

	if len(parts) == 4 && parts[3] == "guarantor" {
		a.handleContractGuarantor(w, r, parts, user)
		return
	}

	if len(parts) == 4 && parts[3] == "detail" && r.Method == http.MethodGet {
		contractID := parts[2]
		a.store.mu.Lock()
		defer a.store.mu.Unlock()
		contract := a.store.Contracts[contractID]
		if contract == nil || !a.store.userOwnsMerchantLocked(user, contract.MerchantID) {
			writeError(w, http.StatusNotFound, "contract not found")
			return
		}
		a.store.refreshOverdueLocked(contractID)
		_ = a.store.saveLocked()
		payments := make([]*Payment, 0)
		for _, payment := range a.store.Payments {
			if payment.ContractID == contractID {
				payments = append(payments, payment)
			}
		}
		var investor *Investor
		if contract.InvestorID != "" {
			investor = a.store.Investors[contract.InvestorID]
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"contract":  contract,
			"client":    a.store.Users[contract.ClientID],
			"product":   a.store.Products[contract.ProductID],
			"merchant":  a.store.Merchants[contract.MerchantID],
			"investor":  investor,
			"investors": contractInvestorDetails(a.store, contract),
			"guarantor": a.store.guarantorByContractIDLocked(contractID),
			"schedule":  a.store.scheduleByContractLocked(contractID),
			"payments":  payments,
		})
		return
	}

	if len(parts) == 4 && parts[3] == "audit" && r.Method == http.MethodGet {
		contractID := parts[2]
		a.store.mu.RLock()
		contract := a.store.Contracts[contractID]
		if contract == nil || !a.store.userCanAccessMerchantLocked(user, contract.MerchantID) {
			a.store.mu.RUnlock()
			writeError(w, http.StatusNotFound, "contract not found")
			return
		}
		entries := a.store.contractAuditListLocked(contract.MerchantID, contractID, 80)
		a.store.mu.RUnlock()
		writeJSON(w, http.StatusOK, entries)
		return
	}

	if len(parts) == 4 && parts[3] == "cancel" && r.Method == http.MethodPost {
		if !a.requirePaidSubscription(w, user, "Управление договорами доступно по тарифу 500 ₽/mес") {
			return
		}
		a.store.mu.Lock()
		defer a.store.mu.Unlock()
		contract := a.store.Contracts[parts[2]]
		if contract == nil || !a.store.userCanAccessMerchantLocked(user, contract.MerchantID) {
			writeError(w, http.StatusNotFound, "contract not found")
			return
		}
		if !a.store.requireMerchantPermLocked(w, user, contract.MerchantID, PermContractCancel) {
			return
		}
		if contract.TotalPaid > 0 {
			writeError(w, http.StatusConflict, "contract with payments cannot be cancelled")
			return
		}
		contract.Status = "cancelled"
		contract.UpdatedAt = time.Now().UTC()
		if err := a.store.saveLocked(); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		a.store.recordEntityAuditLocked(r, user, contract.MerchantID, "contract", contract.ID, "cancelled",
			fmt.Sprintf("Отменён договор %s", contract.Number), nil)
		writeJSON(w, http.StatusOK, contract)
		return
	}

	writeError(w, http.StatusNotFound, "not found")
}

func (a *App) handlePayments(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if len(parts) == 2 && r.Method == http.MethodPost {
		a.withIdempotency(w, r, user, func(w http.ResponseWriter) {
		if !a.requirePaidSubscription(w, user, "Запись платежей доступна по тарифу 500 ₽/мес") {
			return
		}
		var req struct {
			ContractID      string `json:"contract_id"`
			ScheduleID      string `json:"schedule_id"`
			Amount          Money  `json:"amount"`
			Method          string `json:"method"`
			OverpaymentMode string `json:"overpayment_mode"`
			Notes           string `json:"notes"`
		}
		if !decode(w, r, &req) {
			return
		}
		if req.Method == "" {
			req.Method = "manual"
		}
		if req.OverpaymentMode == "" {
			req.OverpaymentMode = "next_month"
		}
		if req.ContractID == "" || req.ScheduleID == "" || !req.Amount.IsPositive() {
			writeError(w, http.StatusBadRequest, "contract_id, schedule_id and positive amount are required")
			return
		}

		a.store.mu.Lock()
		defer a.store.mu.Unlock()
		contract := a.store.Contracts[req.ContractID]
		item := a.store.Schedules[req.ScheduleID]
		if contract == nil || item == nil || item.ContractID != contract.ID {
			writeError(w, http.StatusBadRequest, "contract or schedule item not found")
			return
		}
		if !a.store.userCanAccessMerchantLocked(user, contract.MerchantID) {
			writeError(w, http.StatusForbidden, "contract belongs to another seller")
			return
		}
		if !a.store.requireMerchantPermLocked(w, user, contract.MerchantID, PermPayment) {
			return
		}
		if contract.Status == "cancelled" || contract.Status == "completed" {
			writeError(w, http.StatusConflict, "contract is not payable")
			return
		}

		now := time.Now().UTC()
		summary, err := a.store.applyPaymentLocked(contract, item.ID, req.Amount, req.OverpaymentMode, now)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		contract.TotalPaid += summary.PrincipalPaid + summary.InstallmentIncome + summary.InvestorIncome
		if contract.TotalPaid >= contract.TotalAmount || contract.Remaining <= 0 {
			contract.TotalPaid = contract.TotalAmount
			contract.Remaining = 0
			contract.Status = "completed"
		} else {
			contract.Remaining = contract.TotalAmount - contract.TotalPaid
			contract.Status = "active"
		}
		contract.UpdatedAt = now
		payment := &Payment{
			ID:                newID(),
			Number:            "P-" + now.Format("20060102") + "-" + strings.ToUpper(randomHex(3)),
			ContractID:        contract.ID,
			ClientID:          contract.ClientID,
			ScheduleID:        item.ID,
			Amount:            req.Amount,
			Currency:          contract.Currency,
			Type:              "installment",
			Method:            req.Method,
			Status:            "completed",
			DueDate:           item.DueDate,
			PaidDate:          &now,
			InvestorIncome:    summary.InvestorIncome,
			InstallmentIncome: summary.InstallmentIncome,
			PrincipalPaid:     summary.PrincipalPaid,
			PenaltyPaid:       summary.PenaltyPaid,
			OverpaymentMode:   req.OverpaymentMode,
			Notes:             strings.TrimSpace(req.Notes),
			CreatedAt:         now,
			UpdatedAt:         now,
		}
		a.store.Payments[payment.ID] = payment
		if err := a.store.saveLocked(); err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		a.store.recordEntityAuditLocked(r, user, contract.MerchantID, "contract", contract.ID, "payment",
			fmt.Sprintf("Платёж %s по договору %s: %s", payment.Number, contract.Number, formatRublesDisplay(req.Amount)),
			map[string]any{"payment_id": payment.ID, "schedule_id": item.ID, "amount": req.Amount})
		if merchant := a.store.Merchants[contract.MerchantID]; merchant != nil {
			a.publishSellerEvent(merchant.UserID, "payment.completed", map[string]any{
				"contract_id": contract.ID,
				"payment_id":  payment.ID,
				"amount":      payment.Amount,
				"method":      payment.Method,
			})
		}
		writeJSON(w, http.StatusCreated, payment)
		})
		return
	}

	if len(parts) == 2 && r.Method == http.MethodGet {
		if paginatedPaymentsRequested(r) {
			page, limit := parsePageLimit(r)
			since := parseUpdatedSince(r)
			if since.IsZero() {
				if result, err, ok := a.store.listPaymentsPageDB(user, page, limit); ok {
					if err != nil {
						writeError(w, http.StatusInternalServerError, err.Error())
						return
					}
					writeJSON(w, http.StatusOK, result)
					return
				}
			}
			a.store.mu.RLock()
			result := a.store.listPaymentsPaginatedLocked(user, since, page, limit)
			a.store.mu.RUnlock()
			writeJSON(w, http.StatusOK, result)
			return
		}
		a.store.mu.RLock()
		defer a.store.mu.RUnlock()
		payments := make([]*Payment, 0, len(a.store.Payments))
		for _, payment := range a.store.Payments {
			contract := a.store.Contracts[payment.ContractID]
			if contract == nil || !a.store.userOwnsMerchantLocked(user, contract.MerchantID) {
				continue
			}
			payments = append(payments, payment)
		}
		writeJSON(w, http.StatusOK, payments)
		return
	}

	if len(parts) == 3 && r.Method == http.MethodGet {
		a.store.mu.RLock()
		defer a.store.mu.RUnlock()
		payment := a.store.Payments[parts[2]]
		if payment == nil {
			writeError(w, http.StatusNotFound, "payment not found")
			return
		}
		contract := a.store.Contracts[payment.ContractID]
		if contract == nil || !a.store.userOwnsMerchantLocked(user, contract.MerchantID) {
			writeError(w, http.StatusNotFound, "payment not found")
			return
		}
		writeJSON(w, http.StatusOK, payment)
		return
	}

	if len(parts) == 4 && parts[2] == "client" && r.Method == http.MethodGet {
		clientID := parts[3]
		a.store.mu.RLock()
		defer a.store.mu.RUnlock()
		payments := make([]*Payment, 0)
		for _, payment := range a.store.Payments {
			if payment.ClientID != clientID {
				continue
			}
			contract := a.store.Contracts[payment.ContractID]
			if contract == nil || !a.store.userOwnsMerchantLocked(user, contract.MerchantID) {
				continue
			}
			payments = append(payments, payment)
		}
		writeJSON(w, http.StatusOK, payments)
		return
	}

	writeError(w, http.StatusNotFound, "not found")
}

func (a *App) handleScoring(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if len(parts) != 3 || parts[2] != "check" || r.Method != http.MethodPost {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	var req struct {
		ClientID        string `json:"client_id"`
		RequestedAmount Money  `json:"requested_amount"`
		CreditLimit     Money  `json:"credit_limit"`
	}
	if !decode(w, r, &req) {
		return
	}
	if req.ClientID == "" {
		req.ClientID = user.ID
	}
	req.CreditLimit = creditLimitOrDefault(req.CreditLimit)
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	if a.store.Users[req.ClientID] == nil {
		writeError(w, http.StatusBadRequest, "client_id does not exist")
		return
	}
	debt := a.store.clientDebtLocked(req.ClientID)
	approved := debt+req.RequestedAmount <= req.CreditLimit
	rating := "A"
	if debt > req.CreditLimit/2 {
		rating = "B"
	}
	if !approved {
		rating = "C"
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"client_id":        req.ClientID,
		"approved":         approved,
		"rating":           rating,
		"credit_limit":     req.CreditLimit,
		"current_debt":     debt,
		"requested_amount": req.RequestedAmount,
		"available_limit":  req.CreditLimit - debt,
	})
}

func (a *App) handlePassport(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if len(parts) != 3 || parts[2] != "extract" || r.Method != http.MethodPost {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	if err := r.ParseMultipartForm(20 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "multipart form is required")
		return
	}
	mainFile, mainHeader, err := r.FormFile("main_page")
	if err != nil {
		writeError(w, http.StatusBadRequest, "main_page photo is required")
		return
	}
	defer mainFile.Close()
	mainBytes, err := io.ReadAll(io.LimitReader(mainFile, 10<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "cannot read main_page")
		return
	}
	regBytes := mainBytes
	regHeader := mainHeader
	if regFile, regFileHeader, err := r.FormFile("registration_page"); err == nil {
		defer regFile.Close()
		regHeader = regFileHeader
		regBytes, err = io.ReadAll(io.LimitReader(regFile, 10<<20))
		if err != nil {
			writeError(w, http.StatusBadRequest, "cannot read registration_page")
			return
		}
	}
	hasRegistrationPage := regHeader.Filename != mainHeader.Filename && len(regBytes) > 0
	extracted, docType, err := callRussianDocsOCR(mainBytes, regBytes, mainHeader.Filename, regHeader.Filename, hasRegistrationPage)
	if err != nil {
		writeError(w, http.StatusBadGateway, err.Error())
		return
	}
	missing := missingPassportExtractFields(extracted)
	hints := passportExtractHints(extracted, hasRegistrationPage)
	doc := &PassportDocument{
		ID:                      newID(),
		MainPageFileName:        mainHeader.Filename,
		RegistrationFileName:    regHeader.Filename,
		MainPageContentType:     mainHeader.Header.Get("Content-Type"),
		RegistrationContentType: regHeader.Header.Get("Content-Type"),
		DocType:                 docType,
		Extracted:               extracted,
		MissingFields:           missing,
		Hints:                   hints,
		CreatedAt:               time.Now().UTC(),
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	a.store.PassportDocuments[doc.ID] = doc
	if err := a.store.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, passportDocumentPublic(doc))
}

func (a *App) handleExport(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if len(parts) != 3 || parts[2] != "excel" || r.Method != http.MethodGet {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	file := excelize.NewFile()
	file.SetSheetName("Sheet1", "Clients")
	writeSheet(file, "Clients",
		[]string{"id", "email", "first_name", "last_name", "phone", "passport", "passport_issued_by", "passport_issue_date", "registration_address", "address", "birth_date", "role"},
		usersRows(a.store.Users),
	)
	writeSheet(file, "Merchants",
		[]string{"id", "user_id", "code", "name", "email", "phone", "description", "active"},
		merchantsRows(a.store.Merchants),
	)
	writeSheet(file, "Investors",
		[]string{"id", "name", "email", "phone", "balance"},
		investorsRows(a.store.Investors),
	)
	writeSheet(file, "Products",
		[]string{"id", "merchant_id", "name", "description", "price", "currency", "min_installment_period", "max_installment_period", "min_down_payment", "installment_terms"},
		productsRows(a.store.Products),
	)
	writeSheet(file, "Contracts",
		[]string{"id", "number", "client_id", "merchant_id", "product_id", "investor_id", "total_amount", "currency", "term_months", "monthly_payment", "down_payment", "interest_rate", "commission", "status", "start_date", "end_date", "total_paid", "remaining_amount", "notes"},
		contractsRows(a.store.Contracts),
	)
	writeSheet(file, "Schedules",
		[]string{"id", "contract_id", "installment_number", "principal_amount", "interest_amount", "total_amount", "currency", "due_date", "paid_date", "status", "paid_amount", "penalty_amount", "days_overdue"},
		schedulesRows(a.store.Schedules),
	)
	writeSheet(file, "Payments",
		[]string{"id", "number", "contract_id", "client_id", "schedule_id", "amount", "currency", "method", "status", "due_date", "paid_date", "investor_income", "installment_income", "principal_paid", "penalty_paid", "notes"},
		paymentsRows(a.store.Payments),
	)
	buf, err := file.WriteToBuffer()
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="installment-export.xlsx"`)
	_, _ = w.Write(buf.Bytes())
}

func (a *App) handleImport(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if len(parts) != 3 || parts[2] != "excel" || r.Method != http.MethodPost {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	if !a.requirePaidSubscription(w, user, "Импорт Excel доступен по тарифу 500 ₽/мес") {
		return
	}
	if err := r.ParseMultipartForm(30 << 20); err != nil {
		writeError(w, http.StatusBadRequest, "multipart form is required")
		return
	}
	src, _, err := r.FormFile("file")
	if err != nil {
		writeError(w, http.StatusBadRequest, "file is required")
		return
	}
	defer src.Close()
	data, err := io.ReadAll(io.LimitReader(src, 30<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "cannot read file")
		return
	}
	file, err := excelize.OpenReader(bytes.NewReader(data))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid xlsx file: "+err.Error())
		return
	}
	a.store.mu.Lock()
	merchant := a.store.merchantForSellerAccessLocked(user)
	if merchant == nil || !a.store.requireMerchantPermLocked(w, user, merchant.ID, PermImport) {
		a.store.mu.Unlock()
		return
	}
	var resp map[string]any
	if isRasulWorkbook(file) {
		imported := a.store.importRasulWorkbook(file, user)
		resp = map[string]any{"format": "rasul", "imported": imported}
	} else {
		result := map[string]int{"clients": 0, "investors": 0, "merchants": 0, "products": 0, "contracts": 0}
		result["clients"] = a.store.importClients(file)
		result["investors"] = a.store.importInvestors(file)
		result["merchants"] = a.store.importMerchants(file)
		result["products"] = a.store.importProducts(file)
		result["contracts"] = a.store.importContracts(file)
		resp = map[string]any{"format": "standard", "imported": result}
	}
	a.store.mu.Unlock()
	a.persistStoreAsync()
	writeJSON(w, http.StatusOK, resp)
}

func (a *App) handleAdmin(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if !isAdmin(user) {
		writeError(w, http.StatusForbidden, "admin only")
		return
	}
	if len(parts) >= 3 && parts[2] == "client-data-changes" {
		a.handleAdminClientDataChanges(w, r, parts, user)
		return
	}
	if len(parts) >= 3 && parts[2] == "global-clients" {
		a.handleAdminGlobalClients(w, r, parts, user)
		return
	}
	if len(parts) >= 3 && parts[2] == "support-reports" {
		a.handleAdminSupportReports(w, r, parts, user)
		return
	}
	if len(parts) == 3 && parts[2] == "reindex-entities" && r.Method == http.MethodPost {
		if !a.store.useDB || (!entityTablesEnabled() && !entityRowTablesEnabled()) {
			writeError(w, http.StatusBadRequest, "entity tables not enabled (ENTITY_INDEX_TABLES / ENTITY_ROW_TABLES)")
			return
		}
		a.store.mu.Lock()
		defer a.store.mu.Unlock()
		start := time.Now()
		if entityTablesEnabled() {
			a.store.syncEntityIndexTablesLocked()
		}
		if entityRowTablesEnabled() {
			a.store.syncEntityRowTablesLocked()
		}
		a.store.indexStale = false
		writeJSON(w, http.StatusOK, map[string]any{
			"status":      "ok",
			"duration_ms": time.Since(start).Milliseconds(),
		})
		return
	}
	if len(parts) == 3 && parts[2] == "features" {
		a.handleAdminFeatures(w, r, user)
		return
	}
	if len(parts) == 3 && parts[2] == "db-status" && r.Method == http.MethodGet {
		if !a.store.useDB {
			writeError(w, http.StatusBadRequest, "postgres required")
			return
		}
		_ = a.store.setDBSessionScope(user, true)
		status := map[string]any{
			"entity_row_primary": entityRowReadsPrimary(),
			"entity_index":       entityTablesEnabled(),
			"entity_rows":        entityRowTablesEnabled(),
			"postgres_rls":       postgresRLSEnabled(),
			"snapshots":          appStateSnapshotsEnabled(),
		}
		var n int
		if err := a.store.db.QueryRow(`SELECT COUNT(*) FROM entity_contracts`).Scan(&n); err == nil {
			status["entity_contracts"] = n
		}
		if err := a.store.db.QueryRow(`SELECT COUNT(*) FROM entity_payments`).Scan(&n); err == nil {
			status["entity_payments"] = n
		}
		if err := a.store.db.QueryRow(`SELECT COUNT(*) FROM app_state_snapshots`).Scan(&n); err == nil {
			status["app_state_snapshots"] = n
		}
		writeJSON(w, http.StatusOK, status)
		return
	}
	if len(parts) == 3 && parts[2] == "snapshots" {
		if !a.store.useDB || !appStateSnapshotsEnabled() {
			writeError(w, http.StatusBadRequest, "APP_STATE_SNAPSHOTS not enabled")
			return
		}
		if r.Method == http.MethodGet {
			items, err := a.store.listAppStateSnapshotsMeta(20)
			if err != nil {
				writeError(w, http.StatusInternalServerError, err.Error())
				return
			}
			writeJSON(w, http.StatusOK, map[string]any{"snapshots": items})
			return
		}
		if r.Method == http.MethodPost {
			a.store.mu.RLock()
			a.store.runAppStateSnapshotRLocked()
			a.store.mu.RUnlock()
			writeJSON(w, http.StatusOK, map[string]any{"status": "ok"})
			return
		}
		writeError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if len(parts) != 3 || parts[2] != "reconcile" || r.Method != http.MethodPost {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	a.store.mu.Lock()
	defer a.store.mu.Unlock()
	report := a.store.reconcileLocked()
	if err := a.store.saveLocked(); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (a *App) handleStats(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if len(parts) != 3 || parts[2] != "overview" || r.Method != http.MethodGet {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	a.refreshOverduePersist(user)
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	writeJSON(w, http.StatusOK, a.store.computeStatsOverviewLocked(user))
}

func (a *App) handleNotifications(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if len(parts) >= 3 && parts[2] == "remind" && r.Method == http.MethodPost {
		a.handleSendClientReminder(w, r, user)
		return
	}
	if len(parts) != 2 || r.Method != http.MethodGet {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	days, err := parseNotificationDays(r)
	if err != nil {
		writeError(w, http.StatusBadRequest, "days must be a positive number")
		return
	}
	a.refreshOverduePersist(user)
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	writeJSON(w, http.StatusOK, a.store.buildNotificationsLocked(user, days))
}

func (a *App) handleClientPortal(w http.ResponseWriter, r *http.Request, parts []string, user *User) {
	if len(parts) >= 3 && parts[2] == "payments" {
		a.handleClientPayments(w, r, parts[3:], user)
		return
	}
	if len(parts) >= 3 && parts[2] == "seller-reviews" {
		a.handleClientSellerReviews(w, r, parts, user)
		return
	}
	if len(parts) != 3 || parts[2] != "me" || r.Method != http.MethodGet {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	a.refreshOverduePersist(user)
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	contracts := make([]map[string]any, 0)
	for _, contract := range a.store.Contracts {
		if contract.ClientID != user.ID {
			continue
		}
		product := a.store.Products[contract.ProductID]
		merchant := a.store.Merchants[contract.MerchantID]
		contracts = append(contracts, map[string]any{
			"contract":         contract,
			"product":          product,
			"merchant":         merchantPublic(merchant),
			"schedule":         a.store.scheduleByContractLocked(contract.ID),
			"yookassa_enabled": merchantYooKassaInstallmentsReady(merchant),
		})
	}
	sellerReviews := make([]*SellerReview, 0)
	for _, review := range a.store.SellerReviews {
		if review.ClientID == user.ID {
			sellerReviews = append(sellerReviews, review)
		}
	}
	_ = a.store.saveLocked()
	writeJSON(w, http.StatusOK, map[string]any{
		"client":         publicUser(user),
		"contracts":      contracts,
		"seller_reviews": sellerReviews,
		"features": map[string]any{
			"all_sellers_requires_registration": true,
			"can_review_sellers":                true,
		},
	})
}

func notificationMessage(kind string, contract *Contract, item *ScheduleItem) string {
	amount := formatRublesDisplay(item.TotalAmount + item.PenaltyAmount - item.PaidAmount)
	if kind == "overdue" {
		return fmt.Sprintf("Просрочка по договору %s: платеж #%d на сумму %s, дней просрочки: %d", contract.Number, item.InstallmentNumber, amount, item.DaysOverdue)
	}
	return fmt.Sprintf("Скоро платеж по договору %s: платеж #%d до %s на сумму %s", contract.Number, item.InstallmentNumber, item.DueDate, amount)
}

type ReconcileReport struct {
	UsersFixed       int `json:"users_fixed"`
	ProductsFixed    int `json:"products_fixed"`
	ContractsFixed   int `json:"contracts_fixed"`
	SchedulesFixed   int `json:"schedules_fixed"`
	PaymentsFixed    int `json:"payments_fixed"`
	OrphansRemoved   int `json:"orphans_removed"`
	SchedulesCreated int `json:"schedules_created"`
}

func (s *Store) reconcileLocked() ReconcileReport {
	s.ensureMaps()
	report := ReconcileReport{}
	now := time.Now().UTC()
userReconcileLoop:
	for _, user := range s.Users {
		if user.Role == "buyer" && strings.HasSuffix(strings.ToLower(user.Email), "@local") {
			for _, contract := range s.Contracts {
				if contract.ClientID == user.ID && strings.Contains(contract.Notes, "Импорт Excel «Расул»") {
					if user.IsTest {
						user.IsTest = false
						report.UsersFixed++
					}
					user.EmailVerified = true
					continue userReconcileLoop
				}
			}
		}
		if strings.HasSuffix(strings.ToLower(user.Email), "@example.com") {
			user.IsTest = true
			user.EmailVerified = true
		} else if user.GoogleID != "" && isValidEmail(user.Email) && user.EmailVerified {
			// keep google oauth users ready
		}
		if user.Role == "" {
			user.Role = "buyer"
			report.UsersFixed++
		}
		if user.CreatedAt.IsZero() {
			user.CreatedAt = now
			report.UsersFixed++
		}
		if user.UpdatedAt.IsZero() {
			user.UpdatedAt = user.CreatedAt
		}
		if user.Role == "buyer" && len(user.Phones) == 0 && strings.TrimSpace(user.Phone) != "" {
			user.Phones = normalizeClientPhones(nil, user.Phone)
			report.UsersFixed++
		}
	}
	for _, merchant := range s.Merchants {
		if merchant.IsTest || isTestEmail(merchant.Email) || isDemoName(merchant.Name) {
			merchant.IsTest = true
		}
		if user := s.Users[merchant.UserID]; user != nil && user.IsTest {
			merchant.IsTest = true
		}
	}
	for _, investor := range s.Investors {
		if investor.IsTest || isTestEmail(investor.Email) || isDemoName(investor.Name) {
			investor.IsTest = true
		}
	}
	for _, product := range s.Products {
		fixed := false
		if product.Currency != defaultCurrency {
			product.Currency = defaultCurrency
			fixed = true
		}
		if product.MinInstallmentPeriod <= 0 {
			product.MinInstallmentPeriod = 1
			fixed = true
		}
		if product.MaxInstallmentPeriod < product.MinInstallmentPeriod {
			product.MaxInstallmentPeriod = product.MinInstallmentPeriod
			fixed = true
		}
		if len(product.InstallmentTerms) == 0 {
			for months := product.MinInstallmentPeriod; months <= product.MaxInstallmentPeriod; months++ {
				product.InstallmentTerms = append(product.InstallmentTerms, ProductTerm{Months: months, MarkupPercent: productMarkupFallback(product)})
			}
			fixed = true
		}
		if product.CreatedAt.IsZero() {
			product.CreatedAt = now
			fixed = true
		}
		if product.UpdatedAt.IsZero() {
			product.UpdatedAt = product.CreatedAt
		}
		if fixed {
			report.ProductsFixed++
		}
	}
	for id, payment := range s.Payments {
		contract := s.Contracts[payment.ContractID]
		schedule := s.Schedules[payment.ScheduleID]
		if contract == nil || schedule == nil {
			delete(s.Payments, id)
			report.OrphansRemoved++
			continue
		}
		fixed := false
		if payment.Currency != defaultCurrency {
			payment.Currency = defaultCurrency
			fixed = true
		}
		if payment.ClientID != contract.ClientID {
			payment.ClientID = contract.ClientID
			fixed = true
		}
		if payment.DueDate == "" {
			payment.DueDate = schedule.DueDate
			fixed = true
		}
		if payment.Status == "" {
			payment.Status = "completed"
			fixed = true
		}
		if fixed {
			report.PaymentsFixed++
		}
	}
	for id, schedule := range s.Schedules {
		if s.Contracts[schedule.ContractID] == nil {
			delete(s.Schedules, id)
			report.OrphansRemoved++
		}
	}
	for _, contract := range s.Contracts {
		report.ContractsFixed += s.reconcileContractLocked(contract, now, &report)
	}
	report.UsersFixed += s.reconcileDuplicateClientsLocked()
	report.UsersFixed += s.reconcileClientScopeLocked()
	report.UsersFixed += s.reconcileGuarantorsFromNotesLocked()
	return report
}

// Объединяет дублей покупателей с одним телефоном (часто после импорта, когда старые записи были is_test).
func (s *Store) reconcileDuplicateClientsLocked() int {
	byPhone := map[string][]*User{}
	for _, client := range s.Users {
		if client.Role != "buyer" {
			continue
		}
		phone := normalizePhone(client.Phone)
		if phone == "" {
			continue
		}
		byPhone[phone] = append(byPhone[phone], client)
	}
	fixed := 0
	for _, group := range byPhone {
		if len(group) < 2 {
			continue
		}
		canonical := group[0]
		for _, candidate := range group {
			for _, contract := range s.Contracts {
				if contract.ClientID == candidate.ID {
					canonical = candidate
					break
				}
			}
		}
		if canonical.IsTest {
			canonical.IsTest = false
			fixed++
		}
		for _, duplicate := range group {
			if duplicate.ID == canonical.ID {
				continue
			}
			for _, contract := range s.Contracts {
				if contract.ClientID == duplicate.ID {
					contract.ClientID = canonical.ID
					fixed++
				}
			}
			for _, payment := range s.Payments {
				if payment.ClientID == duplicate.ID {
					payment.ClientID = canonical.ID
					fixed++
				}
			}
			delete(s.Users, duplicate.ID)
			fixed++
		}
	}
	return fixed
}

func (s *Store) reconcileContractLocked(contract *Contract, now time.Time, report *ReconcileReport) int {
	fixed := 0
	product := s.Products[contract.ProductID]
	rasulImport := strings.Contains(contract.Notes, "Импорт Excel «Расул»")
	if product == nil {
		product = &Product{
			ID:                   contract.ProductID,
			Name:                 "Товар из договора " + contract.Number,
			Price:                contract.TotalAmount + contract.DownPayment,
			Currency:             defaultCurrency,
			MinInstallmentPeriod: contract.TermMonths,
			MaxInstallmentPeriod: contract.TermMonths,
			InstallmentTerms:     []ProductTerm{{Months: contract.TermMonths, MarkupPercent: contract.InterestRate}},
			InstallmentAvailable: true,
			Active:               true,
			CreatedAt:            now,
			UpdatedAt:            now,
		}
		s.Products[product.ID] = product
		report.ProductsFixed++
		fixed++
	}
	if contract.ClientID == "" || s.Users[contract.ClientID] == nil {
		client := &User{ID: newID(), Email: "client-" + randomHex(6) + "@local", Role: "buyer", FirstName: "Клиент", LastName: contract.Number, IsTest: true, CreatedAt: now, UpdatedAt: now}
		s.Users[client.ID] = client
		contract.ClientID = client.ID
		report.UsersFixed++
		fixed++
	}
	if contract.Currency != defaultCurrency {
		contract.Currency = defaultCurrency
		fixed++
	}
	if contract.MerchantID == "" {
		contract.MerchantID = product.MerchantID
		fixed++
	}
	if contract.TermMonths <= 0 {
		contract.TermMonths = product.MinInstallmentPeriod
		fixed++
	}
	if rasulImport {
		fixed += s.reconcileRasulContractLocked(contract, product)
	} else {
		terms, err := calculateTerms(product, contract.TermMonths, contract.DownPayment, contract.InterestRate, false)
		if err == nil && terms.TotalAmount > 0 {
			if contract.TotalAmount != terms.TotalAmount {
				contract.TotalAmount = terms.TotalAmount
				fixed++
			}
			if contract.MonthlyPayment != terms.MonthlyPayment {
				contract.MonthlyPayment = terms.MonthlyPayment
				fixed++
			}
			if contract.Commission != terms.Commission {
				contract.Commission = terms.Commission
				fixed++
			}
		}
	}
	start, err := parseDateOrToday(contract.StartDate)
	if err != nil {
		start = now
		contract.StartDate = start.Format("2006-01-02")
		fixed++
	}
	if contract.EndDate == "" {
		contract.EndDate = start.AddDate(0, contract.TermMonths, 0).Format("2006-01-02")
		fixed++
	}
	items := s.scheduleByContractLocked(contract.ID)
	if len(items) != contract.TermMonths {
		for _, item := range items {
			delete(s.Schedules, item.ID)
		}
		for _, item := range buildSchedule(contract, start) {
			s.Schedules[item.ID] = item
			report.SchedulesCreated++
		}
		fixed++
	}
	if rasulImport && contract.MonthlyPayment > 0 {
		items = s.scheduleByContractLocked(contract.ID)
		if len(items) == contract.TermMonths {
			adjustScheduleMonthly(items, contract.TotalAmount, contract.MonthlyPayment)
		}
	}
	for _, item := range s.scheduleByContractLocked(contract.ID) {
		if item.Currency != defaultCurrency {
			item.Currency = defaultCurrency
			report.SchedulesFixed++
		}
		reconcileScheduleStatus(item, now)
	}
	totalPaid := Money(0)
	for _, item := range s.scheduleByContractLocked(contract.ID) {
		totalPaid += minMoney(item.PaidAmount, item.TotalAmount)
	}
	if totalPaid > contract.TotalAmount {
		totalPaid = contract.TotalAmount
	}
	if contract.TotalPaid != totalPaid {
		contract.TotalPaid = totalPaid
		fixed++
	}
	remaining := contract.TotalAmount - contract.TotalPaid
	if remaining < 0 {
		remaining = 0
	}
	if contract.Remaining != remaining {
		contract.Remaining = remaining
		fixed++
	}
	if contract.Status != "cancelled" {
		status := "active"
		if remaining == 0 {
			status = "completed"
		} else if hasOverdueSchedule(s.scheduleByContractLocked(contract.ID)) {
			status = "overdue"
		}
		if contract.Status != status {
			contract.Status = status
			fixed++
		}
	}
	if contract.CreatedAt.IsZero() {
		contract.CreatedAt = now
		fixed++
	}
	if fixed > 0 {
		contract.UpdatedAt = now
	}
	return fixed
}

func reconcileScheduleStatus(item *ScheduleItem, now time.Time) {
	if item.PaidAmount >= item.TotalAmount+item.PenaltyAmount {
		item.Status = "paid"
		return
	}
	if item.PaidAmount > 0 {
		item.Status = "partial"
		return
	}
	due, err := time.Parse("2006-01-02", item.DueDate)
	if err == nil && due.Before(now) {
		item.DaysOverdue = int(now.Sub(due).Hours() / 24)
		item.PenaltyAmount = Money(math.Round(float64(item.TotalAmount) * 0.001 * float64(item.DaysOverdue)))
		item.Status = "overdue"
		return
	}
	item.Status = "pending"
}

func hasOverdueSchedule(items []*ScheduleItem) bool {
	for _, item := range items {
		if item.Status == "overdue" {
			return true
		}
	}
	return false
}

func productMarkupFallback(product *Product) float64 {
	if product.Price <= 0 {
		return 0
	}
	return 0
}

func writeSheet(file *excelize.File, sheet string, headers []string, rows [][]any) {
	if index, _ := file.GetSheetIndex(sheet); index == -1 {
		_, _ = file.NewSheet(sheet)
	}
	for i, header := range headers {
		cell, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = file.SetCellValue(sheet, cell, header)
	}
	for r, row := range rows {
		for c, value := range row {
			cell, _ := excelize.CoordinatesToCellName(c+1, r+2)
			_ = file.SetCellValue(sheet, cell, value)
		}
	}
}

func usersRows(items map[string]*User) [][]any {
	rows := [][]any{}
	for _, u := range items {
		rows = append(rows, []any{u.ID, u.Email, u.FirstName, u.LastName, u.Phone, u.Passport, u.PassportIssuedBy, u.PassportIssueDate, u.RegistrationAddress, u.Address, u.BirthDate, u.Role})
	}
	return rows
}

func merchantsRows(items map[string]*Merchant) [][]any {
	rows := [][]any{}
	for _, m := range items {
		rows = append(rows, []any{m.ID, m.UserID, m.Code, m.Name, m.Email, m.Phone, m.Description, m.Active})
	}
	return rows
}

func investorsRows(items map[string]*Investor) [][]any {
	rows := [][]any{}
	for _, i := range items {
		rows = append(rows, []any{i.ID, i.Name, i.Email, i.Phone, i.Balance})
	}
	return rows
}

func productsRows(items map[string]*Product) [][]any {
	rows := [][]any{}
	for _, p := range items {
		terms := []string{}
		for _, term := range p.InstallmentTerms {
			terms = append(terms, fmt.Sprintf("%d:%g", term.Months, term.MarkupPercent))
		}
		rows = append(rows, []any{p.ID, p.MerchantID, p.Name, p.Description, p.Price, p.Currency, p.MinInstallmentPeriod, p.MaxInstallmentPeriod, p.MinDownPayment, strings.Join(terms, "\n")})
	}
	return rows
}

func contractsRows(items map[string]*Contract) [][]any {
	rows := [][]any{}
	for _, c := range items {
		rows = append(rows, []any{c.ID, c.Number, c.ClientID, c.MerchantID, c.ProductID, c.InvestorID, c.TotalAmount, c.Currency, c.TermMonths, c.MonthlyPayment, c.DownPayment, c.InterestRate, c.Commission, c.Status, c.StartDate, c.EndDate, c.TotalPaid, c.Remaining, c.Notes})
	}
	return rows
}

func schedulesRows(items map[string]*ScheduleItem) [][]any {
	rows := [][]any{}
	for _, s := range items {
		paidDate := ""
		if s.PaidDate != nil {
			paidDate = *s.PaidDate
		}
		rows = append(rows, []any{s.ID, s.ContractID, s.InstallmentNumber, s.PrincipalAmount, s.InterestAmount, s.TotalAmount, s.Currency, s.DueDate, paidDate, s.Status, s.PaidAmount, s.PenaltyAmount, s.DaysOverdue})
	}
	return rows
}

func paymentsRows(items map[string]*Payment) [][]any {
	rows := [][]any{}
	for _, p := range items {
		paidDate := ""
		if p.PaidDate != nil {
			paidDate = p.PaidDate.Format(time.RFC3339)
		}
		rows = append(rows, []any{p.ID, p.Number, p.ContractID, p.ClientID, p.ScheduleID, p.Amount, p.Currency, p.Method, p.Status, p.DueDate, paidDate, p.InvestorIncome, p.InstallmentIncome, p.PrincipalPaid, p.PenaltyPaid, p.Notes})
	}
	return rows
}

func calculateTerms(product *Product, termMonths int, downPayment Money, interestRate float64, contractOverride bool) (struct {
	Principal      Money `json:"principal"`
	Commission     Money `json:"commission"`
	TotalAmount    Money `json:"total_amount"`
	MonthlyPayment Money `json:"monthly_payment"`
}, error) {
	var result struct {
		Principal      Money `json:"principal"`
		Commission     Money `json:"commission"`
		TotalAmount    Money `json:"total_amount"`
		MonthlyPayment Money `json:"monthly_payment"`
	}
	if termMonths < product.MinInstallmentPeriod || termMonths > product.MaxInstallmentPeriod {
		return result, fmt.Errorf("term_months must be between %d and %d", product.MinInstallmentPeriod, product.MaxInstallmentPeriod)
	}
	if !contractOverride {
		if _, ok := markupForTerm(product, termMonths); !ok && len(product.InstallmentTerms) > 0 {
			return result, errors.New("term_months is not available for this product")
		}
	}
	if downPayment < product.MinDownPayment {
		return result, errors.New("down_payment is below product minimum")
	}
	if downPayment >= product.Price {
		return result, errors.New("down_payment must be less than product price")
	}
	if interestRate < 0 {
		return result, errors.New("interest_rate cannot be negative")
	}
	// Цена в каталоге / кол. 57 уже включает наценку к себестоимости — не начисляем % повторно.
	if product.Cost > 0 && product.Price > product.Cost {
		amounts := rasulDeriveDealAmounts(product.Cost, product.Price, downPayment, termMonths)
		result.Principal = amounts.Principal
		result.Commission = amounts.Commission
		result.TotalAmount = amounts.TotalInstallment
		result.MonthlyPayment = divideMoney(amounts.TotalInstallment, termMonths, 1)
		return result, nil
	}
	principal := product.Price - downPayment
	commission := Money(math.Round(float64(principal) * interestRate / 100))
	total := principal + commission
	result.Principal = principal
	result.Commission = commission
	result.TotalAmount = total
	result.MonthlyPayment = divideMoney(total, termMonths, 1)
	return result, nil
}

func validateTerms(terms []ProductTerm, minMonths int, maxMonths int) error {
	seen := map[int]bool{}
	for _, term := range terms {
		if term.Months < minMonths || term.Months > maxMonths {
			return fmt.Errorf("term %d must be between %d and %d months", term.Months, minMonths, maxMonths)
		}
		if term.MarkupPercent < 0 {
			return errors.New("markup_percent cannot be negative")
		}
		if seen[term.Months] {
			return fmt.Errorf("duplicate term %d months", term.Months)
		}
		seen[term.Months] = true
	}
	return nil
}

func markupForTerm(product *Product, months int) (float64, bool) {
	for _, term := range product.InstallmentTerms {
		if term.Months == months {
			return term.MarkupPercent, true
		}
	}
	return 0, false
}

func missingClientFields(input ClientInput) []string {
	checks := map[string]string{
		"first_name": input.FirstName,
		"last_name":  input.LastName,
		"phone":      input.Phone,
		"passport":   input.Passport,
		"address":    firstNonEmpty(input.Address, input.RegistrationAddress),
	}
	missing := make([]string, 0)
	for field, value := range checks {
		if strings.TrimSpace(value) == "" {
			missing = append(missing, field)
		}
	}
	sort.Strings(missing)
	return missing
}

// missingPassportExtractFields lists fields expected from passport OCR (phone is not on a passport).
func missingPassportExtractFields(input ClientInput) []string {
	checks := map[string]string{
		"first_name": input.FirstName,
		"last_name":  input.LastName,
		"passport":   input.Passport,
		"address":    firstNonEmpty(input.Address, input.RegistrationAddress),
	}
	missing := make([]string, 0)
	for field, value := range checks {
		if strings.TrimSpace(value) == "" {
			missing = append(missing, field)
		}
	}
	sort.Strings(missing)
	return missing
}

func passportExtractHints(input ClientInput, hasRegistrationPage bool) []string {
	hints := make([]string, 0)
	if !hasRegistrationPage && strings.TrimSpace(firstNonEmpty(input.Address, input.RegistrationAddress)) == "" {
		hints = append(hints, "Для адреса загрузите отдельное фото страницы с пропиской.")
	}
	return hints
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func (s *Store) importClients(file *excelize.File) int {
	rows := sheetRows(file, "Clients")
	count := 0
	for _, row := range rows {
		client, err := s.findOrCreateClientLocked(ClientInput{
			Email:               row["email"],
			FirstName:           row["first_name"],
			LastName:            row["last_name"],
			Phone:               row["phone"],
			Passport:            row["passport"],
			PassportIssuedBy:    row["passport_issued_by"],
			PassportIssueDate:   row["passport_issue_date"],
			RegistrationAddress: row["registration_address"],
			Address:             row["address"],
			BirthDate:           row["birth_date"],
		}, nil)
		if err == nil && client != nil {
			count++
		}
	}
	return count
}

func (s *Store) importInvestors(file *excelize.File) int {
	rows := sheetRows(file, "Investors")
	count := 0
	for _, row := range rows {
		name := strings.TrimSpace(row["name"])
		if name == "" {
			continue
		}
		now := time.Now().UTC()
		id := firstNonEmpty(row["id"], newID())
		s.Investors[id] = &Investor{ID: id, Name: name, Email: row["email"], Phone: row["phone"], Balance: parseMoney(row["balance"]), IsTest: isTestEmail(row["email"]) || isDemoName(name), CreatedAt: now, UpdatedAt: now}
		count++
	}
	return count
}

func (s *Store) importMerchants(file *excelize.File) int {
	rows := sheetRows(file, "Merchants")
	count := 0
	for _, row := range rows {
		name := strings.TrimSpace(row["name"])
		if name == "" {
			continue
		}
		now := time.Now().UTC()
		id := firstNonEmpty(row["id"], newID())
		s.Merchants[id] = &Merchant{ID: id, UserID: row["user_id"], Code: firstNonEmpty(row["code"], "M-"+randomHex(4)), Name: name, Email: row["email"], Phone: row["phone"], Description: row["description"], Active: true, IsTest: isTestEmail(row["email"]) || isDemoName(name), CreatedAt: now, UpdatedAt: now}
		count++
	}
	return count
}

func (s *Store) importProducts(file *excelize.File) int {
	rows := sheetRows(file, "Products")
	count := 0
	for _, row := range rows {
		name := strings.TrimSpace(row["name"])
		if name == "" {
			continue
		}
		minMonths := parseInt(row["min_installment_period"])
		maxMonths := parseInt(row["max_installment_period"])
		if minMonths == 0 {
			minMonths = 3
		}
		if maxMonths == 0 {
			maxMonths = minMonths
		}
		now := time.Now().UTC()
		id := firstNonEmpty(row["id"], newID())
		s.Products[id] = &Product{ID: id, MerchantID: row["merchant_id"], Name: name, Description: row["description"], Price: parseMoney(row["price"]), Currency: firstNonEmpty(row["currency"], defaultCurrency), MinInstallmentPeriod: minMonths, MaxInstallmentPeriod: maxMonths, MinDownPayment: parseMoney(row["min_down_payment"]), InstallmentTerms: parseProductTerms(row["installment_terms"]), InstallmentAvailable: true, Active: true, CreatedAt: now, UpdatedAt: now}
		count++
	}
	return count
}

func (s *Store) importContracts(file *excelize.File) int {
	rows := sheetRows(file, "Contracts")
	count := 0
	for _, row := range rows {
		product := s.Products[row["product_id"]]
		client := s.Users[row["client_id"]]
		if product == nil || client == nil {
			continue
		}
		termMonths := parseInt(row["term_months"])
		if termMonths == 0 {
			termMonths = product.MinInstallmentPeriod
		}
		downPayment := parseMoney(row["down_payment"])
		rate := parseFloat(row["interest_rate"])
		terms, err := calculateTerms(product, termMonths, downPayment, rate, false)
		if err != nil {
			continue
		}
		start, _ := parseDateOrToday(row["start_date"])
		now := time.Now().UTC()
		contract := &Contract{ID: firstNonEmpty(row["id"], newID()), Number: firstNonEmpty(row["number"], "C-"+now.Format("20060102")+"-"+strings.ToUpper(randomHex(3))), ClientID: client.ID, MerchantID: product.MerchantID, ProductID: product.ID, InvestorID: row["investor_id"], TotalAmount: terms.TotalAmount, Currency: product.Currency, TermMonths: termMonths, MonthlyPayment: terms.MonthlyPayment, DownPayment: downPayment, InterestRate: rate, Commission: terms.Commission, Status: firstNonEmpty(row["status"], "active"), StartDate: start.Format("2006-01-02"), EndDate: start.AddDate(0, termMonths, 0).Format("2006-01-02"), Remaining: terms.TotalAmount, Notes: row["notes"], CreatedAt: now, UpdatedAt: now}
		s.Contracts[contract.ID] = contract
		for _, item := range buildSchedule(contract, start) {
			s.Schedules[item.ID] = item
		}
		count++
	}
	return count
}

func sheetRows(file *excelize.File, sheet string) []map[string]string {
	raw, err := file.GetRows(sheet)
	if err != nil || len(raw) < 2 {
		return nil
	}
	headers := raw[0]
	rows := make([]map[string]string, 0, len(raw)-1)
	for _, values := range raw[1:] {
		row := map[string]string{}
		for i, header := range headers {
			if i < len(values) {
				row[strings.ToLower(strings.TrimSpace(header))] = strings.TrimSpace(values[i])
			}
		}
		rows = append(rows, row)
	}
	return rows
}

func parseProductTerms(value string) []ProductTerm {
	terms := []ProductTerm{}
	for _, part := range regexp.MustCompile(`[\n,;]+`).Split(value, -1) {
		pair := strings.Split(strings.TrimSpace(part), ":")
		if len(pair) != 2 {
			continue
		}
		terms = append(terms, ProductTerm{Months: parseInt(pair[0]), MarkupPercent: parseFloat(pair[1])})
	}
	return terms
}

func parseMoney(value string) Money {
	value = strings.ReplaceAll(strings.TrimSpace(value), ",", ".")
	parsed, _ := strconv.ParseFloat(value, 64)
	return Money(math.Round(parsed * 100))
}

func parseInt(value string) int {
	parsed, _ := strconv.Atoi(strings.TrimSpace(value))
	return parsed
}

func parseFloat(value string) float64 {
	value = strings.ReplaceAll(strings.TrimSpace(value), ",", ".")
	parsed, _ := strconv.ParseFloat(value, 64)
	return parsed
}

func (s *Store) findOrCreateClientLocked(input ClientInput, viewer *User) (*User, error) {
	client, _, err := s.findOrCreateClientForSellerLocked(input, viewer)
	return client, err
}

func applyClientInput(client *User, input ClientInput) {
	applyClientInputImmediate(client, input)
	if phones := normalizeClientPhones(input.Phones, input.Phone); len(phones) > 0 {
		client.Phones = phones
		client.Phone = phones[0]
	} else if strings.TrimSpace(input.Phone) != "" {
		client.Phone = normalizePhone(input.Phone)
		client.Phones = []string{client.Phone}
	}
	client.Passport = strings.TrimSpace(input.Passport)
	client.PassportIssuedBy = strings.TrimSpace(input.PassportIssuedBy)
	client.PassportIssueDate = strings.TrimSpace(input.PassportIssueDate)
	client.RegistrationAddress = strings.TrimSpace(input.RegistrationAddress)
	client.UpdatedAt = time.Now().UTC()
}

func buildSchedule(contract *Contract, start time.Time) []*ScheduleItem {
	items := make([]*ScheduleItem, 0, contract.TermMonths)
	principal := contract.TotalAmount - contract.Commission
	for i := 1; i <= contract.TermMonths; i++ {
		principalPart := divideMoney(principal, contract.TermMonths, i)
		interestPart := divideMoney(contract.Commission, contract.TermMonths, i)
		total := principalPart + interestPart
		items = append(items, &ScheduleItem{
			ID:                newID(),
			ContractID:        contract.ID,
			InstallmentNumber: i,
			PrincipalAmount:   principalPart,
			InterestAmount:    interestPart,
			TotalAmount:       total,
			Currency:          contract.Currency,
			DueDate:           start.AddDate(0, i, 0).Format("2006-01-02"),
			Status:            "pending",
		})
	}
	return items
}

func divideMoney(total Money, parts int, index int) Money {
	base := total / Money(parts)
	remainder := int(total % Money(parts))
	if index <= remainder {
		return base + 1
	}
	return base
}

type paymentSummary struct {
	PrincipalPaid     Money
	InterestPaid      Money
	InvestorIncome    Money
	InstallmentIncome Money
	PenaltyPaid       Money
}

func (s *Store) applyPaymentLocked(contract *Contract, scheduleID string, amount Money, mode string, paidAt time.Time) (paymentSummary, error) {
	if mode != "next_month" && mode != "reduce_term" {
		return paymentSummary{}, errors.New("overpayment_mode must be next_month or reduce_term")
	}
	items := s.scheduleByContractLocked(contract.ID)
	startIndex := -1
	var totalDue Money
	for i, item := range items {
		if item.ID == scheduleID {
			startIndex = i
		}
		if item.Status != "paid" {
			totalDue += item.TotalAmount + item.PenaltyAmount - item.PaidAmount
		}
	}
	if startIndex == -1 {
		return paymentSummary{}, errors.New("schedule_id not found")
	}
	if amount > totalDue {
		return paymentSummary{}, errors.New("amount is above remaining debt")
	}

	summary := paymentSummary{}
	earned := s.investorInterestEarnedOnContractLocked(contract.ID)
	remaining := amount
	paidDate := paidAt.Format("2006-01-02")
	for i := startIndex; i < len(items) && remaining > 0; i++ {
		item := items[i]
		if item.Status == "paid" {
			continue
		}
		itemDue := item.TotalAmount + item.PenaltyAmount - item.PaidAmount
		if itemDue <= 0 {
			continue
		}
		apply := itemDue
		if remaining < apply {
			apply = remaining
		}

		penaltyDue := item.PenaltyAmount
		if item.PaidAmount > item.TotalAmount {
			penaltyDue = item.TotalAmount + item.PenaltyAmount - item.PaidAmount
		}
		if penaltyDue < 0 {
			penaltyDue = 0
		}
		penaltyPaid := minMoney(apply, penaltyDue)
		summary.PenaltyPaid += penaltyPaid
		regularPaid := apply - penaltyPaid
		if regularPaid > 0 {
			principalDue := item.PrincipalAmount
			interestDue := item.InterestAmount
			alreadyRegular := minMoney(item.PaidAmount, item.TotalAmount)
			if alreadyRegular > 0 {
				principalPaidBefore := minMoney(alreadyRegular, principalDue)
				principalDue -= principalPaidBefore
				interestDue -= alreadyRegular - principalPaidBefore
				if interestDue < 0 {
					interestDue = 0
				}
			}
			principalPaid := minMoney(regularPaid, principalDue)
			interestPaid := regularPaid - principalPaid
			summary.PrincipalPaid += principalPaid
			summary.InterestPaid += interestPaid
			investorIncome := investorIncomeFromInterestPaid(contract, interestPaid, earned)
			summary.InvestorIncome += investorIncome
			summary.InstallmentIncome += interestPaid - investorIncome
		}

		item.PaidAmount += apply
		item.PaidDate = &paidDate
		if item.PaidAmount >= item.TotalAmount+item.PenaltyAmount {
			item.Status = "paid"
			if mode == "reduce_term" && i > startIndex {
				item.IsEarlyPayment = true
			}
		} else {
			item.Status = "partial"
		}
		remaining -= apply
	}
	s.creditContractInvestorsLocked(contract, summary, paidAt)
	return summary, nil
}

func minMoney(a, b Money) Money {
	if a < b {
		return a
	}
	return b
}

func (s *Store) clientDebtLocked(clientID string) Money {
	var total Money
	for _, contract := range s.Contracts {
		if contract.ClientID == clientID && (contract.Status == "active" || contract.Status == "overdue") {
			total += contract.Remaining
		}
	}
	return total
}

func (s *Store) scheduleByContractLocked(contractID string) []*ScheduleItem {
	items := make([]*ScheduleItem, 0)
	for _, item := range s.Schedules {
		if item.ContractID == contractID {
			items = append(items, item)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].InstallmentNumber < items[j].InstallmentNumber })
	return items
}


func loadStore(path string) (*Store, error) {
	store := &Store{
		path:              path,
		Users:             map[string]*User{},
		Merchants:         map[string]*Merchant{},
		Investors:         map[string]*Investor{},
		Products:          map[string]*Product{},
		Contracts:         map[string]*Contract{},
		Schedules:         map[string]*ScheduleItem{},
		Payments:          map[string]*Payment{},
		PassportDocuments: map[string]*PassportDocument{},
	}
	if databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL")); databaseURL != "" {
		if err := store.loadFromPostgres(databaseURL); err != nil {
			return nil, err
		}
		migrateAllContractInvestors(store)
		ensureStoreMaps(store)
		store.syncInvestorEarnedBalancesLocked()
		sanitizePassportDocuments(store.PassportDocuments)
		return store, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return store, nil
		}
		return nil, err
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return store, nil
	}
	if err := json.Unmarshal(data, store); err != nil {
		return nil, err
	}
	store.path = path
	if store.Users == nil {
		store.Users = map[string]*User{}
	}
	if store.Merchants == nil {
		store.Merchants = map[string]*Merchant{}
	}
	if store.Investors == nil {
		store.Investors = map[string]*Investor{}
	}
	if store.Products == nil {
		store.Products = map[string]*Product{}
	}
	if store.Contracts == nil {
		store.Contracts = map[string]*Contract{}
	}
	if store.Schedules == nil {
		store.Schedules = map[string]*ScheduleItem{}
	}
	if store.Payments == nil {
		store.Payments = map[string]*Payment{}
	}
	if store.PassportDocuments == nil {
		store.PassportDocuments = map[string]*PassportDocument{}
	}
	sanitizePassportDocuments(store.PassportDocuments)
	if store.ClientReviews == nil {
		store.ClientReviews = map[string]*ClientReview{}
	}
	if store.ClientDataChanges == nil {
		store.ClientDataChanges = map[string]*ClientDataChange{}
	}
	if store.Guarantors == nil {
		store.Guarantors = map[string]*Guarantor{}
	}
	if store.AuthCodes == nil {
		store.AuthCodes = map[string]*AuthCode{}
	}
	if store.CheckoutPayments == nil {
		store.CheckoutPayments = map[string]*CheckoutPayment{}
	}
	migrateAllContractInvestors(store)
	ensureStoreMaps(store)
	store.syncInvestorEarnedBalancesLocked()
	return store, nil
}

func ensureStoreMaps(store *Store) {
	if store.InvestorPayouts == nil {
		store.InvestorPayouts = map[string]*InvestorPayout{}
	}
	if store.MerchantMembers == nil {
		store.MerchantMembers = map[string]*MerchantMember{}
	}
	if store.IdempotencyRecords == nil {
		store.IdempotencyRecords = map[string]*IdempotencyRecord{}
	}
	if store.MobileDeviceTokens == nil {
		store.MobileDeviceTokens = map[string]*MobileDeviceToken{}
	}
}

func (s *Store) saveLocked() error {
	if s.useDB {
		return s.savePostgresLocked()
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}

func (s *Store) loadFromPostgres(databaseURL string) error {
	db, err := sql.Open("postgres", databaseURL)
	if err != nil {
		return err
	}
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return err
	}
	if _, err := db.Exec(`
		CREATE TABLE IF NOT EXISTS app_state (
			id TEXT PRIMARY KEY,
			data JSONB NOT NULL,
			updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
	`); err != nil {
		_ = db.Close()
		return err
	}
	s.db = db
	s.useDB = true
	if err := s.ensureEntityIndexSchema(); err != nil {
		log.Printf("entity index schema on load: %v", err)
	}
	if err := s.ensureEntityRowSchema(); err != nil {
		log.Printf("entity row schema on load: %v", err)
	}
	if err := s.ensureSupportReportSchema(); err != nil {
		log.Printf("support report schema on load: %v", err)
	}
	if err := s.ensurePostgresRLSPolicies(); err != nil {
		log.Printf("postgres RLS on load: %v", err)
	}

	var raw []byte
	err = db.QueryRow(`SELECT data FROM app_state WHERE id = 'default'`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return s.savePostgresLocked()
	}
	if err != nil {
		return err
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, s); err != nil {
		return err
	}
	s.db = db
	s.useDB = true
	s.ensureMaps()
	return nil
}

func (s *Store) savePostgresBytes(data []byte) error {
	if s.db == nil {
		return sql.ErrConnDone
	}
	_, err := s.db.Exec(`
		INSERT INTO app_state (id, data, updated_at)
		VALUES ('default', $1, NOW())
		ON CONFLICT (id)
		DO UPDATE SET data = EXCLUDED.data, updated_at = NOW()
	`, data)
	return err
}

func (s *Store) afterPostgresSaveIndexLocked() {
	if !entityTablesEnabled() && !entityRowTablesEnabled() {
		return
	}
	if entityIndexSyncEager() {
		if entityTablesEnabled() {
			s.syncEntityIndexTablesLocked()
		}
		if entityRowTablesEnabled() {
			s.syncEntityRowTablesLocked()
		}
		s.indexStale = false
		return
	}
	s.indexStale = true
}

func (s *Store) savePostgresLocked() error {
	data, err := json.Marshal(s)
	if err != nil {
		return err
	}
	if err := s.savePostgresBytes(data); err != nil {
		return err
	}
	s.afterPostgresSaveIndexLocked()
	return nil
}

func (s *Store) ensureMaps() {
	if s.Users == nil {
		s.Users = map[string]*User{}
	}
	if s.Merchants == nil {
		s.Merchants = map[string]*Merchant{}
	}
	if s.Investors == nil {
		s.Investors = map[string]*Investor{}
	}
	if s.Products == nil {
		s.Products = map[string]*Product{}
	}
	if s.Contracts == nil {
		s.Contracts = map[string]*Contract{}
	}
	if s.Schedules == nil {
		s.Schedules = map[string]*ScheduleItem{}
	}
	if s.Payments == nil {
		s.Payments = map[string]*Payment{}
	}
	if s.PassportDocuments == nil {
		s.PassportDocuments = map[string]*PassportDocument{}
	}
	if s.ClientReviews == nil {
		s.ClientReviews = map[string]*ClientReview{}
	}
	if s.ClientDataChanges == nil {
		s.ClientDataChanges = map[string]*ClientDataChange{}
	}
	s.ensureClientScopeMaps()
	s.ensurePortalMaps()
	s.ensureGuarantorMaps()
	if s.AuthCodes == nil {
		s.AuthCodes = map[string]*AuthCode{}
	}
	if s.CheckoutPayments == nil {
		s.CheckoutPayments = map[string]*CheckoutPayment{}
	}
	if s.InvestorPayouts == nil {
		s.InvestorPayouts = map[string]*InvestorPayout{}
	}
	if s.CashEntries == nil {
		s.CashEntries = map[string]*CashEntry{}
	}
	if s.CashSettings == nil {
		s.CashSettings = map[string]*CashSettings{}
	}
	if s.CardEntries == nil {
		s.CardEntries = map[string]*CardEntry{}
	}
	if s.SupportReports == nil {
		s.SupportReports = map[string]*SupportReport{}
	}
	if s.ClientReminderLogs == nil {
		s.ClientReminderLogs = map[string]*ClientReminderLog{}
	}
	if s.EntityAuditLogs == nil {
		s.EntityAuditLogs = map[string]*EntityAuditEntry{}
	}
	if s.Dashboards == nil {
		s.Dashboards = map[string]*Dashboard{}
	}
}

func isAdmin(user *User) bool {
	return user != nil && user.Role == "admin"
}

func isTestEmail(email string) bool {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return false
	}
	if strings.HasSuffix(email, "@example.com") {
		return true
	}
	if strings.HasSuffix(email, "@local") {
		return true
	}
	if strings.HasSuffix(email, "@demo.ru") {
		return true
	}
	return strings.HasPrefix(email, "client-") && strings.Contains(email, "@local")
}

func isDemoName(name string) bool {
	lower := strings.ToLower(strings.TrimSpace(name))
	return strings.Contains(lower, "demo") || strings.Contains(lower, "test store") || strings.Contains(lower, "investor one")
}

func (s *Store) isTestUserLocked(user *User) bool {
	if user == nil {
		return false
	}
	if user.IsTest {
		return true
	}
	// Импорт и боевые клиенты с client-*@local: видимость по полю IsTest, не по шаблону email.
	if strings.HasSuffix(strings.ToLower(strings.TrimSpace(user.Email)), "@local") {
		return false
	}
	return isTestEmail(user.Email)
}

func (s *Store) isTestMerchantLocked(merchant *Merchant) bool {
	if merchant == nil {
		return true
	}
	if merchant.IsTest {
		return true
	}
	if isTestEmail(merchant.Email) || isDemoName(merchant.Name) {
		return true
	}
	if user := s.Users[merchant.UserID]; user != nil && s.isTestUserLocked(user) {
		return true
	}
	return false
}

func (s *Store) isTestInvestorLocked(investor *Investor) bool {
	if investor == nil {
		return true
	}
	if investor.IsTest {
		return true
	}
	return isTestEmail(investor.Email) || isDemoName(investor.Name)
}

func (s *Store) visibleForViewerLocked(viewer *User, isTestEntity bool) bool {
	// Тестовые сущности видны только тестовым пользователям — даже администратор
	// не видит тестовые данные, если его собственный аккаунт не тестовый.
	if s.isTestUserLocked(viewer) {
		return isTestEntity
	}
	return !isTestEntity
}

func (s *Store) visibleClientLocked(viewer *User, client *User) bool {
	if client == nil || client.Role != "buyer" {
		return false
	}
	return s.visibleForViewerLocked(viewer, s.isTestUserLocked(client))
}

func (s *Store) visibleMerchantLocked(viewer *User, merchant *Merchant) bool {
	return s.visibleForViewerLocked(viewer, s.isTestMerchantLocked(merchant))
}

func (s *Store) visibleInvestorLocked(viewer *User, investor *Investor) bool {
	return s.visibleForViewerLocked(viewer, s.isTestInvestorLocked(investor))
}

func (s *Store) visibleContractLocked(viewer *User, contract *Contract) bool {
	if contract == nil {
		return false
	}
	merchant := s.Merchants[contract.MerchantID]
	client := s.Users[contract.ClientID]
	return s.visibleMerchantLocked(viewer, merchant) && s.visibleClientLocked(viewer, client)
}

func (s *Store) merchantForUserLocked(userID string) *Merchant {
	for _, merchant := range s.Merchants {
		if merchant.UserID == userID {
			return merchant
		}
	}
	return nil
}

func (s *Store) userOwnsMerchantLocked(user *User, merchantID string) bool {
	return s.userCanAccessMerchantLocked(user, merchantID)
}

func (s *Store) investorAccessibleLocked(user *User, investor *Investor) bool {
	if investor == nil || !s.visibleInvestorLocked(user, investor) {
		return false
	}
	if isAdmin(user) {
		return true
	}
	if investor.MerchantID == "" {
		return false
	}
	return s.userOwnsMerchantLocked(user, investor.MerchantID)
}

func (s *Store) reviewsForClientLocked(viewer *User, clientID string) []*ClientReview {
	reviews := make([]*ClientReview, 0)
	for _, review := range s.ClientReviews {
		if review.ClientID != clientID {
			continue
		}
		merchant := s.Merchants[review.MerchantID]
		client := s.Users[review.ClientID]
		if !s.visibleMerchantLocked(viewer, merchant) || !s.visibleClientLocked(viewer, client) {
			continue
		}
		reviews = append(reviews, review)
	}
	sort.Slice(reviews, func(i, j int) bool { return reviews[i].CreatedAt.After(reviews[j].CreatedAt) })
	return reviews
}

func (s *Store) sellerClientIDsLocked(user *User) map[string]bool {
	ids := map[string]bool{}
	for _, contract := range s.Contracts {
		if !s.userOwnsMerchantLocked(user, contract.MerchantID) || contract.ClientID == "" {
			continue
		}
		client := s.Users[contract.ClientID]
		if !s.visibleClientLocked(user, client) {
			continue
		}
		ids[contract.ClientID] = true
	}
	return ids
}

func (s *Store) sellerHasClientLocked(user *User, clientID string) bool {
	return s.sellerClientIDsLocked(user)[clientID]
}

func clientMatchesQuery(client *User, query string) bool {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return false
	}
	parts := []string{
		client.FirstName,
		client.LastName,
		client.Phone,
		strings.Join(client.Phones, " "),
		client.Passport,
		client.Email,
		client.Address,
		client.RegistrationAddress,
	}
	haystack := strings.ToLower(strings.Join(parts, " "))
	return strings.Contains(haystack, query)
}

func (a *App) requireUser(r *http.Request) (*User, error) {
	token := sessionTokenFromRequest(r)
	if header := r.Header.Get("Authorization"); strings.HasPrefix(header, "Bearer ") {
		token = strings.TrimSpace(strings.TrimPrefix(header, "Bearer "))
	}
	if token == "" {
		return nil, errors.New("unauthorized")
	}
	userID, err := a.parseToken(token)
	if err != nil {
		return nil, err
	}
	a.store.mu.RLock()
	defer a.store.mu.RUnlock()
	user := a.store.Users[userID]
	if user == nil {
		return nil, errors.New("user not found")
	}
	if !userAccountEnabled(user) && !allowsDeactivatedRoute(r) {
		return nil, errors.New("аккаунт деактивирован")
	}
	return user, nil
}

func allowsDeactivatedRoute(r *http.Request) bool {
	path := r.URL.Path
	switch r.Method {
	case http.MethodGet:
		return path == "/api/auth/session"
	case http.MethodPost:
		return path == "/api/auth/logout" || path == "/api/auth/login" || path == "/api/auth/account/activate"
	default:
		return false
	}
}

// issueToken, parseToken — security_sessions.go

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	defer r.Body.Close()
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		writeError(w, http.StatusBadRequest, "invalid json: "+err.Error())
		return false
	}
	return true
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, map[string]string{"error": message})
}

func splitPath(path string) []string {
	raw := strings.Split(strings.Trim(path, "/"), "/")
	parts := make([]string, 0, len(raw))
	for _, part := range raw {
		if part != "" {
			parts = append(parts, part)
		}
	}
	return parts
}

func parseDateOrToday(value string) (time.Time, error) {
	if strings.TrimSpace(value) == "" {
		now := time.Now().UTC()
		return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC), nil
	}
	return time.Parse("2006-01-02", value)
}

func newID() string {
	return randomHex(16)
}

func randomHex(bytesCount int) string {
	buf := make([]byte, bytesCount)
	if _, err := rand.Read(buf); err != nil {
		panic(err)
	}
	return hex.EncodeToString(buf)
}

func getenv(key, fallback string) string {
	value := strings.TrimSpace(os.Getenv(key))
	if value == "" {
		return fallback
	}
	return value
}
