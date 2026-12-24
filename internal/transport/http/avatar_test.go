package http

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"corporate-workspace/internal/config"
	"corporate-workspace/internal/domain"
)

func newAvatarTestHandler(t *testing.T) (*Handler, string) {
	t.Helper()

	uploads := t.TempDir()
	cfg := testConfig(t, func(cfg *config.Config) {
		cfg.Paths.Uploads = uploads
	})

	return newFormTestHandler(t, cfg), uploads
}

func testAvatarPNG(t *testing.T) []byte {
	t.Helper()

	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			img.Set(x, y, color.RGBA{R: 64, G: 128, B: 220, A: 255})
		}
	}

	var buffer bytes.Buffer
	if err := png.Encode(&buffer, img); err != nil {
		t.Fatalf("png.Encode() = %v", err)
	}

	return buffer.Bytes()
}

func avatarUploadRequest(
	t *testing.T,
	session domain.SessionContext,
	data []byte,
	extra map[string]string,
) *http.Request {
	t.Helper()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for key, value := range extra {
		if err := writer.WriteField(key, value); err != nil {
			t.Fatalf("WriteField(%q) = %v", key, err)
		}
	}
	part, err := writer.CreateFormFile("avatar", "avatar.png")
	if err != nil {
		t.Fatalf("CreateFormFile() = %v", err)
	}
	if _, err := part.Write(data); err != nil {
		t.Fatalf("write avatar = %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer = %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/profile/avatar", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())

	return addTestUser(req, session, "valid-csrf")
}

func avatarDeleteRequest(session domain.SessionContext) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/profile/avatar/delete", nil)
	return addTestUser(req, session, "valid-csrf")
}

func TestAvatarFallbackInitialsInCardListsAndProfile(t *testing.T) {
	h, _ := newAvatarTestHandler(t)

	admin, err := h.store.UserByID(context.Background(), 1)
	if err != nil {
		t.Fatalf("UserByID(admin) = %v", err)
	}
	employee, err := h.store.UserByID(context.Background(), 2)
	if err != nil {
		t.Fatalf("UserByID(employee) = %v", err)
	}
	adminSession := sessionForUser(admin)
	employeeSession := sessionForUser(employee)

	fallback := func(initials string) string {
		return `<span class="avatar" aria-hidden="true">` + initials + `</span>`
	}

	req := httptest.NewRequest(http.MethodGet, "/directory/employees/2", nil)
	req.SetPathValue("id", "2")
	req = addTestUser(req, adminSession, "csrf-token")
	rec := httptest.NewRecorder()
	h.employeeCard(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("employee card status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), fallback("ИП")) {
		t.Error("employee card does not show fallback initials ИП")
	}

	for name, request := range map[string]*http.Request{
		"directory": func() *http.Request {
			req := httptest.NewRequest(http.MethodGet, "/directory", nil)
			return addTestUser(req, adminSession, "csrf-token")
		}(),
		"accounts": func() *http.Request {
			req := httptest.NewRequest(http.MethodGet, "/accounts", nil)
			return addTestUser(req, adminSession, "csrf-token")
		}(),
	} {
		rec := httptest.NewRecorder()
		if name == "directory" {
			h.directory(rec, request)
		} else {
			h.accountsList(rec, request)
		}
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", name, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), fallback("ИП")) {
			t.Errorf("%s does not show fallback initials ИП", name)
		}
	}

	req = httptest.NewRequest(http.MethodGet, "/profile", nil)
	req = addTestUser(req, employeeSession, "csrf-token")
	rec = httptest.NewRecorder()
	h.profile(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("profile status = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), fallback("ИП")) {
		t.Error("profile card does not show fallback initials ИП")
	}
}

func TestAvatarUploadServeDisplayAndDeleteByOwner(t *testing.T) {
	h, uploads := newAvatarTestHandler(t)
	ctx := context.Background()

	admin, err := h.store.UserByID(ctx, 1)
	if err != nil {
		t.Fatalf("UserByID(admin) = %v", err)
	}
	employee, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatalf("UserByID(employee) = %v", err)
	}
	adminSession := sessionForUser(admin)
	employeeSession := sessionForUser(employee)

	imageData := testAvatarPNG(t)

	// The extra user_id field must be ignored: only the signed-in user's
	// avatar is changed.
	rec := httptest.NewRecorder()
	h.avatarUpload(rec, avatarUploadRequest(
		t, employeeSession, imageData, map[string]string{"user_id": "1"},
	))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("avatar upload status = %d, want 303; body: %s", rec.Code, rec.Body.String())
	}
	if location := rec.Header().Get("Location"); location != "/profile/edit?avatar=saved" {
		t.Errorf("avatar upload Location = %q", location)
	}

	updated, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatalf("UserByID(employee after upload) = %v", err)
	}
	if updated.AvatarImage == "" {
		t.Fatal("uploaded avatar path was not stored")
	}
	adminAfter, err := h.store.UserByID(ctx, 1)
	if err != nil {
		t.Fatalf("UserByID(admin after upload) = %v", err)
	}
	if adminAfter.AvatarImage != "" {
		t.Fatalf("upload as employee changed admin avatar: %q", adminAfter.AvatarImage)
	}

	avatarFile := filepath.Join(uploads, filepath.FromSlash(updated.AvatarImage))
	storedData, err := os.ReadFile(avatarFile)
	if err != nil || len(storedData) == 0 {
		t.Fatalf("stored avatar file = %v, bytes = %d", err, len(storedData))
	}
	if _, _, err := image.DecodeConfig(bytes.NewReader(storedData)); err != nil {
		t.Fatalf("stored avatar is not a valid image: %v", err)
	}
	avatarURL := updated.AvatarURL()
	if !strings.HasPrefix(avatarURL, "/avatars/2?v=") {
		t.Fatalf("avatar URL = %q, want /avatars/2?v=...", avatarURL)
	}

	req := httptest.NewRequest(http.MethodGet, "/avatars/2", nil)
	req.SetPathValue("id", "2")
	req = addTestUser(req, adminSession, "csrf-token")
	rec = httptest.NewRecorder()
	h.avatarImage(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("avatar serve status = %d, want 200", rec.Code)
	}
	if rec.Header().Get("Content-Type") != "image/png" {
		t.Errorf("avatar Content-Type = %q, want image/png", rec.Header().Get("Content-Type"))
	}
	if !bytes.Equal(rec.Body.Bytes(), storedData) {
		t.Error("served avatar bytes differ from stored image")
	}

	// The uploaded avatar is shown in the profile, card, directory and accounts list.
	req = httptest.NewRequest(http.MethodGet, "/profile/edit", nil)
	req = addTestUser(req, employeeSession, "csrf-token")
	rec = httptest.NewRecorder()
	h.edit(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("profile edit status = %d, want 200", rec.Code)
	}
	profileEditBody := rec.Body.String()
	for _, want := range []string{
		`src="` + avatarURL + `"`,
		`action="/profile/avatar"`,
		`name="avatar"`,
		"Удалить фото",
	} {
		if !strings.Contains(profileEditBody, want) {
			t.Errorf("profile edit page does not contain %q", want)
		}
	}

	pages := map[string]struct {
		handler http.HandlerFunc
		req     *http.Request
	}{
		"employee card": {
			handler: h.employeeCard,
			req: func() *http.Request {
				req := httptest.NewRequest(http.MethodGet, "/directory/employees/2", nil)
				req.SetPathValue("id", "2")
				return addTestUser(req, adminSession, "csrf-token")
			}(),
		},
		"directory": {
			handler: h.directory,
			req:     addTestUser(httptest.NewRequest(http.MethodGet, "/directory", nil), adminSession, "csrf-token"),
		},
		"accounts": {
			handler: h.accountsList,
			req:     addTestUser(httptest.NewRequest(http.MethodGet, "/accounts", nil), adminSession, "csrf-token"),
		},
		"profile": {
			handler: h.profile,
			req:     addTestUser(httptest.NewRequest(http.MethodGet, "/profile", nil), employeeSession, "csrf-token"),
		},
	}
	for name, page := range pages {
		rec := httptest.NewRecorder()
		page.handler(rec, page.req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want 200", name, rec.Code)
		}
		if !strings.Contains(rec.Body.String(), `src="`+avatarURL+`"`) {
			t.Errorf("%s does not render the uploaded avatar", name)
		}
	}

	// The owner can delete the avatar; the old file and route disappear and
	// the interface falls back to initials.
	rec = httptest.NewRecorder()
	h.avatarDelete(rec, avatarDeleteRequest(sessionForUser(updated)))
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("avatar delete status = %d, want 303", rec.Code)
	}
	if location := rec.Header().Get("Location"); location != "/profile/edit?avatar=deleted" {
		t.Errorf("avatar delete Location = %q", location)
	}
	if _, err := os.Stat(avatarFile); !os.IsNotExist(err) {
		t.Errorf("old avatar file still exists or stat failed: %v", err)
	}
	cleared, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatalf("UserByID(employee after delete) = %v", err)
	}
	if cleared.AvatarImage != "" {
		t.Errorf("avatar path after delete = %q, want empty", cleared.AvatarImage)
	}

	req = httptest.NewRequest(http.MethodGet, "/avatars/2", nil)
	req.SetPathValue("id", "2")
	req = addTestUser(req, adminSession, "csrf-token")
	rec = httptest.NewRecorder()
	h.avatarImage(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Errorf("deleted avatar status = %d, want 404", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/profile/edit?avatar=deleted", nil)
	req = addTestUser(req, employeeSession, "csrf-token")
	rec = httptest.NewRecorder()
	h.edit(rec, req)
	body := rec.Body.String()
	if !strings.Contains(body, msgAvatarDeleted) {
		t.Error("profile edit page does not show the avatar deleted notice")
	}
	if !strings.Contains(body, `<span class="avatar" aria-hidden="true">ИП</span>`) {
		t.Error("profile edit page does not fall back to initials after deletion")
	}
	if strings.Contains(body, "Удалить фото") {
		t.Error("profile edit page offers deletion when no avatar exists")
	}
}

func TestAvatarUploadThroughCSRFMultipartMiddleware(t *testing.T) {
	h, _ := newAvatarTestHandler(t)
	ctx := context.Background()

	employee, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatalf("UserByID(employee) = %v", err)
	}
	req := avatarUploadRequest(
		t,
		sessionForUser(employee),
		testAvatarPNG(t),
		map[string]string{"csrf_token": "valid-csrf"},
	)

	wrapped := limitBody(maxAvatarBytes+(2<<20), h.csrf(h.avatarUpload))
	rec := httptest.NewRecorder()
	wrapped(rec, req)

	if rec.Code != http.StatusSeeOther {
		t.Fatalf("avatar upload through CSRF middleware = %d, want 303; body: %s",
			rec.Code, rec.Body.String())
	}
	updated, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatalf("UserByID() = %v", err)
	}
	if updated.AvatarImage == "" {
		t.Fatal("avatar path was not stored through the middleware chain")
	}
}

func TestAvatarUploadValidationAndNoAdminUploadForm(t *testing.T) {
	h, uploads := newAvatarTestHandler(t)
	ctx := context.Background()

	employee, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatalf("UserByID(employee) = %v", err)
	}
	employeeSession := sessionForUser(employee)

	rec := httptest.NewRecorder()
	h.avatarUpload(rec, avatarUploadRequest(
		t, employeeSession, []byte("not an image"), nil,
	))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), msgAvatarInvalid) {
		t.Fatalf("invalid avatar response = %d, contains message = %v",
			rec.Code, strings.Contains(rec.Body.String(), msgAvatarInvalid))
	}
	after, err := h.store.UserByID(ctx, 2)
	if err != nil {
		t.Fatalf("UserByID() = %v", err)
	}
	if after.AvatarImage != "" {
		t.Errorf("invalid upload stored avatar path %q", after.AvatarImage)
	}
	if entries, err := os.ReadDir(filepath.Join(uploads, "avatars")); err == nil && len(entries) > 0 {
		t.Errorf("invalid upload left files in avatars directory: %v", entries)
	}

	// Avatar upload is only part of the user's own profile, not the
	// administrator account edit form.
	admin, err := h.store.UserByID(ctx, 1)
	if err != nil {
		t.Fatalf("UserByID(admin) = %v", err)
	}
	req := httptest.NewRequest(http.MethodGet, "/accounts/2/edit", nil)
	req.SetPathValue("id", "2")
	req = addTestUser(req, sessionForUser(admin), "csrf-token")
	rec = httptest.NewRecorder()
	h.accountEdit(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("account edit status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	if strings.Contains(body, `name="avatar"`) ||
		strings.Contains(body, `action="/profile/avatar"`) {
		t.Error("account edit form must not offer avatar upload")
	}
	if !strings.Contains(body, `<span class="avatar" aria-hidden="true">ИП</span>`) {
		t.Error("account edit card does not show fallback initials ИП")
	}
}
