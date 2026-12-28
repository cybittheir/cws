package domain

import (
	"strings"
	"testing"
)

func TestNotificationTemplateInfosCoverAllKinds(t *testing.T) {
	infos := NotificationTemplateInfos()

	want := []string{
		NotificationTemplateBirthdays,
		NotificationTemplateVacations,
		NotificationTemplateInvitation,
		NotificationTemplateBooking,
		NotificationTemplateEvent,
		NotificationTemplateDutyDayBefore,
		NotificationTemplateDutyHourBefore,
		NotificationTemplateDutyDepartmentDaily,
		NotificationTemplateOnboardingManager,
		NotificationTemplateOnboardingExecutor,
		NotificationTemplateOnboardingSysadmin,
		NotificationTemplateOnboardingReminder,
		NotificationTemplateOnboardingDeletion,
		NotificationTemplateOnboardingInvitation,
	}
	if len(infos) != len(want) {
		t.Fatalf("infos = %d, want %d", len(infos), len(want))
	}

	for i, info := range infos {
		if info.Kind != want[i] {
			t.Errorf("info %d kind = %q, want %q", i, info.Kind, want[i])
		}
		if info.Label == "" || info.DefaultSubject == "" || info.DefaultBody == "" {
			t.Errorf("info %q is incomplete: %+v", info.Kind, info)
		}

		tokens := map[string]bool{}
		for _, variable := range info.Variables {
			tokens[variable.Token] = true
		}
		if !tokens["%NAME%"] || !tokens["%FULLNAME%"] {
			t.Errorf("info %q variables = %+v, want %%NAME%% and %%FULLNAME%%", info.Kind, info.Variables)
		}

		template, ok := DefaultNotificationTemplate(info.Kind)
		if !ok || template.Kind != info.Kind ||
			template.Subject != info.DefaultSubject || template.Body != info.DefaultBody {
			t.Errorf("DefaultNotificationTemplate(%q) = %+v, %v", info.Kind, template, ok)
		}
	}

	if _, ok := NotificationTemplateInfoFor("unknown"); ok {
		t.Error("unknown template kind must not be found")
	}
	if _, ok := DefaultNotificationTemplate("unknown"); ok {
		t.Error("unknown template kind must not have a default")
	}

	for _, kind := range []string{
		NotificationTemplateBooking,
		NotificationTemplateEvent,
	} {
		info, _ := NotificationTemplateInfoFor(kind)
		tokens := map[string]bool{}
		for _, variable := range info.Variables {
			tokens[variable.Token] = true
		}
		if !tokens["%EVENT%"] || !tokens["%EVENT_URL%"] {
			t.Errorf("info %q variables = %+v, want %%EVENT%% and %%EVENT_URL%%", kind, info.Variables)
		}

		template, _ := DefaultNotificationTemplate(kind)
		if !strings.Contains(template.Body, "%EVENT%") ||
			!strings.Contains(template.Body, "%EVENT_URL%") {
			t.Errorf("default %q body = %q, want %%EVENT%% and %%EVENT_URL%%", kind, template.Body)
		}
	}
}
