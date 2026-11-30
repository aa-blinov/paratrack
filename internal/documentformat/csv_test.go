package documentformat

import (
	"bytes"
	"encoding/csv"
	"strings"
	"testing"
	"time"
)

func TestSessionsCSVUsesExcelDialectAndNeutralizesFormulas(t *testing.T) {
	doc := testDocument()
	start := time.Date(2026, 11, 17, 9, 0, 0, 0, time.UTC)
	doc.Sessions = []Session{
		{Start: start, End: start.Add(90 * time.Minute), Person: "=HYPERLINK(\"https://example.invalid\")", Project: " +cmd", Activity: "@SUM(1+1)", Seconds: 5400},
		{Start: start.Add(24 * time.Hour), End: start.Add(25 * time.Hour), Person: "\t=1+1", Project: "  -2", Activity: "Обычный текст", Seconds: 3600},
		{Start: start.Add(48 * time.Hour), End: start.Add(48*time.Hour + 30*time.Minute), Person: "Анна", Project: "Сайт", Activity: "Вёрстка", Seconds: 1800},
	}
	data := mustBuild(t, doc, testOptions(ProfileEDO))
	_, contents, _ := zipEntries(t, data)
	raw := contents[sessionsCSVName]
	if !bytes.HasPrefix(raw, []byte{0xef, 0xbb, 0xbf}) {
		t.Fatal("sessions CSV must start with a UTF-8 BOM")
	}
	reader := csv.NewReader(bytes.NewReader(bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf})))
	reader.Comma = ';'
	rows, err := reader.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 4 {
		t.Fatalf("CSV has %d rows, want header plus three sessions", len(rows))
	}
	if strings.Join(rows[0], "|") != strings.Join(sessionsCSVHeader, "|") {
		t.Fatalf("header = %v", rows[0])
	}
	if rows[1][0] != "17.11.2026" || rows[1][1] != "09:00" || rows[1][2] != "10:30" || rows[1][6] != "1,50" || rows[1][7] != "5400" {
		t.Fatalf("first session row = %v", rows[1])
	}
	for i, want := range []string{
		`'=HYPERLINK("https://example.invalid")`,
		`' +cmd`,
		`'@SUM(1+1)`,
	} {
		if got := rows[1][3+i]; got != want {
			t.Errorf("cell %d = %q, want %q", 3+i, got, want)
		}
	}
	if rows[2][3] != "'\t=1+1" || rows[2][4] != `'  -2` {
		t.Fatalf("leading whitespace formulas were not neutralized: %v", rows[2])
	}
	if rows[3][3] != "Анна" || rows[3][5] != "Вёрстка" || rows[3][6] != "0,50" {
		t.Fatalf("ordinary text changed: %v", rows[3])
	}
}

func TestNeutralizeCSVCell(t *testing.T) {
	for _, value := range []string{"=1", "+1", "-1", "@SUM(A1)", "\t=1", "\r=1", "  =1", "\n=1", "\u200b=1", "\ufeff=1"} {
		if got := neutralizeCSVCell(value); got != "'"+value {
			t.Errorf("neutralizeCSVCell(%q) = %q", value, got)
		}
	}
	for _, value := range []string{"", "Анна", "2026-11-18", "1,50", "'=already"} {
		if got := neutralizeCSVCell(value); got != value {
			t.Errorf("neutralizeCSVCell(%q) changed safe text to %q", value, got)
		}
	}
}
