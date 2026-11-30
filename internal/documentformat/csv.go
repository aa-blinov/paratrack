package documentformat

import (
	"bytes"
	"encoding/csv"
	"strconv"
	"strings"
)

var sessionsCSVHeader = []string{"Дата", "Начало", "Конец", "Исполнитель", "Проект", "Работа", "Часы", "Секунды"}

func buildSessionsCSV(doc checkedDocument) ([]byte, error) {
	var buffer bytes.Buffer
	buffer.WriteString("\ufeff")
	writer := csv.NewWriter(&buffer)
	writer.Comma = ';'
	if err := writer.Write(sessionsCSVHeader); err != nil {
		return nil, err
	}
	for _, session := range doc.Sessions {
		start, end := session.StartUTC, session.EndUTC
		row := []string{
			start.Format("02.01.2006"),
			start.Format("15:04"),
			end.Format("15:04"),
			neutralizeCSVCell(session.Person),
			neutralizeCSVCell(session.Project),
			neutralizeCSVCell(session.Activity),
			formatHoursExcel(session.Seconds),
			strconv.FormatInt(session.Seconds, 10),
		}
		if err := writer.Write(row); err != nil {
			return nil, err
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func neutralizeCSVCell(value string) string {
	trimmed := trimLeadingFormulaWhitespace(value)
	if trimmed == "" {
		return value
	}
	switch trimmed[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + value
	default:
		return value
	}
}

func formatHoursExcel(seconds int64) string {
	// Hundredths of an hour, rounded half up. Session bounds keep this
	// multiplication far inside int64.
	hundredths := (seconds*100 + 1800) / 3600
	whole, fraction := hundredths/100, hundredths%100
	if fraction == 0 {
		return strconv.FormatInt(whole, 10) + ",00"
	}
	if fraction < 10 {
		return strconv.FormatInt(whole, 10) + ",0" + strconv.FormatInt(fraction, 10)
	}
	return strings.Replace(formatCents(hundredths), ".", ",", 1)
}
