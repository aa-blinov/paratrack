package documentformat

import (
	"bytes"
	_ "embed"
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/jacoelho/xsd"
)

const (
	enterpriseDataNamespace = "http://v8.1c.ru/edi/edi_stnd/EnterpriseData/1.21"
	messageNamespace        = "http://www.1c.ru/SSL/Exchange/Message"
	xsiNamespace            = "http://www.w3.org/2001/XMLSchema-instance"
)

//go:embed schemas/EnterpriseData1_21.xsd
var enterpriseDataSchema []byte

//go:embed schemas/ON_NSCHFDOPPR.xsd
var edoSchema []byte

var (
	oneCEngine       = sync.OnceValues(compileOneCEngine)
	edoEngine        = sync.OnceValues(compileEDOEngine)
	xsdAnyElement    = regexp.MustCompile(`<xs:any\b[^>]*/>`)
	xsdTypeReference = regexp.MustCompile(`\btns:([\p{L}\p{N}_.-]+)`)
)

const customEnterpriseDataTypes = `
<xs:element name="ПараТракСведения">
  <xs:complexType>
    <xs:sequence>
      <xs:element name="Статус" type="xs:string"/>
      <xs:element name="Продавец" type="tns:ПараТракСторона"/>
      <xs:element name="Покупатель" type="tns:ПараТракСторона"/>
      <xs:element name="Договор" type="xs:string"/>
    </xs:sequence>
  </xs:complexType>
</xs:element>
<xs:complexType name="ПараТракСторона">
  <xs:sequence>
    <xs:element name="Адрес" type="xs:string" minOccurs="0"/>
    <xs:element name="Реквизиты" type="xs:string" minOccurs="0"/>
  </xs:sequence>
</xs:complexType>
`

func compileOneCEngine() (*xsd.Engine, error) {
	subset, err := deriveEnterpriseDataObjectSchema()
	if err != nil {
		return nil, fmt.Errorf("%w: derive EnterpriseData object schema: %v", ErrSchema, err)
	}
	engine, err := xsd.Compile(xsd.Bytes("EnterpriseData1_21-object.xsd", subset))
	if err != nil {
		return nil, fmt.Errorf("%w: compile EnterpriseData object schema: %v", ErrSchema, err)
	}
	return engine, nil
}

func compileEDOEngine() (*xsd.Engine, error) {
	engine, err := xsd.Compile(xsd.Bytes("ON_NSCHFDOPPR.xsd", edoSchema))
	if err != nil {
		return nil, fmt.Errorf("%w: compile EDO schema: %v", ErrSchema, err)
	}
	return engine, nil
}

func validateOneCObject(data []byte) error {
	engine, err := oneCEngine()
	if err != nil {
		return err
	}
	if err := engine.Validate(bytes.NewReader(data)); err != nil {
		return fmt.Errorf("%w: EnterpriseData object: %v", ErrSchema, err)
	}
	return nil
}

func validateEDOXML(data []byte) error {
	engine, err := edoEngine()
	if err != nil {
		return err
	}
	if err := engine.Validate(bytes.NewReader(data)); err != nil {
		return fmt.Errorf("%w: EDO UPD: %v", ErrSchema, err)
	}
	return nil
}

// deriveEnterpriseDataObjectSchema keeps the official declarations needed by
// Документ.РеализацияТоваровУслуг. The official file imports the external
// Exchange/Message schema, so its Object base and Ref type cannot be compiled
// from the vendored source alone. This subset substitutes an empty local
// Object and xs:string for Ref, and removes permissive xs:any wildcards that
// the pure-Go validator rejects under XSD 1.0 UPA. Named official elements and
// facets remain intact. The Message envelope is deliberately not claimed as
// validated.
func deriveEnterpriseDataObjectSchema() ([]byte, error) {
	declarations, err := topLevelSchemaDeclarations(enterpriseDataSchema)
	if err != nil {
		return nil, err
	}
	rootType := "Документ.РеализацияТоваровУслуг"
	selected := map[string][]byte{}
	queue := []string{rootType}
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		if _, exists := selected[name]; exists {
			continue
		}
		declaration, exists := declarations[name]
		if !exists {
			return nil, fmt.Errorf("official schema is missing type %q", name)
		}
		selected[name] = declaration
		for _, match := range xsdTypeReference.FindAllStringSubmatch(string(declaration), -1) {
			dependency := match[1]
			if _, exists := declarations[dependency]; exists {
				queue = append(queue, dependency)
			}
		}
	}

	names := make([]string, 0, len(selected))
	for name := range selected {
		names = append(names, name)
	}
	sort.Strings(names)

	var schema strings.Builder
	schema.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	schema.WriteString(`<xs:schema xmlns:xs="http://www.w3.org/2001/XMLSchema" xmlns:tns="`)
	schema.WriteString(enterpriseDataNamespace)
	schema.WriteString(`" targetNamespace="`)
	schema.WriteString(enterpriseDataNamespace)
	schema.WriteString(`" elementFormDefault="qualified" attributeFormDefault="unqualified">`)
	schema.WriteString(`<xs:complexType name="Object"><xs:sequence/></xs:complexType>`)
	schema.WriteString(`<xs:element name="РеализацияТоваровУслуг" type="tns:Документ.РеализацияТоваровУслуг"/>`)
	schema.WriteString(customEnterpriseDataTypes)
	for _, name := range names {
		declaration := string(selected[name])
		declaration = strings.ReplaceAll(declaration, `base="ns1:Ref"`, `base="xs:string"`)
		declaration = strings.ReplaceAll(declaration, `base="ns1:Object"`, `base="tns:Object"`)
		declaration = xsdAnyElement.ReplaceAllString(declaration, "")
		if name == rootType {
			position := strings.LastIndex(declaration, `</xs:sequence>`)
			if position < 0 {
				return nil, fmt.Errorf("official document type has no sequence")
			}
			declaration = declaration[:position] + `<xs:element ref="tns:ПараТракСведения" minOccurs="0"/>` + declaration[position:]
		}
		if strings.Contains(declaration, "ns1:") {
			return nil, fmt.Errorf("unresolved Exchange/Message reference in type %q", name)
		}
		schema.WriteString(declaration)
	}
	schema.WriteString(`</xs:schema>`)
	return []byte(schema.String()), nil
}

func topLevelSchemaDeclarations(data []byte) (map[string][]byte, error) {
	declarations := map[string][]byte{}
	decoder := xml.NewDecoder(bytes.NewReader(data))
	depth := 0
	var start int64
	var current string
	for {
		before := decoder.InputOffset()
		token, err := decoder.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch value := token.(type) {
		case xml.StartElement:
			depth++
			if depth == 2 && (value.Name.Local == "complexType" || value.Name.Local == "simpleType") {
				start = before
				current = ""
				for _, attribute := range value.Attr {
					if attribute.Name.Local == "name" {
						current = attribute.Value
						break
					}
				}
			}
		case xml.EndElement:
			if depth == 2 && current != "" {
				declarations[current] = append([]byte(nil), data[start:decoder.InputOffset()]...)
				current = ""
			}
			depth--
		}
	}
	return declarations, nil
}
