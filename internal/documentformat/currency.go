package documentformat

var currencyNumericCodes = map[string]string{
	"AED": "784", "AMD": "051", "BYN": "933", "CHF": "756", "CNY": "156",
	"EUR": "978", "GBP": "826", "GEL": "981", "JPY": "392", "KGS": "417",
	"KZT": "398", "RUB": "643", "TRY": "949", "UAH": "980", "USD": "840",
}

var currencyNames = map[string]string{
	"RUB": "Российский рубль",
	"USD": "Доллар США",
	"EUR": "Евро",
	"GBP": "Фунт стерлингов",
	"CHF": "Швейцарский франк",
	"CNY": "Китайский юань",
	"JPY": "Японская иена",
	"KZT": "Казахстанский тенге",
	"UAH": "Украинская гривна",
	"BYN": "Белорусский рубль",
}

func (doc checkedDocument) currencyNumeric() string {
	if doc.CurrencyNumeric != "" {
		return doc.CurrencyNumeric
	}
	return currencyNumericCodes[doc.Currency]
}

func (doc checkedDocument) currencyName() string {
	if name := currencyNames[doc.Currency]; name != "" {
		return name
	}
	return doc.Currency
}
