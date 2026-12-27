package i18n

// catalogs lists every shipped locale. Keep keys stable: they are part of the
// response contract used by handlers and domain errors. Both shipped catalogs
// cover the same key set; TLocale still falls back to English per key
// defensively for unknown locales or keys.
var catalogs = map[Locale]map[string]string{
	English:    english,
	Indonesian: indonesian,
}
