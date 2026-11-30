package web

import (
	"testing"

	"github.com/aa-blinov/paratrack/internal/i18n"
)

// The load cell names the state, not only the exception: an empty cell beside a
// person at 96 % read as missing data, and a plan of zero called the person who
// tracked 38 of 40 hours "idle".
func TestTheLoadCellNamesTheStateAndNotOnlyTheException(t *testing.T) {
	cases := []struct {
		name                        string
		planned, tracked, available int
		want                        string
	}{
		{"a full week in the middle", 0, 38 * 60, 40 * 60, "95%"},
		{"over the available time", 0, 45 * 60, 40 * 60, "перегрузка, 112%"},
		{"a plan over the available time", 45 * 60, 0, 40 * 60, "перегрузка, 112%"},
		{"a plan and a smaller fact", 14 * 60, 156, 40 * 60, "план 35%, факт 6%"},
		{"nothing done and nothing planned", 0, 0, 40 * 60, "простой, 0%"},
		{"no available time at all", 0, 0, 0, ""},
	}
	for _, c := range cases {
		if got := loadMark(i18n.Ru, c.planned, c.tracked, c.available); got != c.want {
			t.Errorf("%s: loadMark(%d, %d, %d) = %q, want %q", c.name, c.planned, c.tracked, c.available, got, c.want)
		}
	}
}
