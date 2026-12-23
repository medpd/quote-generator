package model

import (
	"strings"
	"time"
)

// Client represents a saved customer profile in a user's client directory.
type Client struct {
	ID          int
	UserID      int
	CompanyName string
	Address     string
	VatID       string
	ContactName string
	Email       string
	Phone       string
	Notes       string
	QuoteCount  int
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// ClientSnapshot stores the printable client details captured on a quote, version, or draft.
type ClientSnapshot struct {
	ClientID    *int
	CompanyName string
	Address     string
	VatID       string
	ContactName string
	Email       string
	Phone       string
}

// Snapshot returns an immutable printable snapshot for the client (excluding internal notes).
func (c Client) Snapshot() ClientSnapshot {
	var idPtr *int
	if c.ID > 0 {
		id := c.ID
		idPtr = &id
	}
	return ClientSnapshot{
		ClientID:    idPtr,
		CompanyName: c.CompanyName,
		Address:     c.Address,
		VatID:       c.VatID,
		ContactName: c.ContactName,
		Email:       c.Email,
		Phone:       c.Phone,
	}
}

// SameDetails reports whether two snapshots contain the same trimmed printable client details.
func (s ClientSnapshot) SameDetails(other ClientSnapshot) bool {
	return strings.TrimSpace(s.CompanyName) == strings.TrimSpace(other.CompanyName) &&
		strings.TrimSpace(s.Address) == strings.TrimSpace(other.Address) &&
		strings.TrimSpace(s.VatID) == strings.TrimSpace(other.VatID) &&
		strings.TrimSpace(s.ContactName) == strings.TrimSpace(other.ContactName) &&
		strings.TrimSpace(s.Email) == strings.TrimSpace(other.Email) &&
		strings.TrimSpace(s.Phone) == strings.TrimSpace(other.Phone)
}

// NormalizeClientName returns a lowercased, trimmed client company name for deduplication.
func NormalizeClientName(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}
