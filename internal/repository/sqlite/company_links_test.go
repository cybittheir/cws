package sqlite

import (
	"context"
	"errors"
	"testing"

	"corporate-workspace/internal/repository"
)

func TestCompanyLinksLifecycleAndIsolation(t *testing.T) {
	store := openTestStore(t)
	ctx := context.Background()

	links, err := store.CompanyLinks(ctx, 1)
	if err != nil {
		t.Fatalf("CompanyLinks() = %v", err)
	}
	if len(links) != 0 {
		t.Fatalf("CompanyLinks() = %+v, want none", links)
	}

	wiki, err := store.CreateCompanyLink(ctx, 1, 1, "Корпоративная вики", "https://wiki.alpha.example")
	if err != nil {
		t.Fatalf("CreateCompanyLink(wiki) = %v", err)
	}
	if wiki.ID == 0 || wiki.CompanyID != 1 || wiki.Title != "Корпоративная вики" ||
		wiki.URL != "https://wiki.alpha.example" {
		t.Fatalf("created wiki = %+v", wiki)
	}

	hr, err := store.CreateCompanyLink(ctx, 0, 1, "HR-портал", "http://hr.alpha.example")
	if err != nil {
		t.Fatalf("CreateCompanyLink(hr) = %v", err)
	}

	other, err := store.CreateCompanyLink(ctx, 1, 2, "Сайт Беты", "https://beta.example")
	if err != nil {
		t.Fatalf("CreateCompanyLink(other company) = %v", err)
	}

	links, err = store.CompanyLinks(ctx, 1)
	if err != nil {
		t.Fatalf("CompanyLinks() = %v", err)
	}
	if len(links) != 2 || links[0].ID != wiki.ID || links[1].ID != hr.ID {
		t.Fatalf("company 1 links = %+v, want wiki then hr", links)
	}

	otherLinks, err := store.CompanyLinks(ctx, 2)
	if err != nil {
		t.Fatalf("CompanyLinks(2) = %v", err)
	}
	if len(otherLinks) != 1 || otherLinks[0].ID != other.ID {
		t.Fatalf("company 2 links = %+v, want only its own link", otherLinks)
	}

	if err := store.UpdateCompanyLink(ctx, 1, 1, wiki.ID, "Вики", "https://wiki2.alpha.example"); err != nil {
		t.Fatalf("UpdateCompanyLink() = %v", err)
	}

	links, err = store.CompanyLinks(ctx, 1)
	if err != nil {
		t.Fatalf("CompanyLinks() after update = %v", err)
	}
	if links[0].Title != "Вики" || links[0].URL != "https://wiki2.alpha.example" {
		t.Fatalf("updated wiki = %+v", links[0])
	}

	// A link of another company cannot be changed or deleted through company 1.
	if err := store.UpdateCompanyLink(ctx, 1, 1, other.ID, "Чужое", "https://evil.example"); !errors.Is(err, repository.ErrCompanyLinkNotFound) {
		t.Fatalf("update foreign link error = %v, want ErrCompanyLinkNotFound", err)
	}
	if err := store.DeleteCompanyLink(ctx, 1, 1, other.ID); !errors.Is(err, repository.ErrCompanyLinkNotFound) {
		t.Fatalf("delete foreign link error = %v, want ErrCompanyLinkNotFound", err)
	}

	otherLinks, err = store.CompanyLinks(ctx, 2)
	if err != nil {
		t.Fatalf("CompanyLinks(2) after foreign changes = %v", err)
	}
	if len(otherLinks) != 1 || otherLinks[0].Title != "Сайт Беты" || otherLinks[0].URL != "https://beta.example" {
		t.Fatalf("foreign link was changed: %+v", otherLinks)
	}

	if err := store.DeleteCompanyLink(ctx, 1, 1, hr.ID); err != nil {
		t.Fatalf("DeleteCompanyLink() = %v", err)
	}
	if err := store.DeleteCompanyLink(ctx, 1, 1, hr.ID); !errors.Is(err, repository.ErrCompanyLinkNotFound) {
		t.Fatalf("second delete error = %v, want ErrCompanyLinkNotFound", err)
	}

	links, err = store.CompanyLinks(ctx, 1)
	if err != nil {
		t.Fatalf("CompanyLinks() after delete = %v", err)
	}
	if len(links) != 1 || links[0].ID != wiki.ID {
		t.Fatalf("company 1 links after delete = %+v", links)
	}

	var auditCount int
	if err := store.db.QueryRowContext(ctx, `
SELECT count(*) FROM audit_logs
WHERE company_id = 1 AND entity_type = 'company_link'
`).Scan(&auditCount); err != nil {
		t.Fatalf("count company link audit = %v", err)
	}
	if auditCount != 4 {
		t.Fatalf("company link audit records = %d, want 4", auditCount)
	}
}
