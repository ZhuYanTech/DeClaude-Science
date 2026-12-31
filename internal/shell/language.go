package shell

import (
	_ "embed"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/ZhuYanTech/DeClaude-Science/internal/privatefile"
)

// English component text is the stable key. Both catalogs can override it.
//
//go:embed locales/en.json
var english []byte

//go:embed locales/zh-Hans.json
var chinese []byte

//go:embed language.js
var bootstrap string

func catalog(data []byte) map[string]string {
	var entries map[string]string
	if err := json.Unmarshal(data, &entries); err != nil {
		panic(err)
	}
	return entries
}

var catalogs = map[string]map[string]string{"en": catalog(english), "zh-Hans": catalog(chinese)}

type Language struct {
	Preference string `json:"preference"`
	System     string `json:"system"`
	file       string
}

func supported(code string) bool {
	return code == "system" || code == "en" || code == "zh-Hans"
}

func ReadLanguage(home string, preferred []string) Language {
	l := Language{Preference: "system", System: "en", file: filepath.Join(home, "declaude-language.json")}
	for _, tag := range preferred {
		base, _, _ := strings.Cut(strings.ToLower(strings.ReplaceAll(tag, "_", "-")), "-")
		if base == "zh" {
			l.System = "zh-Hans"
			break
		}
		if base == "en" {
			break
		}
	}
	var saved string
	if data, err := privatefile.Read(l.file, 128); err == nil && json.Unmarshal(data, &saved) == nil && supported(saved) {
		l.Preference = saved
	}
	return l
}

func (l Language) Code() string {
	if l.Preference != "" && l.Preference != "system" {
		return l.Preference
	}
	if l.System == "zh-Hans" {
		return l.System
	}
	return "en"
}

func (l Language) Text(source string) string {
	if translated := catalogs[l.Code()][source]; translated != "" {
		return translated
	}
	return source
}

func (l Language) Progress(message string) string {
	first, detail, ok := strings.Cut(message, "\n")
	if ok {
		return l.Text(first) + "\n" + l.Text(detail)
	}
	if version, ok := strings.CutPrefix(first, "Installing v"); ok {
		return strings.Replace(l.Text("Installing v{version}"), "{version}", version, 1)
	}
	return l.Text(first)
}

func (l Language) save(choice string) error {
	f, err := os.CreateTemp(filepath.Dir(l.file), ".language-")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	err = json.NewEncoder(f).Encode(choice)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), l.file)
}

// Read the preference on every page load, including after a language switch.
// The desktop's ephemeral web session is never the source of truth.
func (l Language) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	var c struct{ Action, Preference string }
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 512))
	decoder.DisallowUnknownFields()
	if r.Method != "POST" || decoder.Decode(&c) != nil || decoder.Decode(new(any)) != io.EOF ||
		!(c.Action == "status" && c.Preference == "" || c.Action == "set" && supported(c.Preference)) {
		w.WriteHeader(400)
		io.WriteString(w, `{"detail":"Invalid language setting."}`)
		return
	}
	if c.Action == "set" {
		if l.save(c.Preference) != nil {
			w.WriteHeader(500)
			io.WriteString(w, `{"detail":"Could not save the language setting."}`)
			return
		}
		l.Preference = c.Preference
	} else {
		l = ReadLanguage(filepath.Dir(l.file), []string{l.System})
	}
	json.NewEncoder(w).Encode(l)
}
