package documentformat

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	maxAmountCents      = int64(999999999999999)
	maxQuantityMilli    = int64(999999999999999)
	maxDocumentLines    = 10000
	maxDocumentSessions = 100000
	maxTextLength       = 1 << 20
)

var allowedVATRates = map[int64]struct{}{
	0: {}, 500: {}, 700: {}, 909: {}, 1000: {}, 1667: {}, 1800: {}, 1803: {}, 2000: {}, 2200: {},
}

type checkedLine struct {
	Label         string
	Quantity      string
	QuantityMilli int64
	AmountCents   int64
	NetCents      int64
	VATCents      int64
}

type checkedSession struct {
	Session
	StartUTC time.Time
	EndUTC   time.Time
}

type checkedDocument struct {
	Document
	DateUTC      time.Time
	Lines        []checkedLine
	Sessions     []checkedSession
	TotalCents   int64
	NetCents     int64
	VATCents     int64
	TotalSeconds int64
}

func validateDocument(doc Document, profile Profile) (checkedDocument, error) {
	if err := validateProfile(profile); err != nil {
		return checkedDocument{}, err
	}
	checked := checkedDocument{Document: doc}
	if doc.Number == "" || strings.TrimSpace(doc.Number) != doc.Number {
		return checked, fieldError("number", "must be non-empty and have no surrounding whitespace")
	}
	if err := validateText("number", doc.Number, 256, true); err != nil {
		return checked, err
	}
	if doc.Date.IsZero() {
		return checked, fieldError("date", "must be set")
	}
	checked.DateUTC = doc.Date.UTC()
	if checked.DateUTC.Year() < 1900 || checked.DateUTC.Year() > 2099 {
		return checked, fieldError("date", "must be between 1900 and 2099")
	}
	switch doc.Status {
	case StatusSent, StatusPaid:
	default:
		return checked, fieldError("status", "exchange packages require a sent or paid invoice")
	}
	if len(doc.Currency) != 3 {
		return checked, fieldError("currency", "must be a three-letter uppercase code")
	}
	for _, r := range doc.Currency {
		if r < 'A' || r > 'Z' {
			return checked, fieldError("currency", "must be a three-letter uppercase code")
		}
	}
	if doc.CurrencyNumeric != "" {
		if len(doc.CurrencyNumeric) != 3 || !allDigits(doc.CurrencyNumeric) {
			return checked, fieldError("currency_numeric", "must contain exactly three digits")
		}
	}
	if err := validateParty("seller", doc.Seller, profileIncludesEDO(profile)); err != nil {
		return checked, err
	}
	if err := validateParty("buyer", doc.Buyer, profileIncludesEDO(profile)); err != nil {
		return checked, err
	}
	if err := validateText("contract", doc.Contract, 255, true); err != nil {
		return checked, err
	}
	if strings.TrimSpace(doc.Contract) != doc.Contract {
		return checked, fieldError("contract", "must have no surrounding whitespace")
	}
	if _, ok := allowedVATRates[doc.VATRateBasisPoints]; !ok {
		return checked, fieldError("vat_rate_basis_points", "must match a supported Russian VAT rate")
	}
	if profileIncludesEDO(profile) && doc.CurrencyNumeric == "" {
		if _, ok := currencyNumericCodes[doc.Currency]; !ok {
			return checked, fieldError("currency_numeric", "EDO requires a known OKB currency code or an explicit three-digit code")
		}
	}

	if len(doc.Lines) == 0 {
		return checked, fieldError("lines", "must contain at least one service line")
	}
	if len(doc.Lines) > maxDocumentLines {
		return checked, fieldError("lines", fmt.Sprintf("must contain at most %d entries", maxDocumentLines))
	}
	checked.Lines = make([]checkedLine, 0, len(doc.Lines))
	for i, line := range doc.Lines {
		path := fmt.Sprintf("lines[%d]", i)
		if err := validateText(path+".label", line.Label, 2000, true); err != nil {
			return checked, err
		}
		quantityMilli, quantity, err := parseQuantity(line.Quantity)
		if err != nil {
			return checked, fieldError(path+".quantity", err.Error())
		}
		if line.AmountCents <= 0 || line.AmountCents > maxAmountCents {
			return checked, fieldError(path+".amount_cents", "must be positive and fit the external decimal formats")
		}
		vat, err := calculateVAT(line.AmountCents, doc.VATRateBasisPoints)
		if err != nil {
			return checked, fmt.Errorf("%w: %s.amount_cents: %v", ErrInvalidDocument, path, err)
		}
		checkedLine := checkedLine{
			Label: line.Label, Quantity: quantity, QuantityMilli: quantityMilli,
			AmountCents: line.AmountCents, NetCents: line.AmountCents - vat, VATCents: vat,
		}
		if profileIncludes1C(profile) {
			oneCPrice := oneCUnitPriceCents(checkedLine)
			if oneCPrice <= 0 || oneCPrice > maxAmountCents {
				return checked, fieldError(path+".amount_cents", "quantity and amount must yield a positive unit price representable in cents")
			}
		}
		if profileIncludesEDO(profile) {
			price := edoUnitPrice(checkedLine)
			if strings.Trim(price, "0.") == "" || decimalDigitCount(price) > 26 {
				return checked, fieldError(path+".amount_cents", "quantity and amount must yield a positive EDO price within 26 total digits")
			}
		}
		checked.Lines = append(checked.Lines, checkedLine)
		checked.TotalCents, err = addInt64(checked.TotalCents, checkedLine.AmountCents)
		if err != nil {
			return checked, fmt.Errorf("%w: lines: %v", ErrInvalidDocument, err)
		}
		checked.VATCents, err = addInt64(checked.VATCents, checkedLine.VATCents)
		if err != nil {
			return checked, fmt.Errorf("%w: lines: %v", ErrInvalidDocument, err)
		}
	}
	if checked.TotalCents <= 0 || checked.TotalCents > maxAmountCents {
		return checked, fieldError("lines", "the tax-inclusive total must be positive and fit the external decimal formats")
	}
	checked.NetCents = checked.TotalCents - checked.VATCents

	if len(doc.Sessions) > maxDocumentSessions {
		return checked, fieldError("sessions", fmt.Sprintf("must contain at most %d entries", maxDocumentSessions))
	}
	checked.Sessions = make([]checkedSession, 0, len(doc.Sessions))
	for i, session := range doc.Sessions {
		path := fmt.Sprintf("sessions[%d]", i)
		if session.Start.IsZero() || session.End.IsZero() {
			return checked, fieldError(path, "start and end must be set")
		}
		start, end := session.Start.UTC(), session.End.UTC()
		if start.Year() < 1900 || start.Year() > 2099 || end.Year() < 1900 || end.Year() > 2099 {
			return checked, fieldError(path, "start and end must be between 1900 and 2099")
		}
		if !end.After(start) {
			return checked, fieldError(path, "end must be after start")
		}
		if session.Seconds <= 0 {
			return checked, fieldError(path+".seconds", "must be positive")
		}
		duration := end.Sub(start)
		if duration%time.Second != 0 || session.Seconds > int64(duration/time.Second) {
			return checked, fieldError(path+".seconds", "must be positive whole seconds no greater than the wall-clock interval")
		}
		if err := validateText(path+".person", session.Person, 1000, false); err != nil {
			return checked, err
		}
		if err := validateText(path+".project", session.Project, 1000, false); err != nil {
			return checked, err
		}
		if err := validateText(path+".activity", session.Activity, 2000, false); err != nil {
			return checked, err
		}
		checked.Sessions = append(checked.Sessions, checkedSession{Session: session, StartUTC: start, EndUTC: end})
		totalSeconds, err := addInt64(checked.TotalSeconds, session.Seconds)
		if err != nil {
			return checked, fmt.Errorf("%w: sessions: %v", ErrInvalidDocument, err)
		}
		checked.TotalSeconds = totalSeconds
	}
	return checked, nil
}

func validateParty(path string, party Party, edo bool) error {
	if err := validateText(path+".name", party.Name, 1000, true); err != nil {
		return err
	}
	if strings.TrimSpace(party.Name) != party.Name {
		return fieldError(path+".name", "must have no surrounding whitespace")
	}
	if len(party.INN) != 10 && len(party.INN) != 12 || !allDigits(party.INN) {
		return fieldError(path+".inn", "must contain exactly 10 or 12 digits")
	}
	if edo && len(party.INN) != 10 {
		return fieldError(path+".inn", "the EDO profile supports Russian legal entities with a 10-digit INN")
	}
	if party.KPP != "" {
		if !validKPP(party.KPP) {
			return fieldError(path+".kpp", "must match the Russian KPP shape")
		}
	}
	if edo {
		if err := validateText(path+".address", party.Address, 1000, true); err != nil {
			return err
		}
	}
	rawDetailsLimit := maxTextLength
	if edo {
		rawDetailsLimit = 2000
	}
	if err := validateText(path+".raw_details", party.RawDetails, rawDetailsLimit, false); err != nil {
		return err
	}
	return nil
}

func validateText(path, value string, limit int, required bool) error {
	if required && strings.TrimSpace(value) == "" {
		return fieldError(path, "is required")
	}
	if !utf8.ValidString(value) {
		return fieldError(path, "must be valid UTF-8")
	}
	if utf8.RuneCountInString(value) > limit {
		return fieldError(path, fmt.Sprintf("must be at most %d characters", limit))
	}
	for _, r := range value {
		if r == '\t' || r == '\n' || r == '\r' {
			continue
		}
		if r < 0x20 || r >= 0xD800 && r <= 0xDFFF || r == '\uFFFE' || r == '\uFFFF' {
			return fieldError(path, "contains a character that XML 1.0 cannot represent")
		}
	}
	return nil
}

func fieldError(field, rule string) error {
	return &FieldError{Field: field, Rule: rule}
}

func parseQuantity(value string) (int64, string, error) {
	if value == "" {
		return 0, "", fmt.Errorf("must be a positive decimal with at most three fractional digits")
	}
	whole, fraction, hasFraction := strings.Cut(value, ".")
	if whole == "" || len(whole) > 12 || len(whole) > 1 && whole[0] == '0' || !allDigits(whole) {
		return 0, "", fmt.Errorf("must be a positive decimal with at most 12 integer digits and no leading zeros")
	}
	if hasFraction && (len(fraction) < 1 || len(fraction) > 3 || !allDigits(fraction)) {
		return 0, "", fmt.Errorf("must have between one and three fractional digits")
	}
	wholeNumber, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, "", fmt.Errorf("integer part is too large")
	}
	milli := wholeNumber * 1000
	if hasFraction {
		fractionNumber, err := strconv.ParseInt(fraction+strings.Repeat("0", 3-len(fraction)), 10, 64)
		if err != nil {
			return 0, "", fmt.Errorf("fractional part is too large")
		}
		milli += fractionNumber
	}
	if milli <= 0 || milli > maxQuantityMilli {
		return 0, "", fmt.Errorf("must be positive and fit the external quantity formats")
	}
	canonical := whole
	if hasFraction {
		fraction = strings.TrimRight(fraction, "0")
		if fraction != "" {
			canonical += "." + fraction
		}
	}
	return milli, canonical, nil
}

func allDigits(value string) bool {
	if value == "" {
		return false
	}
	for _, r := range value {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func validKPP(value string) bool {
	if len(value) != 9 || !allDigits(value[:4]) || !allDigits(value[6:]) {
		return false
	}
	for _, r := range value[4:6] {
		if !(r >= '0' && r <= '9' || r >= 'A' && r <= 'Z') {
			return false
		}
	}
	return true
}

func calculateVAT(amount, rate int64) (int64, error) {
	if amount < 0 || rate < 0 || rate > 10000 {
		return 0, fmt.Errorf("invalid amount or VAT rate")
	}
	if rate == 0 {
		return 0, nil
	}
	denominator := int64(10000) + rate
	quotient := amount / denominator
	remainder := amount % denominator
	// quotient*rate cannot exceed amount, and remainder*rate is bounded by
	// 10000*10000, so neither multiplication can overflow int64.
	vat := quotient*rate + (remainder*rate+denominator/2)/denominator
	if vat < 0 || vat > amount {
		return 0, fmt.Errorf("VAT calculation overflow")
	}
	return vat, nil
}

func addInt64(left, right int64) (int64, error) {
	if right > 0 && left > math.MaxInt64-right || right < 0 && left < math.MinInt64-right {
		return 0, fmt.Errorf("integer overflow")
	}
	return left + right, nil
}

func trimLeadingFormulaWhitespace(value string) string {
	return strings.TrimLeftFunc(value, func(r rune) bool {
		return unicode.IsSpace(r) || unicode.IsControl(r) || unicode.Is(unicode.Cf, r)
	})
}
