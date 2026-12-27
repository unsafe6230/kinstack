package i18n

import (
	"context"
	"testing"
)

func TestTranslateEnglishCatalog(t *testing.T) {
	if got, want := T("auth.invalid_credentials"), "Incorrect username or password."; got != want {
		t.Fatalf("T() = %q, want %q", got, want)
	}
	if got, want := T(
		"auth.account_locked",
	), "Too many sign-in attempts. Try again later."; got != want {
		t.Fatalf("T() = %q, want %q", got, want)
	}
}

func TestTranslateIndonesianCatalog(t *testing.T) {
	if got, want := TLocale(
		Indonesian,
		"auth.invalid_credentials",
	), "Nama pengguna atau kata sandi salah."; got != want {
		t.Fatalf("TLocale() = %q, want %q", got, want)
	}
	if got, want := TLocale(
		Indonesian,
		"auth.account_locked",
	), "Terlalu banyak percobaan masuk. Coba lagi nanti."; got != want {
		t.Fatalf("TLocale() = %q, want %q", got, want)
	}
}

func TestTranslateArguments(t *testing.T) {
	if got, want := T(
		"profile.new_password_min",
		12,
	), "New password must be at least 12 characters."; got != want {
		t.Fatalf("T() = %q, want %q", got, want)
	}
	if got, want := TLocale(
		Indonesian,
		"profile.new_password_min",
		12,
	), "Kata sandi baru minimal 12 karakter."; got != want {
		t.Fatalf("TLocale(id) = %q, want %q", got, want)
	}
}

func TestNormalizeLocale(t *testing.T) {
	cases := map[Locale]Locale{
		Indonesian:           Indonesian,
		Locale("id-ID"):      Indonesian,
		Locale("ID_id"):      Indonesian,
		Locale(" id "):       Indonesian,
		English:              English,
		Locale("en-US"):      English,
		Locale("fr"):         English,
		Locale(""):           English,
		Locale("identifier"): English,
	}
	for input, want := range cases {
		if got := Normalize(input); got != want {
			t.Errorf("Normalize(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestResolveAndFallbackLocale(t *testing.T) {
	resolveCases := map[string]Locale{
		"id-ID,id;q=0.9,en;q=0.8": Indonesian,
		"id-ID":                   Indonesian,
		"id":                      Indonesian,
		"en-US,en;q=0.9,id;q=0.8": English,
		"fr-FR,id;q=0.9,en;q=0.8": Indonesian,
		"en;q=0.8,id;q=0.9":       Indonesian,
		"id;q=0,en;q=0.5":         English,
		"fr-FR":                   English,
		"":                        English,
	}
	for raw, want := range resolveCases {
		if got := Resolve(raw); got != want {
			t.Errorf("Resolve(%q) = %q, want %q", raw, got, want)
		}
	}
	if got := TLocale(
		Locale("fr"),
		"auth.invalid_credentials",
	); got != "Incorrect username or password." {
		t.Fatalf("TLocale() fallback = %q", got)
	}
	if got := T("missing.key"); got != "missing.key" {
		t.Fatalf("T() missing = %q, want key", got)
	}
}

func TestLocaleContext(t *testing.T) {
	if got := FromContext(context.Background()); got != English {
		t.Fatalf("FromContext(background) = %q, want %q", got, English)
	}
	ctx := WithLocale(context.Background(), Indonesian)
	if got := FromContext(ctx); got != Indonesian {
		t.Fatalf("FromContext(id) = %q, want %q", got, Indonesian)
	}
	if got := FromContext(WithLocale(context.Background(), Locale("fr"))); got != English {
		t.Fatalf("unknown context locale must fall back to English, got %q", got)
	}
	if got := TLocale(
		FromContext(ctx),
		"auth.invitation_subject",
	); got != "Bergabung dengan KinStack" {
		t.Fatalf("context translation = %q", got)
	}
}
