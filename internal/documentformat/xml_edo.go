package documentformat

import (
	"encoding/xml"
	"fmt"
	"strconv"
)

type edoFile struct {
	XMLName        xml.Name    `xml:"Файл"`
	IDFile         string      `xml:"ИдФайл,attr"`
	FormatVersion  string      `xml:"ВерсФорм,attr"`
	ProgramVersion string      `xml:"ВерсПрог,attr"`
	Document       edoDocument `xml:"Документ"`
}

type edoDocument struct {
	KND          string      `xml:"КНД,attr"`
	Function     string      `xml:"Функция,attr"`
	InfoDate     string      `xml:"ДатаИнфПр,attr"`
	InfoTime     string      `xml:"ВремИнфПр,attr"`
	Purpose      string      `xml:"ПоФактХЖ,attr,omitempty"`
	PurposeTitle string      `xml:"НаимДокОпр,attr,omitempty"`
	Invoice      edoInvoice  `xml:"СвСчФакт"`
	Table        edoTable    `xml:"ТаблСчФакт"`
	Transfer     edoTransfer `xml:"СвПродПер"`
	Signer       edoSigner   `xml:"Подписант"`
}

type edoTransfer struct {
	Operation edoOperation `xml:"СвПер"`
}

type edoOperation struct {
	Text   string            `xml:"СодОпер,attr"`
	Date   string            `xml:"ДатаПер,attr"`
	Basis  []edoDocRequisite `xml:"ОснПер"`
	Signer edoTransferSigner `xml:"СвЛицПер"`
}

type edoTransferSigner struct {
	Official edoOfficial `xml:"РабОргПрод"`
}

type edoOfficial struct {
	Position string    `xml:"Должность,attr"`
	Person   edoPerson `xml:"ФИО"`
}

type edoInvoice struct {
	Number   string          `xml:"НомерДок,attr"`
	Date     string          `xml:"ДатаДок,attr"`
	Seller   edoParticipant  `xml:"СвПрод"`
	Contract edoDocRequisite `xml:"ДокПодтвОтгрНом"`
	Buyer    edoParticipant  `xml:"СвПокуп"`
	Currency edoCurrency     `xml:"ДенИзм"`
	Info     edoInformation  `xml:"ИнфПолФХЖ1"`
}

type edoParticipant struct {
	Identity edoIdentity `xml:"ИдСв"`
	Address  edoAddress  `xml:"Адрес"`
}

type edoIdentity struct {
	LegalEntity edoLegalEntity `xml:"СвЮЛУч"`
}

type edoLegalEntity struct {
	Name string `xml:"НаимОрг,attr"`
	INN  string `xml:"ИННЮЛ,attr"`
	KPP  string `xml:"КПП,attr,omitempty"`
}

type edoAddress struct {
	Text edoAddressText `xml:"АдрИнф"`
}

type edoAddressText struct {
	CountryCode string `xml:"КодСтр,attr"`
	CountryName string `xml:"НаимСтран,attr"`
	Text        string `xml:"АдрТекст,attr"`
}

type edoDocRequisite struct {
	Name   string `xml:"РеквНаимДок,attr"`
	Number string `xml:"РеквНомерДок,attr"`
	Date   string `xml:"РеквДатаДок,attr"`
}

type edoCurrency struct {
	Code string `xml:"КодОКВ,attr"`
	Name string `xml:"НаимОКВ,attr"`
}

type edoInformation struct {
	Fields []edoInformationField `xml:"ТекстИнф"`
}

type edoInformationField struct {
	ID    string `xml:"Идентиф,attr"`
	Value string `xml:"Значен,attr"`
}

type edoTable struct {
	Lines []edoLine `xml:"СведТов"`
	Total edoTotal  `xml:"ВсегоОпл"`
}

type edoLine struct {
	Number   string `xml:"НомСтр,attr"`
	Name     string `xml:"НаимТов,attr"`
	UnitCode string `xml:"ОКЕИ_Тов,attr"`
	UnitName string `xml:"НаимЕдИзм,attr"`
	Quantity string `xml:"КолТов,attr"`
	Price    string `xml:"ЦенаТов,attr"`
	Net      string `xml:"СтТовБезНДС,attr"`
	VATRate  string `xml:"НалСт,attr"`
	Gross    string `xml:"СтТовУчНал,attr"`
	VAT      edoVAT `xml:"СумНал"`
}

type edoVAT struct {
	Amount *string `xml:"СумНал,omitempty"`
	NoVAT  string  `xml:"БезНДС,omitempty"`
}

type edoTotal struct {
	Net   string `xml:"СтТовБезНДСВсего,attr"`
	Gross string `xml:"СтТовУчНалВсего,attr"`
	VAT   edoVAT `xml:"СумНалВсего"`
}

type edoSigner struct {
	Person    edoPerson `xml:"ФИО"`
	Authority string    `xml:"СпосПодтПолном,attr"`
	Details   string    `xml:"ДопСведПодп,attr"`
}

type edoPerson struct {
	Family string `xml:"Фамилия,attr"`
	Name   string `xml:"Имя,attr"`
}

func buildEDOXML(doc checkedDocument) ([]byte, error) {
	date := documentDay(doc.DateUTC).Format("02.01.2006")
	information := []edoInformationField{{ID: "paratrack-status", Value: doc.Status}}
	if doc.Seller.RawDetails != "" {
		information = append(information, edoInformationField{ID: "paratrack-seller-details", Value: doc.Seller.RawDetails})
	}
	if doc.Buyer.RawDetails != "" {
		information = append(information, edoInformationField{ID: "paratrack-buyer-details", Value: doc.Buyer.RawDetails})
	}
	information = append(information, edoInformationField{ID: "paratrack-contract", Value: doc.Contract})
	file := edoFile{
		IDFile:         "upd-970-5.03.xml",
		FormatVersion:  "5.03",
		ProgramVersion: "paratrack",
		Document: edoDocument{
			KND:          "1115131",
			Function:     "СЧФДОП",
			InfoDate:     date,
			InfoTime:     "00.00.00",
			Purpose:      "Документ об отгрузке товаров (выполнении работ), передаче имущественных прав (документ об оказании услуг)",
			PurposeTitle: "Документ об отгрузке товаров (выполнении работ), передаче имущественных прав (документ об оказании услуг)",
			Invoice: edoInvoice{
				Number: doc.Number,
				Date:   date,
				Seller: edoParticipantFrom(doc.Seller),
				Contract: edoDocRequisite{
					Name:   "Документ об отгрузке товаров (выполнении работ), передаче имущественных прав (документ об оказании услуг)",
					Number: doc.Number, Date: date,
				},
				Buyer:    edoParticipantFrom(doc.Buyer),
				Currency: edoCurrency{Code: doc.currencyNumeric(), Name: doc.currencyName()},
				Info:     edoInformation{Fields: information},
			},
			Transfer: edoTransfer{Operation: edoOperation{
				Text: "Услуги оказаны", Date: date,
				Basis:  []edoDocRequisite{{Name: "Договор", Number: doc.Contract, Date: date}},
				Signer: edoTransferSigner{Official: edoOfficial{Position: "НЕ ПОДПИСАН", Person: edoPerson{Family: "НЕ ПОДПИСАН", Name: "НЕ ПОДПИСАН"}}},
			}},
			Signer: edoSigner{
				Person:    edoPerson{Family: "НЕ ПОДПИСАН", Name: "НЕ ПОДПИСАН"},
				Authority: "6",
				Details:   "Документ не подписан; требуется внешнее подписание и проверка полномочий",
			},
		},
	}
	file.Document.Table.Lines = make([]edoLine, 0, len(doc.Lines))
	for i, line := range doc.Lines {
		vat := edoVAT{NoVAT: "без НДС"}
		if doc.VATRateBasisPoints != 0 {
			amount := formatCents(line.VATCents)
			vat = edoVAT{Amount: &amount}
		}
		file.Document.Table.Lines = append(file.Document.Table.Lines, edoLine{
			Number:   strconv.Itoa(i + 1),
			Name:     line.Label,
			UnitCode: "996",
			UnitName: "услуга",
			Quantity: line.Quantity,
			Price:    edoUnitPrice(line),
			Net:      formatCents(line.NetCents),
			VATRate:  formatVATRateEDO(doc.VATRateBasisPoints),
			Gross:    formatCents(line.AmountCents),
			VAT:      vat,
		})
	}
	totalVAT := edoVAT{NoVAT: "без НДС"}
	if doc.VATRateBasisPoints != 0 {
		amount := formatCents(doc.VATCents)
		totalVAT = edoVAT{Amount: &amount}
	}
	file.Document.Table.Total = edoTotal{
		Net: formatCents(doc.NetCents), Gross: formatCents(doc.TotalCents), VAT: totalVAT,
	}
	data, err := xml.Marshal(file)
	if err != nil {
		return nil, fmt.Errorf("encode EDO UPD: %w", err)
	}
	output := append([]byte(xml.Header), data...)
	output = append(output, '\n')
	if err := validateEDOXML(output); err != nil {
		return nil, err
	}
	return output, nil
}

func edoParticipantFrom(party Party) edoParticipant {
	return edoParticipant{
		Identity: edoIdentity{LegalEntity: edoLegalEntity{Name: party.Name, INN: party.INN, KPP: party.KPP}},
		Address:  edoAddress{Text: edoAddressText{CountryCode: "643", CountryName: "РОССИЯ", Text: party.Address}},
	}
}
