package model

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"strings"
	"time"
)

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

const (
	SharePermissionView = "view"
	SharePermissionEdit = "edit"
)

func IsValidSharePermission(permission string) bool {
	return permission == SharePermissionView || permission == SharePermissionEdit
}

func GenerateQuoteNumber(userID int, loc *time.Location) string {
	if loc == nil {
		loc = time.UTC
	}
	var b [4]byte
	var suffix uint32
	if _, err := rand.Read(b[:]); err == nil {
		suffix = binary.BigEndian.Uint32(b[:]) % 1000000
	} else {
		suffix = uint32(time.Now().UnixNano() % 1000000)
	}
	return fmt.Sprintf("%s-%d-%06d", time.Now().In(loc).Format("20060102"), userID, suffix)
}

func NormalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}
