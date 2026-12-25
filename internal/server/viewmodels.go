package server

import (
	"time"

	"github.com/medpd/quote-generator/internal/i18n"
	"github.com/medpd/quote-generator/internal/model"
)

type BasePageData struct {
	L               *i18n.Localizer
	Lang            string
	Languages       []i18n.LanguageOption
	CurrentPath     string
	IsAuthenticated bool
	IsAdmin         bool
}

type AuthPageData struct {
	BasePageData
	Error string
}

type QuoteVersionsPageData struct {
	BasePageData
	Quote      *model.Quote
	Versions   []model.QuoteVersion
	IsOwner    bool
	OwnerEmail string
}

type QuoteSharePageData struct {
	BasePageData
	Quote   *model.Quote
	Shares  []model.QuoteShare
	Error   string
	Message string
}

type PageData struct {
	BasePageData
	Records                 []model.DisplayRecord
	Error                   string
	Message                 string
	EditRecord              *model.DisplayRecord
	SumTotalValue           float64
	SumTotalMarkup          float64
	SumTotalValueWithMarkup float64
	SumTotalValueWithVAT    float64
	VatRate                 float64
	VATRatePercent          float64
	Activity                []model.ActivityLogEntry
	Clients                 []model.Client
	ClientID                int
	ClientCompanyName       string
	ClientAddress           string
	ClientVatID             string
	ClientContactName       string
	ClientEmail             string
	ClientPhone             string
	QuoteName               string
	EditingQuoteID          int
	EditingQuoteVersion     int
	EditingSharedOwnerEmail string
	JSConfig                map[string]any
}

type SettingsData struct {
	BasePageData
	Language            string
	YourCompanyName     string
	YourCompanyAddress  string
	YourCompanyEmail    string
	YourCompanyPhone    string
	YourCompanyVatID    string
	DefaultVATRate      string
	DefaultPDFLayout    string
	QuoteFooter         string
	QuotePaymentDetails string
	Error               string
	Message             string
}

type QuotesPageData struct {
	BasePageData
	Scope         string
	Quotes        []model.Quote
	SharedQuotes  []model.SharedQuote
	ClientFilter  *model.Client
	StatusFilter  string
	CountAll      int
	CountActive   int
	CountWon      int
	CountArchived int
	CountOwned    int
	CountShared   int
	Error         string
	Message       string
}

type ClientsPageData struct {
	BasePageData
	Clients             []model.Client
	EditClient          *model.Client
	ShowNewForm         bool
	SearchQuery         string
	UnlinkedLegacyCount int
	Error               string
	Message             string
}

type QuotePrintData struct {
	BasePageData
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
	JSConfig                map[string]any
}

type QuotePDFPreviewData struct {
	BasePageData
	Quote             *model.Quote
	RequestedVersion  int
	ItemCount         int
	IsOwner           bool
	OwnerEmail        string
	BackURL           string
	BackLabel         string
	Layout            string
	DefaultLayout     string
	PDFLang           string
	DefaultPDFLang    string
	IssueDate         string
	DefaultIssueDate  string
	ValidUntil        string
	DefaultValidUntil string
	HideUnitNet       bool
	HideUnitGross     bool
	HideLineNet       bool
	HideLineGross     bool
	HideWarranty      bool
	HideSubject       bool
	PreviewPDFURL     string
	DownloadPDFURL    string
	DownloadExcelURL  string
}

type DashboardData struct {
	BasePageData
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
	SharedQuotesCount   int
}

type AdminPageData struct {
	BasePageData
	ActiveTab        string
	CurrentUserID    int
	CurrentUserEmail string
	Stats            model.AdminStats
	RegistrationOpen bool
	RecentQuotes     []model.AdminQuote
	Users            []model.AdminUser
	Error            string
	Message          string
}

type AdminUsersData struct {
	BasePageData
	ActiveTab        string
	CurrentUserID    int
	Users            []model.AdminUser
	TotalUsersCount  int
	AdminUsersCount  int
	MemberUsersCount int
	RoleFilter       string
	SearchQuery      string
	Error            string
	Message          string
	RegistrationOpen bool
}

type AdminQuotesData struct {
	BasePageData
	ActiveTab        string
	CurrentUserID    int
	CurrentUserEmail string
	Quotes           []model.AdminQuote
	Users            []model.AdminUser
	OwnerFilter      string
	OwnerFilterLabel string
	StatusFilter     string
	SearchQuery      string
	CountAll         int
	CountActive      int
	CountWon         int
	CountArchived    int
	TotalSystemCount int
	Error            string
	Message          string
}

type contextKey string

const (
	userContextKey      = contextKey("user")
	requestIDContextKey = contextKey("request_id")
)
