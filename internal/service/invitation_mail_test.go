package service

import (
	"strings"
	"testing"
	"time"

	"corporate-workspace/internal/domain"
)

func TestBuildInvitationMessage(t *testing.T) {
	template, _ := domain.DefaultNotificationTemplate(domain.NotificationTemplateInvitation)
	message := buildInvitationMessage(template, Invitation{
		Email:       "ivan@alpha.example",
		FullName:    "Иван <b>Петров</b>",
		CompanyName: "Альфа & Ко",
		Link:        "https://workspace.example/invite/abc",
		TimeZone:    "Asia/Vladivostok",
		ExpiresAt:   time.Date(2026, 12, 6, 0, 0, 0, 0, time.UTC),
	})

	if message.To != "ivan@alpha.example" || message.Subject != "Приглашение в «Альфа & Ко»" {
		t.Errorf("envelope: %+v", message)
	}

	if !strings.Contains(message.Text, "https://workspace.example/invite/abc") ||
		!strings.Contains(message.Text, "06.12.2026 10:00") {
		t.Errorf("text body: %q", message.Text)
	}

	if strings.Contains(message.HTML, "<b>") || !strings.Contains(message.HTML, "&lt;b&gt;") ||
		!strings.Contains(message.HTML, "Альфа &amp; Ко") ||
		!strings.Contains(message.HTML, `href="https://workspace.example/invite/abc"`) {
		t.Errorf("html body must escape user data: %q", message.HTML)
	}
}
