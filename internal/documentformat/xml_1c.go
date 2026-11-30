package documentformat

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"
	"time"
)

type oneCObject struct {
	XMLName       xml.Name          `xml:"tns:РеализацияТоваровУслуг"`
	XMLNSTNS      string            `xml:"xmlns:tns,attr"`
	KeyProperties oneCKeyProperties `xml:"tns:КлючевыеСвойства"`
	Operation     string            `xml:"tns:ВидОперации"`
	Currency      oneCCurrency      `xml:"tns:Валюта"`
	Amount        string            `xml:"tns:Сумма"`
	IncludesVAT   bool              `xml:"tns:СуммаВключаетНДС"`
	Counterparty  oneCParty         `xml:"tns:Контрагент"`
	Settlement    oneCSettlement    `xml:"tns:ДанныеВзаиморасчетов"`
	Services      oneCServices      `xml:"tns:Услуги"`
	Extra         oneCExtra         `xml:"tns:ПараТракСведения"`
}

type oneCKeyProperties struct {
	Date         string    `xml:"tns:Дата"`
	Number       string    `xml:"tns:Номер"`
	Organization oneCParty `xml:"tns:Организация"`
}

type oneCParty struct {
	Name      string `xml:"tns:Наименование"`
	FullName  string `xml:"tns:НаименованиеПолное"`
	INN       string `xml:"tns:ИНН,omitempty"`
	KPP       string `xml:"tns:КПП,omitempty"`
	LegalForm string `xml:"tns:ЮридическоеФизическоеЛицо"`
}

type oneCCurrency struct {
	Classifier oneCClassifier `xml:"tns:ДанныеКлассификатора"`
}

type oneCClassifier struct {
	Code string `xml:"tns:Код"`
	Name string `xml:"tns:Наименование"`
}

type oneCSettlement struct {
	Contract oneCContract `xml:"tns:Договор"`
}

type oneCContract struct {
	Kind         string       `xml:"tns:ВидДоговора"`
	Organization oneCParty    `xml:"tns:Организация"`
	Counterparty oneCParty    `xml:"tns:Контрагент"`
	Currency     oneCCurrency `xml:"tns:ВалютаВзаиморасчетов"`
	Name         string       `xml:"tns:Наименование"`
}

type oneCServices struct {
	Lines []oneCServiceLine `xml:"tns:Строка"`
}

type oneCServiceLine struct {
	Number     string      `xml:"tns:НомерСтрокиДокумента"`
	Quantity   string      `xml:"tns:Количество"`
	Amount     string      `xml:"tns:Сумма"`
	Price      string      `xml:"tns:Цена"`
	VATRate    oneCVATRate `xml:"tns:СтавкаНДС"`
	VATAmount  string      `xml:"tns:СуммаНДС"`
	Content    string      `xml:"tns:Содержание"`
	Identifier string      `xml:"tns:ИдентификаторСтроки"`
}

type oneCVATRate struct {
	Rate       string `xml:"tns:Ставка"`
	Calculated bool   `xml:"tns:РасчетнаяСтавка"`
	Exempt     bool   `xml:"tns:НеОблагается"`
	Kind       string `xml:"tns:ВидСтавки"`
}

type oneCExtra struct {
	Status   string         `xml:"tns:Статус"`
	Seller   oneCExtraParty `xml:"tns:Продавец"`
	Buyer    oneCExtraParty `xml:"tns:Покупатель"`
	Contract string         `xml:"tns:Договор"`
}

type oneCExtraParty struct {
	Address    string `xml:"tns:Адрес,omitempty"`
	RawDetails string `xml:"tns:Реквизиты,omitempty"`
}

func buildOneCXML(doc checkedDocument) ([]byte, error) {
	day := documentDay(doc.DateUTC).Format(time.RFC3339)
	currency := oneCCurrency{Classifier: oneCClassifier{Code: doc.Currency, Name: doc.currencyName()}}
	object := oneCObject{
		XMLNSTNS: enterpriseDataNamespace,
		KeyProperties: oneCKeyProperties{
			Date: day, Number: doc.Number, Organization: oneCPartyFrom(doc.Seller),
		},
		Operation:    "РеализацияКлиенту",
		Currency:     currency,
		Amount:       formatCents(doc.TotalCents),
		IncludesVAT:  true,
		Counterparty: oneCPartyFrom(doc.Buyer),
		Settlement: oneCSettlement{Contract: oneCContract{
			Kind:         "СПокупателем",
			Organization: oneCPartyFrom(doc.Seller),
			Counterparty: oneCPartyFrom(doc.Buyer),
			Currency:     currency,
			Name:         doc.Contract,
		}},
		Extra: oneCExtra{
			Status:   doc.Status,
			Seller:   oneCExtraPartyFrom(doc.Seller),
			Buyer:    oneCExtraPartyFrom(doc.Buyer),
			Contract: doc.Contract,
		},
	}
	object.Services.Lines = make([]oneCServiceLine, 0, len(doc.Lines))
	for i, line := range doc.Lines {
		vatKind := "Общая"
		if doc.VATRateBasisPoints == 0 {
			vatKind = "Нулевая"
		} else if doc.VATRateBasisPoints <= 1000 {
			vatKind = "Пониженная"
		}
		object.Services.Lines = append(object.Services.Lines, oneCServiceLine{
			Number:   strconv.Itoa(i + 1),
			Quantity: line.Quantity,
			Amount:   formatCents(line.AmountCents),
			Price:    formatCents(oneCUnitPriceCents(line)),
			VATRate: oneCVATRate{
				Rate:   formatBasisPoints(doc.VATRateBasisPoints),
				Exempt: doc.VATRateBasisPoints == 0,
				Kind:   vatKind,
			},
			VATAmount:  formatCents(line.VATCents),
			Content:    line.Label,
			Identifier: strconv.Itoa(i + 1),
		})
	}
	objectXML, err := xml.Marshal(object)
	if err != nil {
		return nil, fmt.Errorf("encode EnterpriseData object: %w", err)
	}
	if err := validateOneCObject(objectXML); err != nil {
		return nil, err
	}

	bodyStart := bytes.IndexByte(objectXML, '>') + 1
	bodyEnd := strings.LastIndex(string(objectXML), `</tns:РеализацияТоваровУслуг>`)
	if bodyStart <= 0 || bodyEnd < bodyStart {
		return nil, fmt.Errorf("%w: encoded EnterpriseData object has no envelope body", ErrSchema)
	}
	var envelope strings.Builder
	envelope.WriteString(`<?xml version="1.0" encoding="UTF-8"?>`)
	envelope.WriteString(`<EnterpriseData xmlns="`)
	envelope.WriteString(messageNamespace)
	envelope.WriteString(`" xmlns:tns="`)
	envelope.WriteString(enterpriseDataNamespace)
	envelope.WriteString(`" xmlns:xsi="`)
	envelope.WriteString(xsiNamespace)
	envelope.WriteString(`">`)
	envelope.WriteString(`<Документ xsi:type="tns:Документ.РеализацияТоваровУслуг">`)
	envelope.Write(objectXML[bodyStart:bodyEnd])
	envelope.WriteString(`</Документ></EnterpriseData>`)
	return []byte(envelope.String()), nil
}

func oneCPartyFrom(party Party) oneCParty {
	return oneCParty{Name: party.Name, FullName: party.Name, INN: party.INN, KPP: party.KPP, LegalForm: "ЮридическоеЛицо"}
}

func oneCExtraPartyFrom(party Party) oneCExtraParty {
	return oneCExtraParty{Address: party.Address, RawDetails: party.RawDetails}
}

func documentDay(value time.Time) time.Time {
	year, month, day := value.Date()
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}
