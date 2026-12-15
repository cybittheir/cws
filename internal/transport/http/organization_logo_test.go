package http

import (
	"bytes"
	"context"
	"io"
	"log"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"corporate-workspace/internal/config"
	"corporate-workspace/internal/repository/sqlite"
	"corporate-workspace/internal/service"
)

func newLogoTestHandler(t *testing.T, uploads string) *Handler {
	t.Helper()

	store, err := sqlite.Open(filepath.Join(t.TempDir(), "test.db"), true)
	if err != nil {
		t.Fatalf("sqlite.Open() = %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	box, err := service.NewSecretBox("00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff")
	if err != nil {
		t.Fatalf("NewSecretBox() = %v", err)
	}

	cfg := testConfig(t, func(cfg *config.Config) {
		cfg.Paths.Uploads = uploads
	})

	return &Handler{
		cfg:           cfg,
		logger:        log.New(io.Discard, "", 0),
		store:         store,
		organizations: service.NewOrganizationService(store),
		settings:      service.NewSettingsService(store, box),
		hosts:         service.NewHostService(store, cfg.PublicBaseURL, cfg.IsAdminHost),
	}
}

func logoUploadRequest(t *testing.T, data []byte) *http.Request {
	t.Helper()

	var body bytes.Buffer

	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("logo", "logo.png")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodPost, "/management/organizations/1/settings/logo", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.SetPathValue("id", "1")

	session := sessionForUser(testUser())
	session.IsSystemAdmin = true

	return addTestUser(withAdminHost(req), session, "valid-csrf")
}

func TestOrganizationLogoUploadStoresPngAndReplacesOldFile(t *testing.T) {
	uploads := t.TempDir()
	h := newLogoTestHandler(t, uploads)

	first := append(append([]byte{}, pngSignature...), []byte("first image")...)

	rec := httptest.NewRecorder()
	h.organizationLogoUpload(rec, logoUploadRequest(t, first))

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d; body:\n%s", rec.Code, http.StatusSeeOther, rec.Body.String())
	}

	company, err := h.store.GetCompany(context.Background(), 1)
	if err != nil {
		t.Fatalf("GetCompany() = %v", err)
	}

	if company.LogoImage == "" {
		t.Fatal("logo path was not stored")
	}

	firstRelative := company.LogoImage

	firstPath, ok := h.companyLogoPath(company.LogoImage)
	if !ok {
		t.Fatalf("companyLogoPath(%q) rejected the stored path", company.LogoImage)
	}

	if _, err := os.Stat(firstPath); err != nil {
		t.Fatalf("uploaded logo is missing: %v", err)
	}

	second := append(append([]byte{}, pngSignature...), []byte("second image")...)

	rec = httptest.NewRecorder()
	h.organizationLogoUpload(rec, logoUploadRequest(t, second))

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d, want %d; body:\n%s", rec.Code, http.StatusSeeOther, rec.Body.String())
	}

	company, err = h.store.GetCompany(context.Background(), 1)
	if err != nil {
		t.Fatalf("GetCompany() = %v", err)
	}

	if company.LogoImage == "" || company.LogoImage == firstRelative {
		t.Fatalf("logo path was not replaced: %q", company.LogoImage)
	}

	if _, err := os.Stat(firstPath); !os.IsNotExist(err) {
		t.Fatalf("old logo file still exists: %v", err)
	}
}

func TestCompanyLogoPathRejectsTraversal(t *testing.T) {
	h := &Handler{cfg: testConfig(t, func(cfg *config.Config) {
		cfg.Paths.Uploads = t.TempDir()
	})}

	for _, value := range []string{"", ".", "../secret", "logos/../../secret", "/etc/passwd", `C:\secret`} {
		if _, ok := h.companyLogoPath(value); ok {
			t.Errorf("companyLogoPath(%q) accepted an unsafe path", value)
		}
	}

	if _, ok := h.companyLogoPath("logos/company-1.png"); !ok {
		t.Error("companyLogoPath rejected a normal logo path")
	}
}
