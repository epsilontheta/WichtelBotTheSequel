package components

import (
	"net/http"
	"testing"
)

func TestLangFromRequest(t *testing.T) {
	tests := []struct {
		header string
		want   Language
	}{
		{"", English},
		{"de", German},
		{"de-DE,de;q=0.9,en-US;q=0.8,en;q=0.7", German},
		{"de,en-US;q=0.7,en;q=0.3", German},
		{"en-US,en;q=0.9,de;q=0.8", English},
		{"fr-FR,fr;q=0.9,de;q=0.8,en;q=0.7", German},
		{"fr-FR,fr;q=0.9", English},
		{"DE-at", German},
		{"de;q=0", English},
		{"en;q=0.5, de;q=0.6", German},
	}
	for _, tt := range tests {
		r, _ := http.NewRequest("GET", "/", nil)
		r.Header.Set("Accept-Language", tt.header)
		if got := LangFromRequest(r); got != tt.want {
			t.Errorf("%q: got %s, want %s", tt.header, got, tt.want)
		}
	}
}
