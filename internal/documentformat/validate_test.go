package documentformat

import (
	"bytes"
	"encoding/json"
	"errors"
	"math"
	"math/big"
	"strings"
	"testing"
	"time"
)

func TestBusinessInvariantValidation(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Document)
		field  string
	}{
		{"empty number", func(d *Document) { d.Number = "" }, "number"},
		{"padded number", func(d *Document) { d.Number = " INV-1" }, "number"},
		{"long number", func(d *Document) { d.Number = strings.Repeat("1", 257) }, "number"},
		{"zero date", func(d *Document) { d.Date = time.Time{} }, "date"},
		{"date outside EDO range", func(d *Document) { d.Date = time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC) }, "date"},
		{"unknown status", func(d *Document) { d.Status = "approved" }, "status"},
		{"lowercase currency", func(d *Document) { d.Currency = "rub" }, "currency"},
		{"bad numeric currency", func(d *Document) { d.CurrencyNumeric = "64" }, "currency_numeric"},
		{"empty seller name", func(d *Document) { d.Seller.Name = " " }, "seller.name"},
		{"short seller INN", func(d *Document) { d.Seller.INN = "123" }, "seller.inn"},
		{"non-digit buyer INN", func(d *Document) { d.Buyer.INN = "77360500x3" }, "buyer.inn"},
		{"bad KPP", func(d *Document) { d.Buyer.KPP = "77360100" }, "buyer.kpp"},
		{"empty contract", func(d *Document) { d.Contract = "" }, "contract"},
		{"unsupported VAT", func(d *Document) { d.VATRateBasisPoints = 1234 }, "vat_rate_basis_points"},
		{"no lines", func(d *Document) { d.Lines = nil }, "lines"},
		{"empty label", func(d *Document) { d.Lines[0].Label = "" }, "lines[0].label"},
		{"zero quantity", func(d *Document) { d.Lines[0].Quantity = "0" }, "lines[0].quantity"},
		{"exponent quantity", func(d *Document) { d.Lines[0].Quantity = "1e3" }, "lines[0].quantity"},
		{"too precise quantity", func(d *Document) { d.Lines[0].Quantity = "1.2345" }, "lines[0].quantity"},
		{"leading zero quantity", func(d *Document) { d.Lines[0].Quantity = "01.5" }, "lines[0].quantity"},
		{"negative amount", func(d *Document) { d.Lines[0].AmountCents = -1 }, "lines[0].amount_cents"},
		{"zero amount", func(d *Document) { d.Lines[0].AmountCents = 0 }, "lines[0].amount_cents"},
		{"amount outside schema", func(d *Document) { d.Lines[0].AmountCents = maxAmountCents + 1 }, "lines[0].amount_cents"},
		{"total overflow", func(d *Document) {
			d.Lines = make([]Line, 10)
			for i := range d.Lines {
				d.Lines[i] = Line{Label: "Услуга", Quantity: "1", AmountCents: maxAmountCents}
			}
		}, "lines"},
		{"session end before start", func(d *Document) { d.Sessions[0].End = d.Sessions[0].Start }, "sessions[0]"},
		{"draft status", func(d *Document) { d.Status = StatusDraft }, "status"},
		{"void status", func(d *Document) { d.Status = StatusVoid }, "status"},
		{"session seconds mismatch", func(d *Document) { d.Sessions[0].Seconds++ }, "sessions[0].seconds"},
		{"session subsecond", func(d *Document) { d.Sessions[0].End = d.Sessions[0].End.Add(500 * time.Millisecond) }, "sessions[0].seconds"},
		{"XML control character", func(d *Document) { d.Seller.RawDetails = "bad\x00text" }, "seller.raw_details"},
		{"invalid UTF-8", func(d *Document) { d.Seller.RawDetails = string([]byte{0xff}) }, "seller.raw_details"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			doc := testDocument()
			test.mutate(&doc)
			_, err := Build(doc, testOptions(Profile1C))
			if !errors.Is(err, ErrInvalidDocument) {
				t.Fatalf("Build() error = %v, want ErrInvalidDocument", err)
			}
			var fieldError *FieldError
			if !errors.As(err, &fieldError) {
				t.Fatalf("error = %v, want FieldError", err)
			}
			if fieldError.Field != test.field {
				t.Fatalf("field = %q, want %q (%v)", fieldError.Field, test.field, err)
			}
		})
	}
}

func TestEDOSpecificPartyAndCurrencyRules(t *testing.T) {
	doc := testDocument()
	doc.Seller.INN = "770708389312"
	if _, err := Build(doc, testOptions(Profile1C)); err != nil {
		t.Fatalf("1C should accept a 12-digit INN shape: %v", err)
	}
	if _, err := Build(doc, testOptions(ProfileEDO)); !errors.Is(err, ErrInvalidDocument) {
		t.Fatalf("EDO 12-digit INN error = %v, want ErrInvalidDocument", err)
	}
	doc = testDocument()
	doc.Seller.Address = ""
	if _, err := Build(doc, testOptions(ProfileEDO)); !errors.Is(err, ErrInvalidDocument) {
		t.Fatalf("EDO empty address error = %v, want ErrInvalidDocument", err)
	}
	doc = testDocument()
	doc.Currency = "ZZZ"
	if _, err := Build(doc, testOptions(ProfileEDO)); !errors.Is(err, ErrInvalidDocument) {
		t.Fatalf("unknown EDO currency error = %v, want ErrInvalidDocument", err)
	}
	doc.CurrencyNumeric = "999"
	if _, err := Build(doc, testOptions(ProfileEDO)); err != nil {
		t.Fatalf("explicit EDO currency code should be accepted: %v", err)
	}
}

func TestTotalsAndIntegerCentFormatting(t *testing.T) {
	data := mustBuild(t, testDocument(), testOptions(ProfileAll))
	_, contents, _ := zipEntries(t, data)
	var report validationReport
	if err := json.Unmarshal(contents[validationName], &report); err != nil {
		t.Fatal(err)
	}
	if report.Totals.AmountCents != 22345 || report.Totals.Amount != "223.45" {
		t.Fatalf("amount = %+v, want 22345 cents / 223.45", report.Totals)
	}
	if report.Totals.VATCents != 3725 || report.Totals.VAT != "37.25" {
		t.Fatalf("VAT = %+v, want 3725 cents / 37.25", report.Totals)
	}
	if report.Totals.NetCents != 18620 || report.Totals.Net != "186.20" {
		t.Fatalf("net = %+v, want 18620 cents / 186.20", report.Totals)
	}
	if report.Totals.VATRate != "20" || report.Sessions.Seconds != 5400 {
		t.Fatalf("rate or sessions = %+v / %+v", report.Totals, report.Sessions)
	}
	if got := formatCents(math.MinInt64); got != "-92233720368547758.08" {
		t.Fatalf("formatCents(MinInt64) = %s", got)
	}
	if got := formatRatioDecimal(big.NewInt(1), big.NewInt(3), 2); got != "0.33" {
		t.Fatalf("rounded ratio = %s, want 0.33", got)
	}
}

func TestZeroVATUsesWithoutVAT(t *testing.T) {
	doc := testDocument()
	doc.VATRateBasisPoints = 0
	data := mustBuild(t, doc, testOptions(ProfileEDO))
	_, contents, _ := zipEntries(t, data)
	if !bytes.Contains(contents[edoXMLName], []byte("<БезНДС>без НДС</БезНДС>")) {
		t.Fatal("zero VAT must use the EDO без НДС representation")
	}
	var report validationReport
	if err := json.Unmarshal(contents[validationName], &report); err != nil {
		t.Fatal(err)
	}
	if report.Totals.VATCents != 0 || report.Totals.NetCents != report.Totals.AmountCents {
		t.Fatalf("zero VAT totals = %+v", report.Totals)
	}
}

func TestPausedSessionKeepsTrackedSeconds(t *testing.T) {
	doc := testDocument()
	doc.Sessions[0].Seconds--
	checked, err := validateDocument(doc, ProfileAll)
	if err != nil {
		t.Fatalf("paused session rejected: %v", err)
	}
	if checked.Sessions[0].Seconds != doc.Sessions[0].Seconds {
		t.Fatalf("tracked seconds changed: %+v", checked.Sessions[0])
	}
}

func TestProfileSpecificTextAndPriceLimits(t *testing.T) {
	doc := testDocument()
	doc.Seller.RawDetails = strings.Repeat("я", 2001)
	if _, err := Build(doc, testOptions(Profile1C)); err != nil {
		t.Fatalf("1C should allow raw details beyond the EDO field limit: %v", err)
	}
	if _, err := Build(doc, testOptions(ProfileEDO)); !errors.Is(err, ErrInvalidDocument) {
		t.Fatalf("EDO long raw details error = %v, want ErrInvalidDocument", err)
	}

	doc = testDocument()
	doc.Lines[0].Quantity = "999999999999"
	doc.Lines[0].AmountCents = 1
	if _, err := Build(doc, testOptions(Profile1C)); !errors.Is(err, ErrInvalidDocument) {
		t.Fatalf("1C zero rounded price error = %v, want ErrInvalidDocument", err)
	}
	if _, err := Build(doc, testOptions(ProfileEDO)); !errors.Is(err, ErrInvalidDocument) {
		t.Fatalf("EDO zero rounded price error = %v, want ErrInvalidDocument", err)
	}

	doc = testDocument()
	doc.Lines = []Line{{Label: "Услуга", Quantity: "0.001", AmountCents: maxAmountCents}}
	if _, err := Build(doc, testOptions(ProfileEDO)); !errors.Is(err, ErrInvalidDocument) {
		t.Fatalf("EDO oversized price error = %v, want ErrInvalidDocument", err)
	}
}

func TestQuantityCanonicalizationAndUTCNormalization(t *testing.T) {
	doc := testDocument()
	doc.Lines[0].Quantity = "1.500"
	first := mustBuild(t, doc, testOptions(ProfileAll))
	doc.Date = doc.Date.UTC()
	doc.Sessions[0].Start = doc.Sessions[0].Start.In(time.FixedZone("UTC+5", 5*60*60))
	doc.Sessions[0].End = doc.Sessions[0].End.In(time.FixedZone("UTC+5", 5*60*60))
	second := mustBuild(t, doc, testOptions(ProfileAll))
	if !bytes.Equal(first, second) {
		t.Fatal("the same instants and canonical quantity produced different packages")
	}
	_, contents, _ := zipEntries(t, first)
	if !bytes.Contains(contents[edoXMLName], []byte(`КолТов="1.5"`)) {
		t.Fatal("quantity was not canonicalized to 1.5")
	}
}
