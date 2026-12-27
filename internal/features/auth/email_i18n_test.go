package auth

import (
	"context"
	"strings"
	"testing"
	"time"

	"kinstack/internal/platform/email"
	"kinstack/internal/platform/i18n"
)

func newLocalizationService(t *testing.T, address string) (*Service, *email.MemorySender) {
	t.Helper()
	repository := NewMemoryRepository(time.Now)
	repository.AddUser(FindUserByUsernameResult{
		PublicID:    "usr_locale",
		Username:    "sari",
		Email:       address,
		DisplayName: "Sari",
		Role:        testAdminRole,
		IsActive:    true,
	})
	sender := email.NewMemorySender()
	service := NewService(ServiceDependency{
		Repository: repository,
		Email:      sender,
		EmailFrom:  "no-reply@kinstack.test",
		BaseURL:    "http://localhost:3000",
	})
	return service, sender
}

func TestInvitationEmailUsesRequestLocale(t *testing.T) {
	cases := []struct {
		name        string
		ctx         context.Context
		wantSubject string
		wantPrefix  string
	}{
		{
			name:        "default english",
			ctx:         context.Background(),
			wantSubject: "Join KinStack",
			wantPrefix:  "You are invited to KinStack. Activate your account: ",
		},
		{
			name:        "indonesian",
			ctx:         i18n.WithLocale(context.Background(), i18n.Indonesian),
			wantSubject: "Bergabung dengan KinStack",
			wantPrefix:  "Anda diundang ke KinStack. Aktifkan akun Anda: ",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service, sender := newLocalizationService(t, "sari@contoh.com")
			if err := service.SendInvitation(tc.ctx, "sari@contoh.com"); err != nil {
				t.Fatalf("send invitation: %v", err)
			}
			messages := sender.Messages()
			if len(messages) != 1 {
				t.Fatalf("expected one email, got %d", len(messages))
			}
			if messages[0].Subject != tc.wantSubject {
				t.Fatalf("subject = %q, want %q", messages[0].Subject, tc.wantSubject)
			}
			if !strings.HasPrefix(messages[0].TextBody, tc.wantPrefix) {
				t.Fatalf("body = %q, want prefix %q", messages[0].TextBody, tc.wantPrefix)
			}
		})
	}
}

func TestPasswordResetEmailUsesRequestLocale(t *testing.T) {
	cases := []struct {
		name        string
		ctx         context.Context
		wantSubject string
		wantPrefix  string
	}{
		{
			name:        "default english",
			ctx:         context.Background(),
			wantSubject: "Reset your KinStack password",
			wantPrefix:  "Reset your KinStack password: ",
		},
		{
			name:        "indonesian",
			ctx:         i18n.WithLocale(context.Background(), i18n.Indonesian),
			wantSubject: "Atur ulang kata sandi KinStack",
			wantPrefix:  "Atur ulang kata sandi akun KinStack Anda: ",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service, sender := newLocalizationService(t, "sari@contoh.com")
			if err := service.RequestPasswordReset(tc.ctx, "sari@contoh.com"); err != nil {
				t.Fatalf("request password reset: %v", err)
			}
			messages := sender.Messages()
			if len(messages) != 1 {
				t.Fatalf("expected one email, got %d", len(messages))
			}
			if messages[0].Subject != tc.wantSubject {
				t.Fatalf("subject = %q, want %q", messages[0].Subject, tc.wantSubject)
			}
			if !strings.HasPrefix(messages[0].TextBody, tc.wantPrefix) {
				t.Fatalf("body = %q, want prefix %q", messages[0].TextBody, tc.wantPrefix)
			}
		})
	}
}
