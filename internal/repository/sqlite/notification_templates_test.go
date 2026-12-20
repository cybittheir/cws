package sqlite

import (
	"context"
	"testing"
)

func TestNotificationTemplateLifecycleAndIsolation(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	_, found, err := store.NotificationTemplate(ctx, 1, "birthdays")
	if err != nil {
		t.Fatalf("NotificationTemplate() = %v", err)
	}
	if found {
		t.Fatal("new company must not have saved templates")
	}

	templates, err := store.NotificationTemplates(ctx, 1)
	if err != nil || len(templates) != 0 {
		t.Fatalf("NotificationTemplates() = %+v, %v", templates, err)
	}

	if err := store.SaveNotificationTemplate(
		ctx, 1, 1, "birthdays", "Сегодня ДР — %COMPANY%", "Привет, %NAME%!\n\n%LIST%",
	); err != nil {
		t.Fatalf("SaveNotificationTemplate(insert) = %v", err)
	}

	saved, found, err := store.NotificationTemplate(ctx, 1, "birthdays")
	if err != nil || !found {
		t.Fatalf("NotificationTemplate() = %+v, %v, %v", saved, found, err)
	}
	if saved.CompanyID != 1 || saved.Kind != "birthdays" ||
		saved.Subject != "Сегодня ДР — %COMPANY%" ||
		saved.Body != "Привет, %NAME%!\n\n%LIST%" {
		t.Fatalf("saved template = %+v", saved)
	}

	if err := store.SaveNotificationTemplate(
		ctx, 0, 1, "birthdays", "Новая тема", "Новый текст",
	); err != nil {
		t.Fatalf("SaveNotificationTemplate(update) = %v", err)
	}

	saved, found, err = store.NotificationTemplate(ctx, 1, "birthdays")
	if err != nil || !found {
		t.Fatalf("NotificationTemplate() after update = %+v, %v, %v", saved, found, err)
	}
	if saved.Subject != "Новая тема" || saved.Body != "Новый текст" {
		t.Fatalf("updated template = %+v", saved)
	}

	saved, found, err = store.NotificationTemplate(ctx, 2, "birthdays")
	if err != nil || found || saved.Subject != "" {
		t.Fatalf("company 2 template = %+v, %v, %v; want not found", saved, found, err)
	}

	if err := store.SaveNotificationTemplate(
		ctx, 1, 1, "vacation", "x", "y",
	); err == nil {
		t.Fatal("unknown template kind must be rejected by the schema")
	}

	templates, err = store.NotificationTemplates(ctx, 1)
	if err != nil {
		t.Fatalf("NotificationTemplates() = %v", err)
	}
	if len(templates) != 1 || templates[0].Kind != "birthdays" {
		t.Fatalf("templates = %+v", templates)
	}

	var auditCount int
	if err := store.db.QueryRowContext(ctx, `
SELECT count(*) FROM audit_logs
WHERE company_id = 1 AND action = 'notification_template.updated'
`).Scan(&auditCount); err != nil {
		t.Fatalf("count template audit = %v", err)
	}
	if auditCount != 2 {
		t.Fatalf("template audit records = %d, want 2", auditCount)
	}
}
