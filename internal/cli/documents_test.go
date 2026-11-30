package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aa-blinov/paratrack/internal/documentformat"
)

func TestDocumentsVerifyAcceptsAnUntamperedPackage(t *testing.T) {
	archive := documentTestArchive(t)
	path := filepath.Join(t.TempDir(), "invoice-exchange.zip")
	if err := os.WriteFile(path, archive, 0600); err != nil {
		t.Fatal(err)
	}
	rt := NewRuntime(nil, &bytes.Buffer{}, &bytes.Buffer{})
	if err := runDocumentsVerify(rt, []string{"verify", path}); err != nil {
		t.Fatalf("verify: %v", err)
	}
	if !bytes.Contains(rt.Out.(*bytes.Buffer).Bytes(), []byte("OK:")) {
		t.Fatalf("output = %q", rt.Out.(*bytes.Buffer).String())
	}
}

func TestDocumentsVerifyRejectsTampering(t *testing.T) {
	archive := documentTestArchive(t)
	archive[len(archive)-1] ^= 0xff
	path := filepath.Join(t.TempDir(), "tampered.zip")
	if err := os.WriteFile(path, archive, 0600); err != nil {
		t.Fatal(err)
	}
	rt := NewRuntime(nil, &bytes.Buffer{}, &bytes.Buffer{})
	if err := runDocumentsVerify(rt, []string{"verify", path}); err == nil {
		t.Fatal("tampered package was accepted")
	}
}

func documentTestArchive(t *testing.T) []byte {
	t.Helper()
	doc := documentformat.Document{
		Number: "INV-2026-001", Date: time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC), Status: documentformat.StatusSent, Currency: "RUB",
		Seller:   documentformat.Party{Name: "Seller", INN: "7707083893"},
		Buyer:    documentformat.Party{Name: "Buyer", INN: "7736050003"},
		Contract: "Договор №1", Lines: []documentformat.Line{{Label: "Услуга", Quantity: "1", AmountCents: 12000}},
	}
	archive, err := documentformat.Build(doc, documentformat.Options{
		Profile: documentformat.Profile1C, InvoicePDF: []byte("%PDF-1.4\n"), ActPDF: []byte("%PDF-1.4\n"),
		ImportGates: documentformat.ImportGates{OneC: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	return archive
}
