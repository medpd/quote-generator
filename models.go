package main

import (
	"math"
	"time"
)

const defaultVATRate = 23.0 // 23% default VAT

func toGrosze(v float64) int64 {
	return int64(math.Round(v * 100))
}

func fromGrosze(g int64) float64 {
	return float64(g) / 100.0
}

// roundDiv divides num by den with round-half-away-from-zero semantics.
func roundDiv(num, den int64) int64 {
	if num >= 0 {
		return (num + den/2) / den
	}
	return (num - den/2) / den
}

type User struct {
	ID           int
	Email        string
	PasswordHash string
	IsAdmin      bool
}

type DBRecord struct {
	ID        int
	UserID    int
	Name      string
	Value     string
	Quantity  int
	Markup    string
	Comments  string
	Gwarancja string
}

type DisplayRecord struct {
	ID        int
	Name      string
	Value     float64
	Quantity  int
	Markup    float64
	VATRate   float64
	Comments  string
	Gwarancja string
}

func (dr *DisplayRecord) vatBps() int64 {
	return int64(math.Round(dr.VATRate * 100))
}

func (dr *DisplayRecord) unitValueGrosze() int64 {
	return toGrosze(dr.Value)
}

func (dr *DisplayRecord) unitValueWithMarkupGrosze() int64 {
	markupBps := int64(math.Round(dr.Markup * 100))
	return roundDiv(dr.unitValueGrosze()*(10000+markupBps), 10000)
}

func (dr *DisplayRecord) lineTotalValueGrosze() int64 {
	return dr.unitValueGrosze() * int64(dr.Quantity)
}

func (dr *DisplayRecord) lineTotalValueWithMarkupGrosze() int64 {
	return dr.unitValueWithMarkupGrosze() * int64(dr.Quantity)
}

func (dr *DisplayRecord) lineMarkupAmountGrosze() int64 {
	return dr.lineTotalValueWithMarkupGrosze() - dr.lineTotalValueGrosze()
}

func (dr *DisplayRecord) UnitValueWithMarkup() float64 {
	return fromGrosze(dr.unitValueWithMarkupGrosze())
}

func (dr *DisplayRecord) LineMarkupAmount() float64 {
	return fromGrosze(dr.lineMarkupAmountGrosze())
}

func (dr *DisplayRecord) UnitBaseValueWithVAT() float64 {
	return fromGrosze(roundDiv(dr.unitValueGrosze()*(10000+dr.vatBps()), 10000))
}

func (dr *DisplayRecord) UnitValueWithVAT() float64 {
	return fromGrosze(roundDiv(dr.unitValueWithMarkupGrosze()*(10000+dr.vatBps()), 10000))
}

func (dr *DisplayRecord) LineTotalValue() float64 {
	return fromGrosze(dr.lineTotalValueGrosze())
}

func (dr *DisplayRecord) LineTotalValueWithMarkup() float64 {
	return fromGrosze(dr.lineTotalValueWithMarkupGrosze())
}

func (dr *DisplayRecord) LineTotalValueWithVAT() float64 {
	netG := dr.lineTotalValueWithMarkupGrosze()
	vatG := roundDiv(netG*dr.vatBps(), 10000)
	return fromGrosze(netG + vatG)
}

const (
	QuoteStatusActive   = "active"
	QuoteStatusWon      = "won"
	QuoteStatusArchived = "archived"
)

func IsValidQuoteStatus(status string) bool {
	switch status {
	case QuoteStatusActive, QuoteStatusWon, QuoteStatusArchived:
		return true
	default:
		return false
	}
}

type Quote struct {
	ID                int
	UserID            int
	Name              string
	ClientCompanyName string
	QuoteNumber       string
	Status            string
	Version           int
	VATRate           float64
	CreatedAt         time.Time
	TotalValue        float64
	TotalValueWithVAT float64
	TotalMarkup       float64
}

type QuoteVersion struct {
	ID                int
	QuoteID           int
	Version           int
	Name              string
	ClientCompanyName string
	VATRate           float64
	TotalValue        float64
	TotalValueWithVAT float64
	TotalMarkup       float64
	CreatedAt         time.Time
}

type DraftMeta struct {
	SourceQuoteID     int
	SourceVersion     int
	QuoteName         string
	ClientCompanyName string
	VATRate           *float64
}

type QuoteVersionsPageData struct {
	Quote           *Quote
	Versions        []QuoteVersion
	IsAuthenticated bool
	IsAdmin         bool
}

type PageData struct {
	Records                 []DisplayRecord
	Error                   string
	Message                 string
	EditRecord              *DisplayRecord
	SumTotalValue           float64
	SumTotalMarkup          float64
	SumTotalValueWithMarkup float64
	SumTotalValueWithVAT    float64
	SavedQuotes             []Quote
	VatRate                 float64
	VATRatePercent          float64
	IsAuthenticated         bool
	IsAdmin                 bool
	Activity                []ActivityLogEntry
	ClientCompanyName       string
	QuoteName               string
	EditingQuoteID          int
	EditingQuoteVersion     int
}

type SettingsData struct {
	YourCompanyName     string
	ClientCompanyName   string
	YourCompanyAddress  string
	YourCompanyEmail    string
	YourCompanyPhone    string
	YourCompanyVatID    string
	DefaultVATRate      string
	QuoteFooter         string
	QuotePaymentDetails string
	Error               string
	Message             string
	IsAuthenticated     bool
	IsAdmin             bool
}

type QuotesPageData struct {
	Quotes          []Quote
	StatusFilter    string
	CountAll        int
	CountActive     int
	CountWon        int
	CountArchived   int
	Error           string
	Message         string
	IsAuthenticated bool
	IsAdmin         bool
}

type QuotePrintData struct {
	Quote                   *Quote
	Items                   []DisplayRecord
	Settings                map[string]string
	SumTotalValue           float64
	SumTotalMarkup          float64
	SumTotalValueWithMarkup float64
	SumVAT                  float64
	SumTotalValueWithVAT    float64
	VatRate                 float64
	ValidUntil              *time.Time
	Error                   string
	IsAuthenticated         bool
	IsAdmin                 bool
}

type DashboardData struct {
	Quotes              []Quote
	TotalQuotes         int
	ActiveQuotes        int
	WonQuotes           int
	ArchivedQuotes      int
	TotalRevenue        float64
	TotalRevenueWithVAT float64
	TotalMarkupEarned   float64
	AverageQuoteValue   float64
	DraftItemCount      int
	DraftTotalValue     float64
	IsAuthenticated     bool
	IsAdmin             bool
}

type AdminPageData struct {
	IsAuthenticated bool
	IsAdmin         bool
	Error           string
	Message         string
}

type AdminUsersData struct {
	IsAuthenticated  bool
	IsAdmin          bool
	Users            []User
	Error            string
	Message          string
	RegistrationOpen bool
}

type AdminQuotesData struct {
	IsAuthenticated bool
	IsAdmin         bool
	Quotes          []Quote
	Error           string
	Message         string
}

type Totals struct {
	SumTotalValue           float64
	SumTotalMarkup          float64
	SumTotalValueWithMarkup float64
	SumTotalValueWithVAT    float64
	SumVAT                  float64
}

type ActivityLogEntry struct {
	ID        int
	Action    string
	Detail    string
	CreatedAt time.Time
}

const (
	ActionAdd         = "add"
	ActionEdit        = "edit"
	ActionDelete      = "delete"
	ActionClear       = "clear"
	ActionImport      = "import"
	ActionSaveQuote   = "save_quote"
	ActionSaveVersion = "save_version"
	ActionLoadQuote   = "load_quote"
	ActionQuoteStatus = "quote_status"
)

type contextKey string

const userContextKey = contextKey("user")
