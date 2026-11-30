package documentformat

import (
	"fmt"
	"math/big"
	"strconv"
	"strings"
)

// formatCents never passes money through a floating-point value.
func formatCents(cents int64) string {
	negative := cents < 0
	var magnitude uint64
	if negative {
		magnitude = uint64(-(cents + 1)) + 1
	} else {
		magnitude = uint64(cents)
	}
	whole, fraction := magnitude/100, magnitude%100
	result := strconv.FormatUint(whole, 10) + "."
	if fraction < 10 {
		result += "0"
	}
	result += strconv.FormatUint(fraction, 10)
	if negative {
		return "-" + result
	}
	return result
}

func formatBasisPoints(rate int64) string {
	whole, fraction := rate/100, rate%100
	if fraction == 0 {
		return strconv.FormatInt(whole, 10)
	}
	if fraction%10 == 0 {
		return strconv.FormatInt(whole, 10) + "." + strconv.FormatInt(fraction/10, 10)
	}
	return strconv.FormatInt(whole, 10) + "." + fmt.Sprintf("%02d", fraction)
}

func formatVATRateEDO(rate int64) string {
	if rate == 0 {
		return "без НДС"
	}
	return strings.ReplaceAll(formatBasisPoints(rate), ".", ",") + "%"
}

// formatRatioDecimal renders numerator/denominator with exactly places
// fractional digits, rounded half up. big.Int keeps the calculation exact for
// prices whose intermediate values do not fit a machine integer.
func formatRatioDecimal(numerator, denominator *big.Int, places int) string {
	if denominator.Sign() <= 0 {
		return "0"
	}
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(places)), nil)
	scaled := new(big.Int).Mul(numerator, scale)
	quotient, remainder := new(big.Int), new(big.Int)
	quotient.QuoRem(scaled, denominator, remainder)
	twiceRemainder := new(big.Int).Lsh(new(big.Int).Set(remainder), 1)
	if twiceRemainder.Cmp(denominator) >= 0 {
		quotient.Add(quotient, big.NewInt(1))
	}
	negative := quotient.Sign() < 0
	if negative {
		quotient.Neg(quotient)
	}
	text := quotient.String()
	if places == 0 {
		if negative {
			return "-" + text
		}
		return text
	}
	if len(text) <= places {
		text = strings.Repeat("0", places+1-len(text)) + text
	}
	point := len(text) - places
	result := text[:point] + "." + text[point:]
	if negative {
		result = "-" + result
	}
	return result
}

func decimalDigitCount(value string) int {
	count := 0
	for _, r := range value {
		if r >= '0' && r <= '9' {
			count++
		}
	}
	return count
}

func edoUnitPrice(line checkedLine) string {
	// Amount is in cents and quantity is in thousandths. Converting both to
	// major currency units gives amount*1000/quantityMilli; EDO permits eleven
	// fractional digits in ЦенаТов.
	numerator := new(big.Int).Mul(big.NewInt(line.AmountCents), big.NewInt(1000))
	return formatRatioDecimal(numerator, big.NewInt(line.QuantityMilli), 11)
}

func oneCUnitPriceCents(line checkedLine) int64 {
	// The common amount bound makes amount*1000 fit int64. The 1C schema only
	// permits two fractional digits in Цена, so this price is rounded half up.
	numerator := line.AmountCents * 1000
	denominator := line.QuantityMilli
	quotient, remainder := numerator/denominator, numerator%denominator
	if remainder*2 >= denominator {
		quotient++
	}
	return quotient
}
