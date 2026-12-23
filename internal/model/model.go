package model

import (
	"math"
	"time"
)

const DefaultVATRate = 23.0 // 23% default VAT

type User struct {
	ID           int
	Email        string
	PasswordHash string
	IsAdmin      bool
}

type DBRecord struct {
	ID          int
	UserID      int
	Name        string
	Value       string
	Quantity    int
	Markup      string
	Comments    string
	Gwarancja   string
	Description string
	Link        string
}

type DisplayRecord struct {
	ID          int
	Name        string
	Value       float64
	Quantity    int
	Markup      float64
	VATRate     float64
	Comments    string
	Gwarancja   string
	Description string
	Link        string
}

func (dr *DisplayRecord) vatBps() int64 {
	return int64(math.Round(dr.VATRate * 100))
}

func (dr *DisplayRecord) unitValueGrosze() int64 {
	return ToGrosze(dr.Value)
}

func (dr *DisplayRecord) unitValueWithMarkupGrosze() int64 {
	markupBps := int64(math.Round(dr.Markup * 100))
	return RoundDiv(dr.unitValueGrosze()*(10000+markupBps), 10000)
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
	return FromGrosze(dr.unitValueWithMarkupGrosze())
}

func (dr *DisplayRecord) LineMarkupAmount() float64 {
	return FromGrosze(dr.lineMarkupAmountGrosze())
}

func (dr *DisplayRecord) UnitBaseValueWithVAT() float64 {
	return FromGrosze(RoundDiv(dr.unitValueGrosze()*(10000+dr.vatBps()), 10000))
}

func (dr *DisplayRecord) UnitValueWithVAT() float64 {
	return FromGrosze(RoundDiv(dr.unitValueWithMarkupGrosze()*(10000+dr.vatBps()), 10000))
}

func (dr *DisplayRecord) LineTotalValue() float64 {
	return FromGrosze(dr.lineTotalValueGrosze())
}

func (dr *DisplayRecord) LineTotalValueWithMarkup() float64 {
	return FromGrosze(dr.lineTotalValueWithMarkupGrosze())
}

func (dr *DisplayRecord) LineTotalValueWithVAT() float64 {
	netG := dr.lineTotalValueWithMarkupGrosze()
	vatG := RoundDiv(netG*dr.vatBps(), 10000)
	return FromGrosze(netG + vatG)
}

type Quote struct {
	ID                int
	UserID            int
	Name              string
	ClientID          *int
	ClientCompanyName string
	ClientAddress     string
	ClientVatID       string
	ClientContactName string
	ClientEmail       string
	ClientPhone       string
	QuoteNumber       string
	Status            string
	Version           int
	VATRate           float64
	CreatedAt         time.Time
	TotalValue        float64
	TotalValueWithVAT float64
	TotalMarkup       float64
	ShareCount        int
}

// ClientSnapshot returns the client snapshot stored on the quote.
func (q *Quote) ClientSnapshot() ClientSnapshot {
	if q == nil {
		return ClientSnapshot{}
	}
	return ClientSnapshot{
		ClientID:    q.ClientID,
		CompanyName: q.ClientCompanyName,
		Address:     q.ClientAddress,
		VatID:       q.ClientVatID,
		ContactName: q.ClientContactName,
		Email:       q.ClientEmail,
		Phone:       q.ClientPhone,
	}
}

type QuoteShare struct {
	ID               int
	QuoteID          int
	SharedWithUserID int
	SharedWithEmail  string
	SharedByUserID   int
	SharedByEmail    string
	Permission       string
	CreatedAt        time.Time
}

type SharedQuote struct {
	Quote
	OwnerEmail string
	Permission string
	SharedAt   time.Time
}

type QuoteVersion struct {
	ID                int
	QuoteID           int
	Version           int
	Name              string
	ClientID          *int
	ClientCompanyName string
	ClientAddress     string
	ClientVatID       string
	ClientContactName string
	ClientEmail       string
	ClientPhone       string
	VATRate           float64
	TotalValue        float64
	TotalValueWithVAT float64
	TotalMarkup       float64
	CreatedAt         time.Time
}

type DraftMeta struct {
	SourceQuoteID     int
	SourceVersion     int
	SourceOwnerEmail  string
	IsSharedSource    bool
	QuoteName         string
	ClientID          *int
	ClientCompanyName string
	ClientAddress     string
	ClientVatID       string
	ClientContactName string
	ClientEmail       string
	ClientPhone       string
	VATRate           *float64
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
	ActionAdd          = "add"
	ActionEdit         = "edit"
	ActionDelete       = "delete"
	ActionClear        = "clear"
	ActionImport       = "import"
	ActionSaveQuote    = "save_quote"
	ActionSaveVersion  = "save_version"
	ActionLoadQuote    = "load_quote"
	ActionQuoteStatus  = "quote_status"
	ActionShareQuote   = "share_quote"
	ActionUnshareQuote = "unshare_quote"
	ActionCreateClient = "create_client"
	ActionUpdateClient = "update_client"
	ActionDeleteClient = "delete_client"
)

// AdminQuote enriches Quote with owner metadata and item count for admin views.
type AdminQuote struct {
	Quote
	OwnerEmail   string
	OwnerIsAdmin bool
	ItemCount    int
}

// AdminUser enriches User with resource counts for admin views.
type AdminUser struct {
	User
	QuoteCount      int
	ClientCount     int
	SharedWithCount int
}

// AdminStats holds system-wide aggregate counts and won quote revenue totals for the admin overview.
type AdminStats struct {
	TotalUsers      int
	AdminUsers      int
	TotalQuotes     int
	ActiveQuotes    int
	WonQuotes       int
	ArchivedQuotes  int
	WonRevenueNet   float64
	WonRevenueGross float64
	TotalShares     int
	TotalClients    int
}
