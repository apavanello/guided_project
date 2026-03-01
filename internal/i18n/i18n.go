package i18n

import (
	"embed"
	"fmt"
	"os"
	"runtime"
	"strings"

	"gopkg.in/yaml.v3"
)

//go:embed locales/*.yaml
var localesFS embed.FS

var current map[string]string

// Load loads the translation strings for the given language.
func Load(lang string) error {
	if lang == "" {
		lang = DetectLocale()
	}

	filename := fmt.Sprintf("locales/%s.yaml", lang)
	data, err := localesFS.ReadFile(filename)
	if err != nil {
		// Fallback to English
		data, err = localesFS.ReadFile("locales/en.yaml")
		if err != nil {
			return fmt.Errorf("loading fallback locale: %w", err)
		}
	}

	current = make(map[string]string)
	if err := yaml.Unmarshal(data, &current); err != nil {
		return fmt.Errorf("parsing locale file: %w", err)
	}

	return nil
}

// T returns the translated string for the given key.
// If the key is not found, returns the key itself.
func T(key string) string {
	if current == nil {
		return key
	}
	if v, ok := current[key]; ok {
		return v
	}
	return key
}

// Tf returns a formatted translated string.
func Tf(key string, args ...interface{}) string {
	return fmt.Sprintf(T(key), args...)
}

// DetectLocale detects the system locale and returns "pt-BR" or "en".
func DetectLocale() string {
	var lang string

	if runtime.GOOS == "windows" {
		// Windows: check common env vars
		lang = os.Getenv("LANG")
		if lang == "" {
			lang = os.Getenv("LC_ALL")
		}
		if lang == "" {
			lang = os.Getenv("LANGUAGE")
		}
	} else {
		lang = os.Getenv("LANG")
		if lang == "" {
			lang = os.Getenv("LC_ALL")
		}
	}

	lang = strings.ToLower(lang)
	if strings.Contains(lang, "pt") {
		return "pt-BR"
	}

	return "en"
}
