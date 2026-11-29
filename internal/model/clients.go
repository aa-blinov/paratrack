package model

import (
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

// Client is a party an invoice is addressed to. Before this entity existed the
// recipient was a set of columns on the project (client_name, client_details,
// client_email), which made two projects for the same customer two unrelated
// records and turned every invoice into a retyping exercise.
//
// The design goal is that a CRM can grow out of this without a rewrite:
// a client is workspace-scoped, uniquely named, archived instead of deleted,
// and carries its own currency and contacts. Projects and invoices point at
// it by ID; they also keep their own snapshot of the details so that renaming
// a customer never rewrites a document that was already sent.
type Client struct {
	ID     int64
	TeamID int64
	Name   string
	// Email is the invoice delivery address. Empty means the invoice is
	// sent by hand, so the UI must not offer a "send" action for it.
	Email string
	// Details is the postal or legal address printed on the invoice.
	Details string
	// Contract is the agreement this client is billed under, in their own words
	// (a number and a date, sometimes the subject). Procurement and the lawyer
	// ask for it on the invoice and the act.
	Contract string
	// Currency overrides the workspace default for documents addressed to
	// this client ('' = inherit from the workspace, then from the project).
	Currency string
	// Notes is internal: pricing history, how they prefer to pay, who
	// signs off. Never printed on an invoice.
	Notes string
	// BillingDay is the day of the month this client's billing period starts
	// and BillingEndDay the day it closes on (31 meaning the month's last day).
	// Together they are the client's own accounting window, not the workspace's:
	// a customer whose books close on the 25th is billed from the 25th to the
	// 24th, and one billed twice a month runs from the 1st to the 15th. An end
	// before the start closes in the following month.
	BillingDay    int
	BillingEndDay int
	Archived      bool
	CreatedAt     time.Time
	UpdatedAt     time.Time
}

// ClientContact is one person at a client company. Kept as its own thin type
// rather than a free-form blob so that CRM-style "who do I email" lists have
// something to select from later.
type ClientContact struct {
	Name  string
	Email string
	Role  string
}

// ClientTagLimit and ClientTagMaxLength bound a client's tag set. A set this small
// stays readable on the card and in an agent's answer; a tag longer than a line
// is a sentence someone pasted, not a label.
const (
	ClientTagLimit     = 10
	ClientTagMaxLength = 40
)

// ErrInvalidClientTag is a tag that is empty, too long, contains a comma, or a set
// with more than ClientTagLimit distinct tags.
var ErrInvalidClientTag = errors.New("invalid client tag")

// NormalizeClientTags turns the tags a person typed into the stored form: trimmed,
// lower-cased, duplicates dropped, in the order they were given. The database
// calls it too, so no caller can store a tag the rules refuse.
func NormalizeClientTags(raw []string) ([]string, error) {
	out := make([]string, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for _, value := range raw {
		tag := strings.ToLower(strings.TrimSpace(value))
		if tag == "" || utf8.RuneCountInString(tag) > ClientTagMaxLength || strings.Contains(tag, ",") {
			return nil, ErrInvalidClientTag
		}
		if seen[tag] {
			continue
		}
		seen[tag] = true
		out = append(out, tag)
	}
	if len(out) > ClientTagLimit {
		return nil, ErrInvalidClientTag
	}
	return out, nil
}

// ClientEntity is one legal entity of a client. A group of companies signs one
// contract and pays through three companies, and each of them wants its own
// invoice series: procurement matches a number to the company that pays, not to
// the workspace. A client with no entities is billed as itself, which is what
// every card did before entities existed.
type ClientEntity struct {
	ID       int64
	TeamID   int64
	ClientID int64
	// Name is what the document calls the buyer, exactly as they write it.
	Name string
	// Details are this company's реквизиты, printed instead of the client's.
	Details string
	// Contract is the agreement this entity is billed under; empty falls back
	// to the client card's own.
	Contract string
	// NumberPrefix starts the invoice numbers of this entity ("РМ" makes
	// РМ-2026-001). Empty keeps the workspace's series.
	NumberPrefix string
	Archived     bool
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// NormalizeEntityNumberPrefix is what may start an invoice number: letters and
// digits, no spaces, so a number stays one token in a register and in 1С.
func NormalizeEntityNumberPrefix(prefix string) string {
	trimmed := strings.TrimSpace(prefix)
	out := strings.Map(func(r rune) rune {
		switch {
		case r >= '0' && r <= '9', r >= 'A' && r <= 'Z', r >= 'a' && r <= 'z':
			return r
		case r >= 'А' && r <= 'я', r == 'Ё', r == 'ё':
			return r
		}
		return -1
	}, trimmed)
	if utf8.RuneCountInString(out) > 8 {
		out = string([]rune(out)[:8])
	}
	return out
}
