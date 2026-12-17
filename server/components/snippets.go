package components

import (
	"encoding/json"
	"fmt"
	"os"
	"time"
)

const SnippetPath = "snippets.json"

type Language string

const (
	German  Language = "de"
	English Language = "en"
)

type Snippets struct {
	data *map[Language]map[string]string
}

func (snippets *Snippets) Load() error {
	var err error
	snippets.data, err = LoadSnippetsFromDisk(SnippetPath)
	return err
}

// get a single snippet
func (snippets *Snippets) Get(name string, lang Language) (string, error) {
	if snippets.data == nil {
		err := snippets.Load()
		if err != nil {
			return "", err
		}
	}
	return (*snippets.data)[lang][name], nil
}

// get a list for a specific language
func (snippets *Snippets) GetList(lang Language) *map[string]string {
	list := (*snippets.data)[lang]
	return &list
}

func LoadSnippetsFromDisk(path string) (*map[Language]map[string]string, error) {
	out := make(map[Language]map[string]string)
	in := make(map[string]map[string]string)

	fileContent, err := os.ReadFile(path)
	if err != nil {
		return &out, err
	}

	err = json.Unmarshal(fileContent, &in)
	if err != nil {
		return &out, err
	}

	for key, snip := range in {
		for lang, value := range snip {
			if out[Language(lang)] == nil {
				out[Language(lang)] = make(map[string]string)
			}
			out[Language(lang)][key] = value
		}
	}

	return &out, nil
}

// Duration formats d in days, or in hours when it is not a whole number of days.
func (snippets *Snippets) Duration(d time.Duration, lang Language) string {
	hours := int(d.Hours())
	if hours >= 48 && hours%24 == 0 {
		format, _ := snippets.Get("duration_days", lang)
		return fmt.Sprintf(format, hours/24)
	}
	format, _ := snippets.Get("duration_hours", lang)
	return fmt.Sprintf(format, hours)
}

func (snippets *Snippets) Date(t time.Time, lang Language) string {
	layout, _ := snippets.Get("date_format", lang)
	return t.Format(layout)
}
