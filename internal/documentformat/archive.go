package documentformat

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const (
	manifestName          = "manifest.json"
	validationName        = "validation.json"
	readmeName            = "README.txt"
	invoicePDFName        = "documents/invoice.pdf"
	actPDFName            = "documents/act.pdf"
	sessionsCSVName       = "documents/sessions.csv"
	oneCXMLName           = "1c/enterprisedata.xml"
	edoXMLName            = "edo/upd-970-5.03.xml"
	manifestCommentPrefix = "paratrack-manifest-sha256="
)

var fixedZipTime = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)

type manifest struct {
	Format    string            `json:"format"`
	Version   int               `json:"version"`
	Profile   Profile           `json:"profile"`
	Document  manifestDocument  `json:"document"`
	Signature manifestSignature `json:"signature"`
	Entries   []manifestEntry   `json:"entries"`
}

type manifestDocument struct {
	Number   string `json:"number"`
	Date     string `json:"date"`
	Status   string `json:"status"`
	Currency string `json:"currency"`
}

type manifestSignature struct {
	Status string `json:"status"`
	Signed bool   `json:"signed"`
}

type manifestEntry struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

type validationReport struct {
	Format          string              `json:"format"`
	Version         int                 `json:"version"`
	Profile         Profile             `json:"profile"`
	Scope           string              `json:"scope"`
	Document        validationDocument  `json:"document"`
	Totals          validationTotals    `json:"totals"`
	Sessions        validationSessions  `json:"sessions"`
	BusinessRules   validationBusiness  `json:"business_rules"`
	Signature       validationSignature `json:"signature"`
	ExternalImports validationImports   `json:"external_imports"`
	XSD             validationXSD       `json:"xsd"`
	ZIPTimestamp    string              `json:"zip_timestamp"`
	Limitations     []string            `json:"limitations"`
}

type validationDocument struct {
	Number   string `json:"number"`
	Date     string `json:"date"`
	Status   string `json:"status"`
	Currency string `json:"currency"`
}

type validationTotals struct {
	LineCount   int    `json:"line_count"`
	AmountCents int64  `json:"amount_cents"`
	Amount      string `json:"amount"`
	NetCents    int64  `json:"net_cents"`
	Net         string `json:"net"`
	VATCents    int64  `json:"vat_cents"`
	VAT         string `json:"vat"`
	VATRate     string `json:"vat_rate"`
}

type validationSessions struct {
	Count   int   `json:"count"`
	Seconds int64 `json:"seconds"`
}

type validationBusiness struct {
	Valid  bool     `json:"valid"`
	Checks []string `json:"checks"`
}

type validationSignature struct {
	Status string `json:"status"`
	Signed bool   `json:"signed"`
	Detail string `json:"detail"`
}

type validationImports struct {
	OneC validationImport `json:"1c"`
	EDO  validationImport `json:"edo"`
}

type validationImport struct {
	Required bool   `json:"required"`
	Enabled  bool   `json:"enabled"`
	Status   string `json:"status"`
	Detail   string `json:"detail"`
}

type validationXSD struct {
	OneC validationSchema `json:"1c"`
	EDO  validationSchema `json:"edo"`
}

type validationSchema struct {
	Status                string   `json:"status"`
	Schema                string   `json:"schema,omitempty"`
	FullEnvelopeValidated bool     `json:"full_envelope_validated"`
	SchematronValidated   bool     `json:"schematron_validated"`
	Limitations           []string `json:"limitations,omitempty"`
}

func buildPayloads(doc checkedDocument, opts Options) (map[string][]byte, error) {
	payloads := map[string][]byte{}
	csvData, err := buildSessionsCSV(doc)
	if err != nil {
		return nil, fmt.Errorf("build sessions CSV: %w", err)
	}
	payloads[sessionsCSVName] = csvData
	if profileIncludes1C(opts.Profile) {
		data, err := buildOneCXML(doc)
		if err != nil {
			return nil, err
		}
		payloads[oneCXMLName] = data
	}
	if profileIncludesEDO(opts.Profile) {
		data, err := buildEDOXML(doc)
		if err != nil {
			return nil, err
		}
		payloads[edoXMLName] = data
	}
	return payloads, nil
}

func buildArchive(doc checkedDocument, opts Options, payloads map[string][]byte) ([]byte, error) {
	validationData, err := buildValidationJSON(doc, opts)
	if err != nil {
		return nil, err
	}
	payloads[validationName] = validationData
	payloads[readmeName] = buildREADME(doc, opts)
	payloads[invoicePDFName] = opts.InvoicePDF
	payloads[actPDFName] = opts.ActPDF

	names := packageEntryNames(opts.Profile)
	manifestData, err := buildManifest(doc, opts, names, payloads)
	if err != nil {
		return nil, err
	}
	payloads[manifestName] = manifestData

	var buffer bytes.Buffer
	writer := zip.NewWriter(&buffer)
	for _, name := range names {
		data, exists := payloads[name]
		if !exists {
			return nil, fmt.Errorf("%w: missing built entry %q", ErrInvalidArchive, name)
		}
		header := &zip.FileHeader{
			Name:           name,
			Method:         zip.Deflate,
			Modified:       fixedZipTime,
			CreatorVersion: 3<<8 | 20,
		}
		header.SetMode(0644)
		entry, err := writer.CreateHeader(header)
		if err != nil {
			return nil, err
		}
		if _, err := entry.Write(data); err != nil {
			return nil, err
		}
	}
	if err := writer.SetComment(manifestCommentPrefix + sha256Hex(manifestData)); err != nil {
		return nil, err
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	if buffer.Len() > maxPackageLen {
		return nil, fmt.Errorf("%w: built package exceeds %d bytes", ErrInvalidArchive, maxPackageLen)
	}
	return buffer.Bytes(), nil
}

func packageEntryNames(profile Profile) []string {
	names := []string{manifestName, validationName, readmeName, invoicePDFName, actPDFName, sessionsCSVName}
	if profileIncludes1C(profile) {
		names = append(names, oneCXMLName)
	}
	if profileIncludesEDO(profile) {
		names = append(names, edoXMLName)
	}
	return names
}

func buildManifest(doc checkedDocument, opts Options, names []string, payloads map[string][]byte) ([]byte, error) {
	manifestData := manifest{
		Format:  formatName,
		Version: formatVersion,
		Profile: opts.Profile,
		Document: manifestDocument{
			Number: doc.Number, Date: documentDay(doc.DateUTC).Format("2006-01-02"), Status: doc.Status, Currency: doc.Currency,
		},
		Signature: manifestSignature{Status: "unsigned", Signed: false},
		Entries:   make([]manifestEntry, 0, len(names)-1),
	}
	for _, name := range names {
		if name == manifestName {
			continue
		}
		data, exists := payloads[name]
		if !exists {
			return nil, fmt.Errorf("%w: missing payload %q", ErrInvalidArchive, name)
		}
		manifestData.Entries = append(manifestData.Entries, manifestEntry{Path: name, Size: int64(len(data)), SHA256: sha256Hex(data)})
	}
	return marshalJSON(manifestData)
}

func buildValidationJSON(doc checkedDocument, opts Options) ([]byte, error) {
	oneCRequired, edoRequired := profileIncludes1C(opts.Profile), profileIncludesEDO(opts.Profile)
	report := validationReport{
		Format:  formatName,
		Version: formatVersion,
		Profile: opts.Profile,
		Scope:   "document format and integrity only; no authorization or workspace decision",
		Document: validationDocument{
			Number: doc.Number, Date: documentDay(doc.DateUTC).Format("2006-01-02"), Status: doc.Status, Currency: doc.Currency,
		},
		Totals: validationTotals{
			LineCount: len(doc.Lines), AmountCents: doc.TotalCents, Amount: formatCents(doc.TotalCents),
			NetCents: doc.NetCents, Net: formatCents(doc.NetCents), VATCents: doc.VATCents, VAT: formatCents(doc.VATCents),
			VATRate: formatBasisPoints(doc.VATRateBasisPoints),
		},
		Sessions: validationSessions{Count: len(doc.Sessions), Seconds: doc.TotalSeconds},
		BusinessRules: validationBusiness{Valid: true, Checks: []string{
			"required fields and XML 1.0 text",
			"status and currency shape",
			"INN and KPP shape",
			"positive exact quantities and integer-cent amounts",
			"overflow-checked line and session totals",
			"tax-inclusive VAT rounded half up per line",
			"whole-second sessions no longer than their wall-clock intervals",
			"CSV formula neutralization",
			"PDF header",
		}},
		Signature: validationSignature{
			Status: "unsigned", Signed: false,
			Detail: "No signature is included. SHA-256 hashes detect changes but do not authenticate the sender.",
		},
		ExternalImports: validationImports{
			OneC: validationImport{Required: oneCRequired, Enabled: opts.ImportGates.OneC, Status: "not_imported", Detail: "External 1C mapping and import remain operator-controlled."},
			EDO:  validationImport{Required: edoRequired, Enabled: opts.ImportGates.EDO, Status: "not_imported", Detail: "External EDO signing, transport, and import remain operator-controlled."},
		},
		XSD: validationXSD{
			OneC: validationSchema{Status: "not_requested", FullEnvelopeValidated: false},
			EDO:  validationSchema{Status: "not_requested", FullEnvelopeValidated: false, SchematronValidated: false},
		},
		ZIPTimestamp: fixedZipTime.Format(time.RFC3339),
		Limitations:  packageLimitations(opts.Profile),
	}
	if oneCRequired {
		report.XSD.OneC = validationSchema{
			Status: "passed", Schema: "EnterpriseData 1.21 object subset", FullEnvelopeValidated: false,
			Limitations: []string{
				"The official Exchange/Message schema was not supplied, so the EnterpriseData envelope is not validated.",
				"The object subset substitutes an empty Message Object base and xs:string for Ref.",
				"Permissive xs:any wildcards are removed to satisfy the pure-Go validator's UPA checks; named official elements and facets are validated.",
				"1C service unit price is rounded to cents; the line amount is authoritative when quantity times rounded price differs.",
				"Neutral parties are represented as legal entities; external 1C mapping is still required.",
			},
		}
	}
	if edoRequired {
		report.XSD.EDO = validationSchema{
			Status: "passed", Schema: "ON_NSCHFDOPPR 5.03", FullEnvelopeValidated: true, SchematronValidated: false,
			Limitations: []string{
				"XSD validation does not execute the official Schematron or provider-specific rules.",
				"The signatory is an explicit unsigned placeholder and must be replaced by an external signing process.",
				"ИдФайл matches the fixed packaged filename and is not globally unique.",
				"The EDO profile supports Russian legal entities with 10-digit INN and a textual address.",
				"paratrack-* information fields are extensions; provider-specific mapping is external.",
			},
		}
	}
	return marshalJSON(report)
}

func packageLimitations(profile Profile) []string {
	limitations := []string{
		"The package is unsigned; hashes provide integrity checking, not sender authenticity.",
		"PDF bytes are checked for the %PDF- header only and are not parsed or compared with document data.",
		"INN and KPP are shape-checked only; checksums and registry validity are not checked.",
		"Document and session timestamps are normalized to UTC; the invoice date uses its UTC calendar day.",
	}
	if profileIncludes1C(profile) {
		limitations = append(limitations,
			"1C validation covers the official object subset, not the Exchange/Message envelope or a live 1C import.",
			"1C service unit price is rounded to cents; the line amount is authoritative.",
		)
	}
	if profileIncludesEDO(profile) {
		limitations = append(limitations,
			"EDO validation covers XSD only; Schematron, provider rules, signing, and transport are external.",
			"The EDO signatory is an unsigned placeholder and the fixed file identifier is not globally unique.",
		)
	}
	return limitations
}

func buildREADME(doc checkedDocument, opts Options) []byte {
	text := fmt.Sprintf(`paratrack invoice exchange package
Invoice: %s
Date: %s
Status: %s
Currency: %s
Profile: %s
Signature: unsigned

Integrity
- manifest.json lists every payload entry in fixed ZIP order with its byte size and SHA-256.
- manifest.json cannot hash itself; its SHA-256 is stored in the ZIP comment as %s<hash>.
- Verify the package with documentformat.Verify or documentformat.VerifyFile before import.
- ZIP entry timestamps are fixed at 1980-01-01T00:00:00Z. There is no generation timestamp.

External gates
- 1C import gate: %t
- EDO import gate: %t
A gate is an explicit operator acknowledgement, not application authorization and not proof of import.

Sessions CSV
- Russian Excel dialect: UTF-8 BOM, semicolon separator, DD.MM.YYYY, decimal comma.
- Cells that could be read as spreadsheet formulas are prefixed with an apostrophe.

Limitations
- %s
`, doc.Number, documentDay(doc.DateUTC).Format("2006-01-02"), doc.Status, doc.Currency, opts.Profile,
		manifestCommentPrefix, opts.ImportGates.OneC, opts.ImportGates.EDO,
		strings.Join(packageLimitations(opts.Profile), "\n- "))
	return []byte(text)
}

func marshalJSON(value any) ([]byte, error) {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}
