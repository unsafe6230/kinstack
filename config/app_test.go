package config

import (
	"strings"
	"testing"
	"time"
)

func TestAppConfigLoadAndValidate(t *testing.T) {
	t.Setenv("APP_PORT", "3010")
	t.Setenv("AUTH_RATE_LIMIT_MAX", "17")
	t.Setenv("AUTH_RATE_LIMIT_WINDOW", "45s")

	var cfg AppConfig
	cfg.Load()

	if cfg.Port != 3010 || cfg.AuthRateLimitMax != 17 ||
		cfg.AuthRateLimitWindow != 45*time.Second {
		t.Fatalf("unexpected app config: %#v", cfg)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid app config rejected: %v", err)
	}
}

func TestAppConfigRejectsMalformedPort(t *testing.T) {
	t.Setenv("APP_PORT", "not-a-port")
	defer func() {
		if recovered := recover(); recovered == nil ||
			!strings.Contains(recovered.(error).Error(), "APP_PORT") {
			t.Fatalf("panic=%v, want APP_PORT parsing panic", recovered)
		}
	}()
	var cfg AppConfig
	cfg.Load()
}

func TestAppConfigRejectsInvalidAuthRateLimit(t *testing.T) {
	cfg := AppConfig{
		Name:                   "KinStack",
		Env:                    "development",
		Timezone:               "UTC",
		URL:                    "http://localhost:3000",
		Port:                   3000,
		SessionIdleTimeout:     time.Hour,
		SessionAbsoluteTimeout: time.Hour,
		AuthRateLimitMax:       0,
		AuthRateLimitWindow:    time.Minute,
		APIRateLimitMax:        10,
		APIRateLimitWindow:     time.Minute,
		HTTPBodyLimit:          12 << 20,
		HTTPReadTimeout:        time.Second,
		HTTPWriteTimeout:       time.Second,
		HTTPIdleTimeout:        time.Second,
	}
	if err := cfg.Validate(); err == nil ||
		!strings.Contains(err.Error(), "auth rate limit") {
		t.Fatalf("expected auth rate limit validation error, got %v", err)
	}
}

func TestAppConfigProductionRequiresHTTPS(t *testing.T) {
	cfg := AppConfig{
		Name:                   "KinStack",
		Env:                    "production",
		Timezone:               "UTC",
		URL:                    "http://app.example.test",
		Port:                   3000,
		SessionIdleTimeout:     time.Hour,
		SessionAbsoluteTimeout: time.Hour,
		AuthRateLimitMax:       5,
		AuthRateLimitWindow:    time.Minute,
		APIRateLimitMax:        10,
		APIRateLimitWindow:     time.Minute,
		HTTPBodyLimit:          12 << 20,
		HTTPReadTimeout:        time.Second,
		HTTPWriteTimeout:       time.Second,
		HTTPIdleTimeout:        time.Second,
	}
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "HTTPS") {
		t.Fatalf("expected HTTPS validation error, got %v", err)
	}
}

func TestAppConfigRequiresStrongBreakGlassSecret(t *testing.T) {
	cfg := AppConfig{
		Name:                   "KinStack",
		Env:                    "development",
		Timezone:               "UTC",
		URL:                    "http://localhost:3000",
		Port:                   3000,
		SessionIdleTimeout:     time.Hour,
		SessionAbsoluteTimeout: time.Hour,
		AuthRateLimitMax:       5,
		AuthRateLimitWindow:    time.Minute,
		APIRateLimitMax:        10,
		APIRateLimitWindow:     time.Minute,
		HTTPBodyLimit:          12 << 20,
		HTTPReadTimeout:        time.Second,
		HTTPWriteTimeout:       time.Second,
		HTTPIdleTimeout:        time.Minute,
		AccessKey:              "superadmin",
		SecretKey:              strings.Repeat("x", 31),
	}
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "SECRET_KEY") {
		t.Fatalf("expected short SECRET_KEY rejection, got %v", err)
	}

	cfg.SecretKey = strings.Repeat("x", 32)
	if err := cfg.Validate(); err != nil {
		t.Fatalf("32-byte SECRET_KEY should be accepted: %v", err)
	}
}

func TestTrustedProxiesAcceptsAddressesAndRejectsNames(t *testing.T) {
	cfg := AppConfig{
		Name:                   "KinStack",
		Env:                    "production",
		Timezone:               "UTC",
		URL:                    "https://example.test",
		Port:                   3000,
		SessionIdleTimeout:     time.Hour,
		SessionAbsoluteTimeout: time.Hour,
		AuthRateLimitMax:       10,
		AuthRateLimitWindow:    time.Minute,
		APIRateLimitMax:        10,
		APIRateLimitWindow:     time.Minute,
		HTTPBodyLimit:          1024,
		HTTPReadTimeout:        time.Second,
		HTTPWriteTimeout:       time.Second,
		HTTPIdleTimeout:        time.Second,
		AccessKey:              "superadmin",
		SecretKey:              "q4Rz!Kw9tP2mXb7VnHc5YdL8sJfG3aEw",
	}
	cfg.TrustedProxies = []string{"203.0.113.7", "10.0.0.0/8", "2001:db8::/32"}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid proxies rejected: %v", err)
	}

	cfg.TrustedProxies = []string{"proxy.internal"}
	if err := cfg.Validate(); err == nil {
		t.Fatal("hostnames must not be accepted as trusted proxies")
	}
}

func TestAppConfigRejectsInvalidSessionAbsoluteTimeout(t *testing.T) {
	t.Setenv("APP_NAME", "KinStack")
	t.Setenv("APP_ENV", "development")
	t.Setenv("APP_URL", "http://localhost:3000")
	t.Setenv("APP_PORT", "3000")
	t.Setenv("APP_BODY_LIMIT_MB", "12")
	for _, value := range []string{"0s", "-1h"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("SESSION_ABSOLUTE_TIMEOUT", value)
			var cfg AppConfig
			cfg.Load()
			if err := cfg.Validate(); err == nil ||
				!strings.Contains(err.Error(), "SESSION_ABSOLUTE_TIMEOUT") {
				t.Fatalf("expected SESSION_ABSOLUTE_TIMEOUT validation error, got %v", err)
			}
		})
	}
}

func TestAppConfigSessionTimeoutDefaults(t *testing.T) {
	t.Setenv("SESSION_IDLE_TIMEOUT", "")
	t.Setenv("SESSION_ABSOLUTE_TIMEOUT", "")

	var cfg AppConfig
	cfg.Load()

	if cfg.SessionIdleTimeout != 30*time.Minute {
		t.Fatalf("SESSION_IDLE_TIMEOUT default = %s, want 30m", cfg.SessionIdleTimeout)
	}
	if cfg.SessionAbsoluteTimeout != 12*time.Hour {
		t.Fatalf("SESSION_ABSOLUTE_TIMEOUT default = %s, want 12h", cfg.SessionAbsoluteTimeout)
	}
}

func TestAppConfigSessionTimeoutOverrides(t *testing.T) {
	t.Setenv("SESSION_IDLE_TIMEOUT", "45m")
	t.Setenv("SESSION_ABSOLUTE_TIMEOUT", "36h")

	var cfg AppConfig
	cfg.Load()

	if cfg.SessionIdleTimeout != 45*time.Minute {
		t.Fatalf("SESSION_IDLE_TIMEOUT = %s, want 45m", cfg.SessionIdleTimeout)
	}
	if cfg.SessionAbsoluteTimeout != 36*time.Hour {
		t.Fatalf("SESSION_ABSOLUTE_TIMEOUT = %s, want 36h", cfg.SessionAbsoluteTimeout)
	}
}

func TestAppConfigTimezoneDefaultsToUTC(t *testing.T) {
	t.Setenv("APP_TIMEZONE", "")

	var cfg AppConfig
	cfg.Load()

	if cfg.Timezone != "UTC" {
		t.Fatalf("APP_TIMEZONE default = %q, want UTC", cfg.Timezone)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("default timezone rejected: %v", err)
	}
}

func TestAppConfigAcceptsIANATimezone(t *testing.T) {
	t.Setenv("APP_TIMEZONE", "Asia/Jakarta")

	var cfg AppConfig
	cfg.Load()

	if cfg.Timezone != "Asia/Jakarta" {
		t.Fatalf("APP_TIMEZONE = %q, want Asia/Jakarta", cfg.Timezone)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid IANA timezone rejected: %v", err)
	}
}

func TestAppConfigRejectsInvalidTimezone(t *testing.T) {
	cases := []struct {
		name     string
		timezone string
	}{
		{name: "unknown zone", timezone: "Mars/Olympus_Mons"},
		{name: "empty zone", timezone: ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := AppConfig{
				Name:                   "KinStack",
				Env:                    "development",
				Timezone:               tc.timezone,
				URL:                    "http://localhost:3000",
				Port:                   3000,
				SessionIdleTimeout:     time.Hour,
				SessionAbsoluteTimeout: time.Hour,
				AuthRateLimitMax:       10,
				AuthRateLimitWindow:    time.Minute,
				APIRateLimitMax:        10,
				APIRateLimitWindow:     time.Minute,
				HTTPBodyLimit:          12 << 20,
				HTTPReadTimeout:        time.Second,
				HTTPWriteTimeout:       time.Second,
				HTTPIdleTimeout:        time.Second,
			}
			err := cfg.Validate()
			if err == nil || !strings.Contains(err.Error(), "APP_TIMEZONE") {
				t.Fatalf("expected APP_TIMEZONE validation error, got %v", err)
			}
		})
	}
}
