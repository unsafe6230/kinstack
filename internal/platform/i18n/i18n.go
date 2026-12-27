// Package i18n is the response-message catalog. It is keyed, so more locales can
// be added without changing call sites.
package i18n

import (
	"context"
	"fmt"
	"strconv"
	"strings"
)

type Locale string

const (
	English    Locale = "en"
	Indonesian Locale = "id"
)

type localeContextKey struct{}

func Default() Locale {
	return English
}

// Normalize maps a locale to one the application ships. Unknown locales use
// English so a stray cookie or header cannot select a partial catalog.
func Normalize(locale Locale) Locale {
	tag := strings.ToLower(strings.TrimSpace(string(locale)))
	switch {
	case tag == "id", strings.HasPrefix(tag, "id-"), strings.HasPrefix(tag, "id_"):
		return Indonesian
	default:
		return English
	}
}

// Resolve normalizes an Accept-Language header or a stored locale preference.
// Supported languages win by quality weight, with English as the safe fallback.
func Resolve(raw string) Locale {
	best := Default()
	bestQuality := 0.0
	found := false
	for _, part := range strings.Split(raw, ",") {
		fields := strings.Split(part, ";")
		locale, ok := matchLocaleTag(fields[0])
		if !ok {
			continue
		}
		quality := parseQuality(fields[1:])
		if quality <= 0 || found && quality <= bestQuality {
			continue
		}
		best = locale
		bestQuality = quality
		found = true
	}
	return best
}

func matchLocaleTag(raw string) (Locale, bool) {
	tag := strings.ToLower(strings.TrimSpace(raw))
	switch {
	case tag == "id", strings.HasPrefix(tag, "id-"), strings.HasPrefix(tag, "id_"):
		return Indonesian, true
	case tag == "en", strings.HasPrefix(tag, "en-"), strings.HasPrefix(tag, "en_"):
		return English, true
	default:
		return Default(), false
	}
}

func parseQuality(params []string) float64 {
	quality := 1.0
	for _, param := range params {
		name, value, ok := strings.Cut(strings.TrimSpace(param), "=")
		if !ok || !strings.EqualFold(strings.TrimSpace(name), "q") {
			continue
		}
		parsed, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil || parsed < 0 || parsed > 1 {
			return 0
		}
		quality = parsed
	}
	return quality
}

// WithLocale stores the request locale for services that send outbound email.
func WithLocale(ctx context.Context, locale Locale) context.Context {
	return context.WithValue(ctx, localeContextKey{}, Normalize(locale))
}

// FromContext returns the request locale, or the default when a caller did not
// pass one (background jobs, tests).
func FromContext(ctx context.Context) Locale {
	if ctx == nil {
		return Default()
	}
	if locale, ok := ctx.Value(localeContextKey{}).(Locale); ok {
		return Normalize(locale)
	}
	return Default()
}

func T(key string, args ...any) string {
	return TLocale(Default(), key, args...)
}

// TLocale translates a catalog key for an explicit locale. Unknown locales and
// unknown keys fall back to English, then to the key, so a missing translation
// is obvious in development without breaking a response.
func TLocale(locale Locale, key string, args ...any) string {
	message, ok := catalogs[Normalize(locale)][key]
	if !ok {
		message, ok = catalogs[Default()][key]
	}
	if !ok {
		message = key
	}
	if len(args) == 0 {
		return message
	}
	return fmt.Sprintf(message, args...)
}
