package documentformat

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testDocument() Document {
	return Document{
		Number:   "INV-2026-018",
		Date:     time.Date(2026, 11, 18, 15, 30, 0, 0, time.FixedZone("MSK", 3*60*60)),
		Status:   StatusSent,
		Currency: "RUB",
		Seller: Party{
			Name: "ООО «Ромашка»", INN: "7707083893", KPP: "770701001",
			Address: "Москва, ул. Цветочная, 1", RawDetails: "ОГРН 1027700132195\nр/с 40702810900000000001",
		},
		Buyer: Party{
			Name: "ООО «Лютик»", INN: "7736050003", KPP: "773601001",
			Address: "Москва, ул. Лесная, 2", RawDetails: "ОГРН 1037736025601",
		},
		Contract:           "Договор № 12 от 01.11.2026",
		VATRateBasisPoints: 2000,
		Lines: []Line{
			{Label: "Разработка сайта", Quantity: "1.5", AmountCents: 12345},
			{Label: "Консультация", Quantity: "2", AmountCents: 10000},
		},
		Sessions: []Session{
			{
				Start: time.Date(2026, 11, 16, 10, 0, 0, 0, time.UTC),
				End:   time.Date(2026, 11, 16, 11, 30, 0, 0, time.UTC), Person: "Анна",
				Project: "Сайт", Activity: "Вёрстка", Seconds: 5400,
			},
		},
	}
}

func testOptions(profile Profile) Options {
	return Options{
		Profile:     profile,
		InvoicePDF:  []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n%%EOF\n"),
		ActPDF:      []byte("%PDF-1.7\n2 0 obj\n<<>>\nendobj\n%%EOF\n"),
		ImportGates: ImportGates{OneC: true, EDO: true},
	}
}

func mustBuild(t *testing.T, doc Document, opts Options) []byte {
	t.Helper()
	data, err := Build(doc, opts)
	if err != nil {
		t.Fatalf("Build() error: %v", err)
	}
	return data
}

func zipEntries(t *testing.T, data []byte) (*zip.Reader, map[string][]byte, []string) {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	contents := make(map[string][]byte, len(reader.File))
	names := make([]string, 0, len(reader.File))
	for _, file := range reader.File {
		raw, err := file.Open()
		if err != nil {
			t.Fatal(err)
		}
		contents[file.Name], err = io.ReadAll(raw)
		if err != nil {
			t.Fatal(err)
		}
		if err := raw.Close(); err != nil {
			t.Fatal(err)
		}
		names = append(names, file.Name)
	}
	return reader, contents, names
}

func decodeManifest(t *testing.T, contents map[string][]byte) manifest {
	t.Helper()
	var decoded manifest
	if err := json.Unmarshal(contents[manifestName], &decoded); err != nil {
		t.Fatal(err)
	}
	return decoded
}

func TestBuildDeterministicAndVerifiable(t *testing.T) {
	doc, opts := testDocument(), testOptions(ProfileAll)
	first := mustBuild(t, doc, opts)
	second := mustBuild(t, doc, opts)
	if !bytes.Equal(first, second) {
		t.Fatal("identical inputs produced different ZIP bytes")
	}
	if err := Verify(first); err != nil {
		t.Fatalf("Verify() rejected a fresh package: %v", err)
	}

	reader, contents, names := zipEntries(t, first)
	wantNames := []string{
		manifestName, validationName, readmeName, invoicePDFName, actPDFName,
		sessionsCSVName, oneCXMLName, edoXMLName,
	}
	if strings.Join(names, "|") != strings.Join(wantNames, "|") {
		t.Fatalf("entry order = %v, want %v", names, wantNames)
	}
	for _, file := range reader.File {
		if !file.Modified.Equal(fixedZipTime) {
			t.Errorf("entry %s timestamp = %v, want %v", file.Name, file.Modified, fixedZipTime)
		}
		if file.Mode().Perm() != 0644 {
			t.Errorf("entry %s mode = %o, want 644", file.Name, file.Mode().Perm())
		}
	}
	manifestData := decodeManifest(t, contents)
	sum := sha256.Sum256(contents[manifestName])
	if reader.Comment != manifestCommentPrefix+hex.EncodeToString(sum[:]) {
		t.Fatalf("ZIP comment = %q, want manifest hash", reader.Comment)
	}
	if len(manifestData.Entries) != len(names)-1 {
		t.Fatalf("manifest has %d entries, want %d", len(manifestData.Entries), len(names)-1)
	}
	for i, entry := range manifestData.Entries {
		if entry.Path != names[i+1] {
			t.Errorf("manifest entry %d = %s, want %s", i, entry.Path, names[i+1])
		}
		data := contents[entry.Path]
		if entry.Size != int64(len(data)) {
			t.Errorf("manifest size for %s = %d, want %d", entry.Path, entry.Size, len(data))
		}
		sum := sha256.Sum256(data)
		if entry.SHA256 != hex.EncodeToString(sum[:]) {
			t.Errorf("manifest hash for %s does not match its bytes", entry.Path)
		}
	}
	if strings.Contains(string(contents[manifestName]), "generated_at") {
		t.Fatal("manifest must not contain a generation timestamp")
	}
	var report validationReport
	if err := json.Unmarshal(contents[validationName], &report); err != nil {
		t.Fatal(err)
	}
	if report.Signature.Status != "unsigned" || report.Signature.Signed {
		t.Fatalf("signature report = %+v, want unsigned", report.Signature)
	}
	if !report.BusinessRules.Valid {
		t.Fatal("business rules report is not valid")
	}
	if !report.ExternalImports.OneC.Required || !report.ExternalImports.OneC.Enabled || report.ExternalImports.OneC.Status != "not_imported" {
		t.Fatalf("1C external import report = %+v", report.ExternalImports.OneC)
	}
	if !report.ExternalImports.EDO.Required || !report.ExternalImports.EDO.Enabled || report.ExternalImports.EDO.Status != "not_imported" {
		t.Fatalf("EDO external import report = %+v", report.ExternalImports.EDO)
	}
	if report.XSD.OneC.Status != "passed" || report.XSD.OneC.FullEnvelopeValidated {
		t.Fatalf("1C XSD report = %+v", report.XSD.OneC)
	}
	if report.XSD.EDO.Status != "passed" || report.XSD.EDO.SchematronValidated {
		t.Fatalf("EDO XSD report = %+v", report.XSD.EDO)
	}
	limitations := strings.Join(report.Limitations, "\n")
	if !strings.Contains(limitations, "Exchange/Message envelope") || !strings.Contains(limitations, "Schematron") {
		t.Fatalf("validation.json does not state the external schema limitations: %s", limitations)
	}
}

func TestProfilesAndExternalImportGates(t *testing.T) {
	for _, test := range []struct {
		profile Profile
		wantXML []string
	}{
		{Profile1C, []string{oneCXMLName}},
		{ProfileEDO, []string{edoXMLName}},
		{ProfileAll, []string{oneCXMLName, edoXMLName}},
	} {
		t.Run(string(test.profile), func(t *testing.T) {
			data := mustBuild(t, testDocument(), testOptions(test.profile))
			_, contents, _ := zipEntries(t, data)
			for _, name := range []string{oneCXMLName, edoXMLName} {
				found := false
				for _, want := range test.wantXML {
					found = found || name == want
				}
				if _, exists := contents[name]; exists != found {
					t.Errorf("entry %s present = %v, want %v", name, exists, found)
				}
			}
			readme := string(contents[readmeName])
			if strings.Contains(readme, "%!") {
				t.Fatalf("README contains a formatting error: %s", readme)
			}
			if strings.Contains(readme, "1C validation") != (test.profile == Profile1C || test.profile == ProfileAll) {
				t.Fatalf("README has irrelevant or missing 1C limitations: %s", readme)
			}
			if strings.Contains(readme, "EDO validation") != (test.profile == ProfileEDO || test.profile == ProfileAll) {
				t.Fatalf("README has irrelevant or missing EDO limitations: %s", readme)
			}
		})
	}

	opts := testOptions(Profile1C)
	opts.ImportGates.OneC = false
	if _, err := Build(testDocument(), opts); !errors.Is(err, ErrImportGate) {
		t.Fatalf("disabled 1C gate error = %v, want ErrImportGate", err)
	}
	opts = testOptions(ProfileEDO)
	opts.ImportGates.EDO = false
	if _, err := Build(testDocument(), opts); !errors.Is(err, ErrImportGate) {
		t.Fatalf("disabled EDO gate error = %v, want ErrImportGate", err)
	}
}

func TestFormatErrorsDoNotDependOnAuthorization(t *testing.T) {
	doc := testDocument()
	doc.Seller.INN = "not-an-inn"
	opts := testOptions(ProfileAll)
	opts.ImportGates.OneC = false
	opts.ImportGates.EDO = false
	_, err := Build(doc, opts)
	if !errors.Is(err, ErrInvalidDocument) {
		t.Fatalf("error = %v, want a document-format error before import gates", err)
	}
	if errors.Is(err, ErrImportGate) {
		t.Fatalf("format error was incorrectly reported as an import gate: %v", err)
	}
	var fieldError *FieldError
	if !errors.As(err, &fieldError) || fieldError.Field != "seller.inn" {
		t.Fatalf("error = %v, want seller.inn FieldError", err)
	}
}

func TestInvalidProfileAndPDF(t *testing.T) {
	if _, err := Build(testDocument(), testOptions(Profile("unknown"))); !errors.Is(err, ErrInvalidProfile) {
		t.Fatalf("profile error = %v, want ErrInvalidProfile", err)
	}
	opts := testOptions(ProfileEDO)
	opts.InvoicePDF = []byte("not a pdf")
	if _, err := Build(testDocument(), opts); !errors.Is(err, ErrInvalidPDF) {
		t.Fatalf("PDF error = %v, want ErrInvalidPDF", err)
	}
}

func TestVerifyFile(t *testing.T) {
	data := mustBuild(t, testDocument(), testOptions(ProfileEDO))
	path := filepath.Join(t.TempDir(), "invoice.zip")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := VerifyFile(path); err != nil {
		t.Fatalf("VerifyFile() rejected a fresh package: %v", err)
	}
	if err := VerifyFile(filepath.Join(t.TempDir(), "missing.zip")); err == nil {
		t.Fatal("VerifyFile() accepted a missing file")
	}
}
