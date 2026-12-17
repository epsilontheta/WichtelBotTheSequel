package components

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"strconv"
	"strings"
)

// load snippet from json file
func LoadSnippets(lang string, path string) (map[string]interface{}, error) {

	var out = make(map[string]interface{})
	// read a file from disc
	snippets, err := os.ReadFile(path)
	if err != nil {
		return out, err
	}
	s := string(snippets)
	var data map[string]map[string]string
	json.Unmarshal([]byte(s), &data)

	for key, snippet := range data {
		out[key] = snippet[string(lang)]
	}

	return out, nil
}

// read lang from browser
// picks the supported language with the highest q-value, e.g. "de-DE,de;q=0.9,en;q=0.8"
func LangFromRequest(r *http.Request) Language {
	best, bestQ := English, 0.0
	for _, part := range strings.Split(r.Header.Get("Accept-Language"), ",") {
		tag, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		primary, _, _ := strings.Cut(strings.ToLower(tag), "-")

		q := 1.0
		if value, ok := strings.CutPrefix(strings.TrimSpace(params), "q="); ok {
			parsed, err := strconv.ParseFloat(value, 64)
			if err != nil {
				continue
			}
			q = parsed
		}

		lang := Language(primary)
		if (lang == German || lang == English) && q > bestQ {
			best, bestQ = lang, q
		}
	}
	return best
}

// load env
func LoadEnv() {
	file, err := os.Open(".env")
	if err != nil {
		panic(err)
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		line := scanner.Text()
		parts := strings.SplitN(line, "=", 2)
		if len(parts) != 2 {
			continue
		}
		key, value := parts[0], parts[1]
		os.Setenv(key, value)
	}
	if err := scanner.Err(); err != nil {
		panic(err)
	}
}

// load from data from request into any interface respecting required attributes: `required:"true"`
func FromFormData(r *http.Request, s interface{}) error {
	v := reflect.ValueOf(s).Elem()
	t := v.Type()
	for i := 0; i < t.NumField(); i++ {
		formValue := r.FormValue(t.Field(i).Name)
		if formValue != "" && v.CanSet() {
			fieldValue := v.Field(i)
			switch fieldValue.Kind() {
			case reflect.String:
				v.Field(i).SetString(formValue)
			case reflect.Int:
				intValue := 0
				fmt.Sscanf(formValue, "%d", &intValue)
				v.Field(i).SetInt(int64(intValue))
			case reflect.Bool:
				v.Field(i).SetBool(formValue == "true")
			}
		} else {
			if t.Field(i).Tag.Get("required") == "true" {
				return fmt.Errorf("missing required field %s", t.Field(i).Name)
			}
		}
	}
	return nil
}

// reading the frist slug from an url
func GetFirstSlug(urlString string) string {
	parsedURL, err := url.Parse(urlString)
	if err != nil {
		return ""
	}

	host := parsedURL.Host
	if strings.HasPrefix(host, "https://") {
		host = strings.TrimPrefix(host, "https://")
	}
	// Split the path into slugs
	pathSlugs := strings.Split(parsedURL.Path, "/")
	if len(pathSlugs) == 0 {
		return ""
	}
	return pathSlugs[0]
}
