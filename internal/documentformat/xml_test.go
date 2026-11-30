package documentformat

import (
	"bytes"
	"encoding/xml"
	"errors"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestOneCXMLParsingAndBusinessValues(t *testing.T) {
	data := mustBuild(t, testDocument(), testOptions(Profile1C))
	_, contents, _ := zipEntries(t, data)
	raw := contents[oneCXMLName]
	var envelope struct {
		XMLName  xml.Name
		Document struct {
			XMLName    xml.Name
			Type       string `xml:"http://www.w3.org/2001/XMLSchema-instance type,attr"`
			Properties struct {
				Number       string `xml:"Номер"`
				Date         string `xml:"Дата"`
				Organization struct {
					Name string `xml:"Наименование"`
					INN  string `xml:"ИНН"`
				} `xml:"Организация"`
			} `xml:"КлючевыеСвойства"`
			Amount       string `xml:"Сумма"`
			Counterparty struct {
				INN string `xml:"ИНН"`
			} `xml:"Контрагент"`
			Settlement struct {
				Contract struct {
					Name string `xml:"Наименование"`
				} `xml:"Договор"`
			} `xml:"ДанныеВзаиморасчетов"`
			Services struct {
				Lines []struct {
					Number   string `xml:"НомерСтрокиДокумента"`
					Quantity string `xml:"Количество"`
					Amount   string `xml:"Сумма"`
					Price    string `xml:"Цена"`
					VAT      string `xml:"СуммаНДС"`
					Content  string `xml:"Содержание"`
				} `xml:"Строка"`
			} `xml:"Услуги"`
			Extra struct {
				Status string `xml:"Статус"`
				Seller struct {
					Address string `xml:"Адрес"`
					Details string `xml:"Реквизиты"`
				} `xml:"Продавец"`
			} `xml:"ПараТракСведения"`
		} `xml:"Документ"`
	}
	if err := xml.Unmarshal(raw, &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.XMLName.Space != messageNamespace || envelope.XMLName.Local != "EnterpriseData" {
		t.Fatalf("root = %v, want Message:EnterpriseData", envelope.XMLName)
	}
	if envelope.Document.XMLName.Space != messageNamespace || envelope.Document.XMLName.Local != "Документ" {
		t.Fatalf("document = %v, want Message:Документ", envelope.Document.XMLName)
	}
	if envelope.Document.Type != "tns:Документ.РеализацияТоваровУслуг" {
		t.Fatalf("xsi:type = %q", envelope.Document.Type)
	}
	if envelope.Document.Properties.Number != "INV-2026-018" || envelope.Document.Properties.Date != "2026-11-18T00:00:00Z" {
		t.Fatalf("document properties = %+v", envelope.Document.Properties)
	}
	if envelope.Document.Properties.Organization.INN != "7707083893" || envelope.Document.Counterparty.INN != "7736050003" {
		t.Fatal("party INNs were not preserved")
	}
	if envelope.Document.Amount != "223.45" || len(envelope.Document.Services.Lines) != 2 {
		t.Fatalf("amount or lines = %q / %d", envelope.Document.Amount, len(envelope.Document.Services.Lines))
	}
	first := envelope.Document.Services.Lines[0]
	if first.Quantity != "1.5" || first.Amount != "123.45" || first.Price != "82.30" || first.VAT != "20.58" || first.Content != "Разработка сайта" {
		t.Fatalf("first line = %+v", first)
	}
	if envelope.Document.Settlement.Contract.Name != "Договор № 12 от 01.11.2026" {
		t.Fatal("contract was not preserved")
	}
	if envelope.Document.Extra.Status != StatusSent || envelope.Document.Extra.Seller.Details != "ОГРН 1027700132195\nр/с 40702810900000000001" {
		t.Fatalf("custom details = %+v", envelope.Document.Extra)
	}
}

func TestEDOXMLParsingAndBusinessValues(t *testing.T) {
	data := mustBuild(t, testDocument(), testOptions(ProfileEDO))
	_, contents, _ := zipEntries(t, data)
	var file edoFile
	if err := xml.Unmarshal(contents[edoXMLName], &file); err != nil {
		t.Fatal(err)
	}
	if file.XMLName.Local != "Файл" || file.XMLName.Space != "" || file.FormatVersion != "5.03" || file.IDFile != "upd-970-5.03.xml" {
		t.Fatalf("EDO root = %+v", file)
	}
	if file.Document.Function != "СЧФДОП" || file.Document.KND != "1115131" || file.Document.InfoTime != "00.00.00" {
		t.Fatalf("EDO document attributes = %+v", file.Document)
	}
	if file.Document.Invoice.Number != "INV-2026-018" || file.Document.Invoice.Date != "18.11.2026" {
		t.Fatalf("invoice = %+v", file.Document.Invoice)
	}
	if file.Document.Transfer.Operation.Text != "Услуги оказаны" || len(file.Document.Transfer.Operation.Basis) != 1 || file.Document.Transfer.Operation.Basis[0].Name != "Договор" {
		t.Fatalf("transfer section = %+v", file.Document.Transfer)
	}
	if file.Document.Invoice.Seller.Identity.LegalEntity.INN != "7707083893" || file.Document.Invoice.Buyer.Identity.LegalEntity.KPP != "773601001" {
		t.Fatal("EDO party requisites were not preserved")
	}
	if file.Document.Invoice.Currency.Code != "643" || file.Document.Invoice.Currency.Name != "Российский рубль" {
		t.Fatalf("currency = %+v", file.Document.Invoice.Currency)
	}
	if len(file.Document.Table.Lines) != 2 {
		t.Fatalf("EDO line count = %d", len(file.Document.Table.Lines))
	}
	first := file.Document.Table.Lines[0]
	if first.Name != "Разработка сайта" || first.Quantity != "1.5" || first.Net != "102.87" || first.Gross != "123.45" || first.VATRate != "20%" {
		t.Fatalf("first EDO line = %+v", first)
	}
	if first.VAT.Amount == nil || *first.VAT.Amount != "20.58" {
		t.Fatalf("first EDO VAT = %+v", first.VAT)
	}
	if file.Document.Table.Total.Net != "186.20" || file.Document.Table.Total.Gross != "223.45" || file.Document.Table.Total.VAT.Amount == nil || *file.Document.Table.Total.VAT.Amount != "37.25" {
		t.Fatalf("EDO totals = %+v", file.Document.Table.Total)
	}
	if file.Document.Signer.Person.Family != "НЕ ПОДПИСАН" || file.Document.Signer.Details == "" {
		t.Fatalf("EDO signer placeholder = %+v", file.Document.Signer)
	}
}

func TestXMLValidationRejectsInvalidValues(t *testing.T) {
	data := mustBuild(t, testDocument(), testOptions(ProfileAll))
	_, contents, _ := zipEntries(t, data)
	edoInvalid := bytes.Replace(contents[edoXMLName], []byte(`КолТов="1.5"`), []byte(`КолТов="0"`), 1)
	if bytes.Equal(edoInvalid, contents[edoXMLName]) {
		t.Fatal("test did not find the EDO quantity")
	}
	if err := validateEDOXML(edoInvalid); !errors.Is(err, ErrSchema) {
		t.Fatalf("EDO invalid quantity error = %v, want ErrSchema", err)
	}

	object := oneCObjectFromEnvelope(t, contents[oneCXMLName])
	objectInvalid := bytes.Replace(object, []byte("<tns:Сумма>223.45</tns:Сумма>"), []byte("<tns:Сумма>not-decimal</tns:Сумма>"), 1)
	if bytes.Equal(objectInvalid, object) {
		t.Fatal("test did not find the 1C amount")
	}
	if err := validateOneCObject(objectInvalid); !errors.Is(err, ErrSchema) {
		t.Fatalf("1C invalid amount error = %v, want ErrSchema", err)
	}
}

func TestXMLSpecialCharactersRoundTrip(t *testing.T) {
	doc := testDocument()
	doc.Lines[0].Label = `A & B < C > D "quoted"`
	doc.Seller.RawDetails = "line one & <two>\nline three"
	data := mustBuild(t, doc, testOptions(ProfileAll))
	_, contents, _ := zipEntries(t, data)
	if !bytes.Contains(contents[oneCXMLName], []byte("A &amp; B &lt; C &gt; D")) {
		t.Fatal("1C XML did not escape the line label")
	}
	var file edoFile
	if err := xml.Unmarshal(contents[edoXMLName], &file); err != nil {
		t.Fatal(err)
	}
	if file.Document.Table.Lines[0].Name != doc.Lines[0].Label {
		t.Fatalf("EDO label = %q, want %q", file.Document.Table.Lines[0].Name, doc.Lines[0].Label)
	}
	foundDetails := false
	for _, field := range file.Document.Invoice.Info.Fields {
		if field.ID == "paratrack-seller-details" {
			foundDetails = field.Value == doc.Seller.RawDetails
		}
	}
	if !foundDetails {
		t.Fatal("EDO raw details did not round-trip")
	}
}

func TestVendoredSchemasAreUTF8(t *testing.T) {
	for name, data := range map[string][]byte{"EnterpriseData1_21.xsd": enterpriseDataSchema, "ON_NSCHFDOPPR.xsd": edoSchema} {
		if !utf8.Valid(data) {
			t.Errorf("%s is not valid UTF-8", name)
		}
		if name == "ON_NSCHFDOPPR.xsd" && !bytes.Contains(data, []byte(`encoding="UTF-8"`)) {
			t.Errorf("%s does not declare UTF-8", name)
		}
	}
}

func TestEnterpriseDataSchemaSubsetIsExplicitAboutItsLimits(t *testing.T) {
	subset, err := deriveEnterpriseDataObjectSchema()
	if err != nil {
		t.Fatal(err)
	}
	text := string(subset)
	if strings.Contains(text, "Exchange/Message") || strings.Contains(text, "ns1:") {
		t.Fatal("subset must not claim to include the external Message schema")
	}
	if !strings.Contains(text, `<xs:complexType name="Object">`) {
		t.Fatal("subset must expose its local Object substitution")
	}
	if strings.Contains(text, "<xs:any ") {
		t.Fatal("subset must not contain the wildcards removed for UPA")
	}
	if !strings.Contains(text, "Документ.РеализацияТоваровУслуг") || !strings.Contains(text, "ПараТракСведения") {
		t.Fatal("subset is missing the invoice object or its explicit extension")
	}
}

func oneCObjectFromEnvelope(t *testing.T, envelope []byte) []byte {
	t.Helper()
	documentStart := bytes.Index(envelope, []byte(`<Документ xsi:type="tns:Документ.РеализацияТоваровУслуг">`))
	if documentStart < 0 {
		t.Fatal("1C document start not found")
	}
	bodyStart := documentStart + len(`<Документ xsi:type="tns:Документ.РеализацияТоваровУслуг">`)
	bodyEnd := bytes.LastIndex(envelope, []byte(`</Документ>`))
	if bodyEnd < bodyStart {
		t.Fatal("1C document end not found")
	}
	var object bytes.Buffer
	object.WriteString(`<tns:РеализацияТоваровУслуг xmlns:tns="`)
	object.WriteString(enterpriseDataNamespace)
	object.WriteString(`">`)
	object.Write(envelope[bodyStart:bodyEnd])
	object.WriteString(`</tns:РеализацияТоваровУслуг>`)
	return object.Bytes()
}
