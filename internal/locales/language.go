package locales

import (
	"strings"

	"github.com/egoist/mygo/i18n"
)

func Normalize(tag string) string {
	t := strings.ToLower(strings.TrimSpace(tag))
	if strings.HasPrefix(t, "zh") {
		return "zh-Hans"
	}
	return "en"
}

// Current returns one of the two supported catalog tags.
func Current() string { return Normalize(i18n.Locale()) }
