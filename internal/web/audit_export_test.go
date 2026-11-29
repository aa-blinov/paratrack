package web

import (
	"bytes"
	"strings"
	"testing"
)

// The journal leaves as a file with the words the screen shows: the reader's Excel
// opens it into columns, and a cell that starts like a formula cannot become one
// (ADM-24).
func TestTheJournalLeavesAsAFileWithTheScreensWords(t *testing.T) {
	var out bytes.Buffer
	rows := []auditCSVRow{
		{At: "2026-10-31 12:00:00", Actor: "Анна Смирнова", Action: "Участник удалён", Target: "Иван", IP: "10.0.0.2"},
		{At: "2026-10-31 12:05:00", Actor: "=SUM(1)", Action: "Счёт удалён", Target: "INV-1", Detail: "Правка", IP: ""},
	}
	if err := writeAuditCSV(&out, rows, csvDialect{excel: true, lang: "ru"}); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if !strings.HasPrefix(lines[0], "\xEF\xBB\xBFВремя;") {
		t.Fatalf("the Excel file must start with the byte order mark and the reader's words: %q", lines[0])
	}
	if !strings.Contains(lines[1], "Анна Смирнова;Участник удалён;Иван;") {
		t.Fatalf("a row must carry the actor, the action and its target: %q", lines[1])
	}
	if !strings.Contains(lines[2], "'=SUM(1)") {
		t.Fatalf("a cell that starts like a formula must not become one: %q", lines[2])
	}
}

// An action whose label has not been written keeps its code, so a file never has a
// blank where the action belongs.
func TestAnUnlabelledJournalActionKeepsItsCode(t *testing.T) {
	if got := auditActionName("ru", "something.new"); got != "something.new" {
		t.Fatalf("an unlabelled action read %q, want its code", got)
	}
	if got := auditActionName("ru", "member.remove"); got != "Участник удалён" {
		t.Fatalf("a labelled action read %q", got)
	}
}
