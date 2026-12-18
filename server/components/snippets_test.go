package components

import (
	"testing"
	"time"
)

func TestSnippetsDurationAndDate(t *testing.T) {
	snippets := &Snippets{data: &map[Language]map[string]string{
		German:  {"duration_days": "%d Tagen", "duration_hours": "%d Stunden", "date_format": "02.01.2006"},
		English: {"duration_days": "%d days", "duration_hours": "%d hours", "date_format": "Jan 2, 2006"},
	}}

	for _, c := range []struct {
		d    time.Duration
		lang Language
		want string
	}{
		{72 * time.Hour, English, "3 days"},
		{1440 * time.Hour, German, "60 Tagen"},
		{36 * time.Hour, English, "36 hours"},
		{24 * time.Hour, German, "24 Stunden"},
	} {
		if got := snippets.Duration(c.d, c.lang); got != c.want {
			t.Errorf("Duration(%v, %s) = %q, want %q", c.d, c.lang, got, c.want)
		}
	}

	day := time.Date(2027, 2, 15, 9, 0, 0, 0, time.UTC)
	if got := snippets.Date(day, German); got != "15.02.2027" {
		t.Errorf("German date = %q", got)
	}
	if got := snippets.Date(day, English); got != "Feb 15, 2027" {
		t.Errorf("English date = %q", got)
	}
}
