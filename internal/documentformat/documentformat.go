// Package documentformat builds deterministic, verifiable invoice exchange
// packages. It has no authorization, persistence, or application wiring: the
// caller supplies a neutral document and rendered PDF bytes.
package documentformat

import (
	"errors"
	"fmt"
	"time"
)

// Profile selects the external representations included in a package.
type Profile string

const (
	Profile1C  Profile = "1c"
	ProfileEDO Profile = "edo"
	ProfileAll Profile = "all"
)

// Invoice statuses accepted by the neutral document contract.
const (
	StatusDraft = "draft"
	StatusSent  = "sent"
	StatusPaid  = "paid"
	StatusVoid  = "void"
)

const (
	formatName     = "paratrack.invoice-exchange"
	formatVersion  = 1
	maxPackageLen  = 64 << 20
	maxEntryLen    = 64 << 20
	maxManifestLen = 1 << 20
	maxZipEntries  = 16
)

var (
	ErrInvalidDocument = errors.New("invalid invoice document")
	ErrInvalidProfile  = errors.New("invalid exchange profile")
	ErrImportGate      = errors.New("external import gate is disabled")
	ErrInvalidPDF      = errors.New("invalid PDF bytes")
	ErrSchema          = errors.New("XML schema validation failed")
	ErrInvalidArchive  = errors.New("invalid exchange package")
	ErrHashMismatch    = errors.New("exchange entry hash mismatch")
)

// FieldError describes a document-format violation independently of any
// transport, account, workspace, or role.
type FieldError struct {
	Field string
	Rule  string
}

func (e *FieldError) Error() string {
	return fmt.Sprintf("%s: %s", e.Field, e.Rule)
}

func (e *FieldError) Unwrap() error { return ErrInvalidDocument }

// Party is one side of the invoice. RawDetails keeps requisites that do not
// have a dedicated field in the external formats.
type Party struct {
	Name       string
	INN        string
	KPP        string
	Address    string
	RawDetails string
}

// Line is a service line. Quantity is an exact decimal with at most three
// fractional digits; AmountCents is the tax-inclusive amount in integer cents.
type Line struct {
	Label       string
	Quantity    string
	AmountCents int64
}

// Session is one tracked interval behind the invoice. Start and End are
// normalized to UTC in the package; Seconds is the non-paused tracked time and
// may be smaller than the whole-second wall-clock difference when the timer was
// paused.
type Session struct {
	Start    time.Time
	End      time.Time
	Person   string
	Project  string
	Activity string
	Seconds  int64
}

// Document is the neutral input to Build. Date is normalized to its UTC
// calendar day. Currency is an uppercase three-letter code.
type Document struct {
	Number   string
	Date     time.Time
	Status   string
	Currency string
	Seller   Party
	Buyer    Party
	Contract string
	// VATRateBasisPoints is a percentage in basis points: 2000 means 20%.
	VATRateBasisPoints int64
	Lines              []Line
	Sessions           []Session
	// CurrencyNumeric is the optional three-digit OKB currency code used by
	// EDO. Common codes are inferred when this is empty.
	CurrencyNumeric string
}

// ImportGates are explicit acknowledgements that an external process may map
// and import the selected representation. They do not grant application
// authorization and they do not claim that an import has happened.
type ImportGates struct {
	OneC bool
	EDO  bool
}

// Options controls the package profile and carries the caller-rendered PDFs.
type Options struct {
	Profile     Profile
	InvoicePDF  []byte
	ActPDF      []byte
	ImportGates ImportGates
}

// Build validates the document and returns a deterministic ZIP package.
func Build(doc Document, opts Options) ([]byte, error) {
	checked, err := validateDocument(doc, opts.Profile)
	if err != nil {
		return nil, err
	}
	if err := validateGates(opts); err != nil {
		return nil, err
	}
	if err := validatePDF("invoice", opts.InvoicePDF); err != nil {
		return nil, err
	}
	if err := validatePDF("act", opts.ActPDF); err != nil {
		return nil, err
	}

	payloads, err := buildPayloads(checked, opts)
	if err != nil {
		return nil, err
	}
	return buildArchive(checked, opts, payloads)
}

func validateProfile(profile Profile) error {
	switch profile {
	case Profile1C, ProfileEDO, ProfileAll:
		return nil
	default:
		return fmt.Errorf("%w: %q", ErrInvalidProfile, profile)
	}
}

func validateGates(opts Options) error {
	if opts.Profile == Profile1C || opts.Profile == ProfileAll {
		if !opts.ImportGates.OneC {
			return fmt.Errorf("%w: 1C import requires ImportGates.OneC", ErrImportGate)
		}
	}
	if opts.Profile == ProfileEDO || opts.Profile == ProfileAll {
		if !opts.ImportGates.EDO {
			return fmt.Errorf("%w: EDO import requires ImportGates.EDO", ErrImportGate)
		}
	}
	return nil
}

func validatePDF(name string, data []byte) error {
	if len(data) < 5 || string(data[:5]) != "%PDF-" {
		return fmt.Errorf("%w: %s PDF must start with %%PDF-", ErrInvalidPDF, name)
	}
	if len(data) > maxEntryLen {
		return fmt.Errorf("%w: %s PDF exceeds %d bytes", ErrInvalidPDF, name, maxEntryLen)
	}
	return nil
}

func profileIncludes1C(profile Profile) bool {
	return profile == Profile1C || profile == ProfileAll
}

func profileIncludesEDO(profile Profile) bool {
	return profile == ProfileEDO || profile == ProfileAll
}
