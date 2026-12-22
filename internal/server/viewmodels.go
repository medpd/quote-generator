package server

import (
	"time"

	"github.com/medpd/quote-generator/internal/model"
)

type QuoteVersionsPageData struct {
	Quote           *model.Quote
	Versions        []model.QuoteVersion
	IsAuthenticated bool
	IsAdmin         bool
}

type PageData struct {
	Records                 []model.DisplayRecord
	Error                   string
	Message                 string
	EditRecord              *model.DisplayRecord
	SumTotalValue           float64
	SumTotalMarkup          float64
	SumTotalValueWithMarkup float64
	SumTotalValueWithVAT    float64
	SavedQuotes             []model.Quote
	VatRate                 float64
	VATRatePercent          float64
	IsAuthenticated         bool
	IsAdmin                 bool
	Activity                []model.ActivityLogEntry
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
	Quotes          []model.Quote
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
	Quote                   *model.Quote
	Items                   []model.DisplayRecord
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
	Quotes              []model.Quote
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
	Users            []model.User
	Error            string
	Message          string
	RegistrationOpen bool
}

type AdminQuotesData struct {
	IsAuthenticated bool
	IsAdmin         bool
	Quotes          []model.Quote
	Error           string
	Message         string
}

type contextKey string

const userContextKey = contextKey("user")
