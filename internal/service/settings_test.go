package service

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"testing"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/mailer"
	"corporate-workspace/internal/repository"
)

type fakeSettingsStore struct {
	repository.Store

	settings   map[int]domain.CompanySettings
	updater    string
	links      []domain.CompanyLink
	nextLinkID int
	templates  map[string]domain.NotificationTemplate
}

func (f *fakeSettingsStore) CompanySettings(_ context.Context, id int) (domain.CompanySettings, error) {
	if settings, ok := f.settings[id]; ok {
		return settings, nil
	}

	return domain.DefaultCompanySettings(id), nil
}

func (f *fakeSettingsStore) SaveCompanySettings(_ context.Context, updatedBy string, settings domain.CompanySettings) error {
	if f.settings == nil {
		f.settings = map[int]domain.CompanySettings{}
	}

	f.settings[settings.CompanyID] = settings
	f.updater = updatedBy

	return nil
}

func (f *fakeSettingsStore) CompanyLinks(_ context.Context, companyID int) ([]domain.CompanyLink, error) {
	var result []domain.CompanyLink
	for _, link := range f.links {
		if link.CompanyID == companyID {
			result = append(result, link)
		}
	}

	return result, nil
}

func (f *fakeSettingsStore) CreateCompanyLink(
	_ context.Context,
	_ int,
	companyID int,
	title, linkURL string,
) (domain.CompanyLink, error) {
	if f.nextLinkID == 0 {
		f.nextLinkID = 1
	}

	link := domain.CompanyLink{
		ID:        f.nextLinkID,
		CompanyID: companyID,
		Title:     title,
		URL:       linkURL,
	}
	f.nextLinkID++
	f.links = append(f.links, link)

	return link, nil
}

func (f *fakeSettingsStore) UpdateCompanyLink(
	_ context.Context,
	_ int,
	companyID, linkID int,
	title, linkURL string,
) error {
	for i := range f.links {
		if f.links[i].ID == linkID && f.links[i].CompanyID == companyID {
			f.links[i].Title = title
			f.links[i].URL = linkURL

			return nil
		}
	}

	return repository.ErrCompanyLinkNotFound
}

func (f *fakeSettingsStore) DeleteCompanyLink(
	_ context.Context,
	_ int,
	companyID, linkID int,
) error {
	for i := range f.links {
		if f.links[i].ID == linkID && f.links[i].CompanyID == companyID {
			f.links = append(f.links[:i], f.links[i+1:]...)

			return nil
		}
	}

	return repository.ErrCompanyLinkNotFound
}

func (f *fakeSettingsStore) NotificationTemplates(
	_ context.Context,
	companyID int,
) ([]domain.NotificationTemplate, error) {
	var result []domain.NotificationTemplate
	for _, template := range f.templates {
		if template.CompanyID == companyID {
			result = append(result, template)
		}
	}

	return result, nil
}

func (f *fakeSettingsStore) NotificationTemplate(
	_ context.Context,
	companyID int,
	kind string,
) (domain.NotificationTemplate, bool, error) {
	key := templateKey(companyID, kind)
	if template, ok := f.templates[key]; ok {
		return template, true, nil
	}

	return domain.NotificationTemplate{}, false, nil
}

func (f *fakeSettingsStore) SaveNotificationTemplate(
	_ context.Context,
	_ int,
	companyID int,
	kind, subject, body string,
) error {
	if f.templates == nil {
		f.templates = map[string]domain.NotificationTemplate{}
	}

	f.templates[templateKey(companyID, kind)] = domain.NotificationTemplate{
		CompanyID: companyID,
		Kind:      kind,
		Subject:   subject,
		Body:      body,
	}

	return nil
}

func templateKey(companyID int, kind string) string {
	return strconv.Itoa(companyID) + ":" + kind
}

func validSettingsInput() SettingsInput {
	return SettingsInput{
		SMTPEnabled:     true,
		SMTPHost:        "smtp.example.com",
		SMTPPort:        587,
		SMTPSecurity:    domain.SMTPSecurityStartTLS,
		SMTPUsername:    "mailer",
		SMTPPassword:    "s3cret",
		SMTPFromAddress: "noreply@example.com",
		SMTPFromName:    "Workspace",
		ImportMaxNew:    150,
		DailyDigestTime: "09:00",
	}
}

func newSettingsFixture(t *testing.T) (*fakeSettingsStore, *SettingsService) {
	t.Helper()

	box, err := NewSecretBox(testSecretKey)
	if err != nil {
		t.Fatal(err)
	}

	store := &fakeSettingsStore{}

	return store, NewSettingsService(store, box)
}

func TestSettingsPasswordLifecycleAndIsolation(t *testing.T) {
	ctx := context.Background()
	store, svc := newSettingsFixture(t)

	var sentWith mailer.Config

	svc.send = func(_ context.Context, config mailer.Config, _ mailer.Message) error {
		sentWith = config

		return nil
	}

	if err := svc.Update(ctx, 1, "root", validSettingsInput()); err != nil {
		t.Fatalf("Update() = %v", err)
	}

	stored := store.settings[1].SMTPPasswordEnc
	if stored == "" || strings.Contains(stored, "s3cret") || store.updater != "root" {
		t.Fatalf("password must be stored encrypted: %q (by %q)", stored, store.updater)
	}

	if err := svc.SendTest(ctx, 1, "admin@example.com"); err != nil {
		t.Fatalf("SendTest() = %v", err)
	}

	if sentWith.Password != "s3cret" || sentWith.Host != "smtp.example.com" {
		t.Fatalf("decrypted config: %+v", sentWith)
	}

	if err := svc.SendTest(ctx, 2, "admin@example.com"); !errors.Is(err, ErrSMTPNotConfigured) {
		t.Fatalf("another company must not use these settings: got %v", err)
	}

	keep := validSettingsInput()
	keep.SMTPPassword = ""

	if err := svc.Update(ctx, 1, "root", keep); err != nil || store.settings[1].SMTPPasswordEnc != stored {
		t.Fatalf("empty password must keep the stored one: %v", err)
	}

	clear := validSettingsInput()
	clear.SMTPPassword = ""
	clear.ClearPassword = true

	if err := svc.Update(ctx, 1, "root", clear); err == nil {
		t.Error("enabled SMTP with a username but no password must be rejected")
	}

	clear.SMTPUsername = ""

	if err := svc.Update(ctx, 1, "root", clear); err != nil || store.settings[1].SMTPPasswordEnc != "" {
		t.Fatalf("ClearPassword: %v enc=%q", err, store.settings[1].SMTPPasswordEnc)
	}
}

func TestSettingsValidation(t *testing.T) {
	ctx := context.Background()
	_, svc := newSettingsFixture(t)

	cases := map[string]func(*SettingsInput){
		"bad port":        func(in *SettingsInput) { in.SMTPPort = 70000 },
		"bad sender":      func(in *SettingsInput) { in.SMTPFromAddress = "Имя <a@b.c>" },
		"no host":         func(in *SettingsInput) { in.SMTPHost = "" },
		"limit zero":      func(in *SettingsInput) { in.ImportMaxNew = 0 },
		"limit too small": func(in *SettingsInput) { in.ImportMaxNew = 49 },
		"limit too big":   func(in *SettingsInput) { in.ImportMaxNew = 2001 },
		"bad security":    func(in *SettingsInput) { in.SMTPSecurity = "plain" },
		"line break":      func(in *SettingsInput) { in.SMTPFromName = "A\r\nBcc: x@y.z" },
		"bad digest time": func(in *SettingsInput) { in.DailyDigestTime = "25:00" },
	}

	for name, mutate := range cases {
		input := validSettingsInput()
		mutate(&input)

		var settingsErr *SettingsError
		if err := svc.Update(ctx, 1, "root", input); !errors.As(err, &settingsErr) {
			t.Errorf("%s: error = %v, want *SettingsError", name, err)
		}
	}
}

func TestSettingsUpdatePreservesBookingScales(t *testing.T) {
	ctx := context.Background()
	store, svc := newSettingsFixture(t)

	scales := domain.DefaultCompanySettings(1)
	scales.CarBookingStartTime = "09:00"
	scales.CarBookingEndTime = "18:00"
	scales.CarBookingStepMinutes = 15
	scales.CarBookingDefaultDurationMinutes = 45
	if store.settings == nil {
		store.settings = map[int]domain.CompanySettings{}
	}
	store.settings[1] = scales

	if err := svc.Update(ctx, 1, "root", validSettingsInput()); err != nil {
		t.Fatalf("Update() = %v", err)
	}

	saved := store.settings[1]
	if saved.CarBookingStartTime != "09:00" || saved.CarBookingEndTime != "18:00" ||
		saved.CarBookingStepMinutes != 15 || saved.CarBookingDefaultDurationMinutes != 45 {
		t.Fatalf("mail update lost booking scales: %+v", saved)
	}
}

func TestUpdateBookingScales(t *testing.T) {
	ctx := context.Background()
	store, svc := newSettingsFixture(t)

	if err := svc.Update(ctx, 1, "root", validSettingsInput()); err != nil {
		t.Fatalf("Update() = %v", err)
	}
	before := store.settings[1]

	input := BookingScalesInput{
		CarStartTime:                      "09:00",
		CarEndTime:                        "18:00",
		CarStepMinutes:                    15,
		CarDefaultDurationMinutes:         45,
		MeetingRoomStartTime:              "10:00",
		MeetingRoomEndTime:                "12:00",
		MeetingRoomStepMinutes:            30,
		MeetingRoomDefaultDurationMinutes: 60,
	}
	if err := svc.UpdateBookingScales(ctx, 1, "root", input); err != nil {
		t.Fatalf("UpdateBookingScales() = %v", err)
	}

	saved := store.settings[1]
	if saved.CarBookingStartTime != "09:00" || saved.CarBookingEndTime != "18:00" ||
		saved.CarBookingStepMinutes != 15 || saved.CarBookingDefaultDurationMinutes != 45 ||
		saved.MeetingRoomBookingStartTime != "10:00" || saved.MeetingRoomBookingEndTime != "12:00" ||
		saved.MeetingRoomBookingStepMinutes != 30 || saved.MeetingRoomBookingDefaultDurationMinutes != 60 {
		t.Fatalf("booking scales = %+v", saved)
	}
	if saved.SMTPHost != before.SMTPHost || saved.SMTPPasswordEnc != before.SMTPPasswordEnc ||
		saved.DailyDigestTime != before.DailyDigestTime || saved.ImportMaxNew != before.ImportMaxNew {
		t.Fatalf("booking scale update changed mail settings: %+v", saved)
	}

	invalid := map[string]func(*BookingScalesInput){
		"bad start":         func(in *BookingScalesInput) { in.CarStartTime = "25:00" },
		"end before start":  func(in *BookingScalesInput) { in.CarEndTime = "08:00" },
		"bad step":          func(in *BookingScalesInput) { in.CarStepMinutes = 7 },
		"duration too long": func(in *BookingScalesInput) { in.CarDefaultDurationMinutes = 600 },
		"duration off step": func(in *BookingScalesInput) { in.MeetingRoomDefaultDurationMinutes = 40 },
		"room step zero":    func(in *BookingScalesInput) { in.MeetingRoomStepMinutes = 0 },
	}
	for name, mutate := range invalid {
		bad := input
		mutate(&bad)

		var settingsErr *SettingsError
		if err := svc.UpdateBookingScales(ctx, 1, "root", bad); !errors.As(err, &settingsErr) {
			t.Errorf("%s: error = %v, want *SettingsError", name, err)
		}
	}
}

func TestUpdateCalendarModulesPreservesOtherSettings(t *testing.T) {
	ctx := context.Background()
	store, svc := newSettingsFixture(t)

	if err := svc.Update(ctx, 1, "root", validSettingsInput()); err != nil {
		t.Fatalf("Update() = %v", err)
	}
	before := store.settings[1]

	if err := svc.UpdateCalendarModules(ctx, 1, "root", CalendarModulesInput{
		CarBookingEnabled:         false,
		MeetingRoomBookingEnabled: false,
		DutiesEnabled:             true,
	}); err != nil {
		t.Fatalf("UpdateCalendarModules() = %v", err)
	}

	saved := store.settings[1]
	if saved.CarBookingEnabled || saved.MeetingRoomBookingEnabled || !saved.DutiesEnabled {
		t.Fatalf("calendar modules = car:%v room:%v duties:%v, want false/false/true",
			saved.CarBookingEnabled, saved.MeetingRoomBookingEnabled, saved.DutiesEnabled)
	}
	if saved.SMTPHost != before.SMTPHost || saved.SMTPPasswordEnc != before.SMTPPasswordEnc ||
		saved.DailyDigestTime != before.DailyDigestTime || saved.ImportMaxNew != before.ImportMaxNew ||
		saved.CarBookingStartTime != before.CarBookingStartTime ||
		saved.MeetingRoomBookingEndTime != before.MeetingRoomBookingEndTime {
		t.Fatalf("calendar modules update changed other settings: %+v", saved)
	}
}

func TestSettingsWithoutSecretKey(t *testing.T) {
	svc := NewSettingsService(&fakeSettingsStore{}, nil)

	var settingsErr *SettingsError
	if err := svc.Update(context.Background(), 1, "root", validSettingsInput()); !errors.As(err, &settingsErr) {
		t.Fatalf("saving a password without a key: got %v", err)
	}
}

func TestSettingsNotificationRulesRoundTripAndValidation(t *testing.T) {
	ctx := context.Background()
	store, svc := newSettingsFixture(t)

	input := validSettingsInput()
	input.BirthdayAdvanceEnabled = true
	input.BirthdayAdvanceDays = 5
	input.BirthdayAdvanceEveryDay = true
	input.VacationReminderDays = 3
	input.VacationReminderEveryDay = true

	if err := svc.Update(ctx, 1, "root", input); err != nil {
		t.Fatalf("Update() = %v", err)
	}

	saved := store.settings[1]
	if !saved.BirthdayAdvanceEnabled || saved.BirthdayAdvanceDays != 5 || !saved.BirthdayAdvanceEveryDay ||
		saved.VacationReminderDays != 3 || !saved.VacationReminderEveryDay {
		t.Fatalf("saved notification rules = %+v", saved)
	}

	// Empty form values for disabled rules must fall back to valid defaults
	// instead of failing or erasing unrelated settings.
	plain := validSettingsInput()
	if err := svc.Update(ctx, 1, "root", plain); err != nil {
		t.Fatalf("Update(plain) = %v", err)
	}
	saved = store.settings[1]
	if saved.BirthdayAdvanceDays != 1 || saved.VacationReminderDays != 0 ||
		saved.BirthdayAdvanceEnabled || saved.BirthdayAdvanceEveryDay || saved.VacationReminderEveryDay {
		t.Fatalf("disabled rules = %+v", saved)
	}

	for name, mutate := range map[string]func(*SettingsInput){
		"advance zero while enabled": func(in *SettingsInput) {
			in.BirthdayAdvanceEnabled = true
			in.BirthdayAdvanceDays = 0
		},
		"advance too many":  func(in *SettingsInput) { in.BirthdayAdvanceDays = 31 },
		"vacation negative": func(in *SettingsInput) { in.VacationReminderDays = -1 },
		"vacation too many": func(in *SettingsInput) { in.VacationReminderDays = 31 },
	} {
		bad := validSettingsInput()
		mutate(&bad)

		var settingsErr *SettingsError
		if err := svc.Update(ctx, 1, "root", bad); !errors.As(err, &settingsErr) {
			t.Errorf("%s: error = %v, want *SettingsError", name, err)
		}
	}
}

func TestUpdateMattermostKeepsAndClearsToken(t *testing.T) {
	ctx := context.Background()
	store, svc := newSettingsFixture(t)

	if err := svc.Update(ctx, 1, "root", validSettingsInput()); err != nil {
		t.Fatalf("Update() = %v", err)
	}

	if err := svc.UpdateMattermost(ctx, 1, "root", MattermostInput{
		URL:   "https://mm.example.com/",
		Token: "bot-secret",
	}); err != nil {
		t.Fatalf("UpdateMattermost() = %v", err)
	}

	saved := store.settings[1]
	if saved.MattermostURL != "https://mm.example.com" {
		t.Fatalf("MattermostURL = %q", saved.MattermostURL)
	}
	if saved.MattermostTokenEnc == "" || strings.Contains(saved.MattermostTokenEnc, "bot-secret") {
		t.Fatalf("token must be encrypted: %q", saved.MattermostTokenEnc)
	}
	if saved.SMTPHost != "smtp.example.com" || saved.DailyDigestTime != "09:00" {
		t.Fatalf("Mattermost update lost mail settings: %+v", saved)
	}

	config, ok, err := svc.MattermostConfig(ctx, 1)
	if err != nil || !ok || config.BaseURL != "https://mm.example.com" || config.Token != "bot-secret" {
		t.Fatalf("MattermostConfig() = %+v, %v, %v", config, ok, err)
	}

	encrypted := saved.MattermostTokenEnc
	if err := svc.UpdateMattermost(ctx, 1, "root", MattermostInput{
		URL: "https://new.example.com",
	}); err != nil {
		t.Fatalf("UpdateMattermost(empty token) = %v", err)
	}
	saved = store.settings[1]
	if saved.MattermostTokenEnc != encrypted || saved.MattermostURL != "https://new.example.com" {
		t.Fatalf("empty token must keep the stored one: %+v", saved)
	}

	for name, input := range map[string]MattermostInput{
		"http url":     {URL: "http://mm.example.com"},
		"relative url": {URL: "mm.example.com"},
		"line break":   {URL: "https://mm.example.com\r\nX: y"},
	} {
		if err := svc.UpdateMattermost(ctx, 1, "root", input); err == nil {
			t.Errorf("%s: expected validation error", name)
		}
	}

	if err := svc.UpdateMattermost(ctx, 1, "root", MattermostInput{
		URL:        "",
		ClearToken: true,
	}); err != nil {
		t.Fatalf("UpdateMattermost(clear) = %v", err)
	}
	saved = store.settings[1]
	if saved.MattermostURL != "" || saved.MattermostTokenEnc != "" {
		t.Fatalf("cleared Mattermost settings = %+v", saved)
	}

	if _, ok, err := svc.MattermostConfig(ctx, 1); err != nil || ok {
		t.Fatalf("MattermostConfig() after clear = %v, %v", ok, err)
	}

	if err := svc.UpdateMattermost(ctx, 1, "root", MattermostInput{Token: "orphan"}); err == nil {
		t.Error("token without a URL must be rejected")
	}
}

func TestSendMattermostUsesStoredConfig(t *testing.T) {
	ctx := context.Background()
	_, svc := newSettingsFixture(t)

	if err := svc.UpdateMattermost(ctx, 1, "root", MattermostInput{
		URL:   "https://mm.example.com",
		Token: "bot-secret",
	}); err != nil {
		t.Fatalf("UpdateMattermost() = %v", err)
	}

	var gotConfig MattermostConfig
	var gotUsername, gotMessage string
	svc.mattermostSend = func(_ context.Context, config MattermostConfig, username, message string) error {
		gotConfig = config
		gotUsername = username
		gotMessage = message

		return nil
	}

	if err := svc.SendMattermost(ctx, 1, "ivan", "hello"); err != nil {
		t.Fatalf("SendMattermost() = %v", err)
	}
	if gotConfig.BaseURL != "https://mm.example.com" || gotConfig.Token != "bot-secret" ||
		gotUsername != "ivan" || gotMessage != "hello" {
		t.Fatalf("sent mattermost = %+v %q %q", gotConfig, gotUsername, gotMessage)
	}

	if err := svc.SendMattermost(ctx, 2, "ivan", "hello"); !errors.Is(err, ErrMattermostNotConfigured) {
		t.Fatalf("another company must not use these settings: got %v", err)
	}

	if err := svc.UpdateMattermost(ctx, 1, "root", MattermostInput{URL: "https://mm.example.com"}); err != nil {
		t.Fatal(err)
	}
	if err := svc.UpdateMattermost(ctx, 1, "root", MattermostInput{
		URL:        "https://mm.example.com",
		ClearToken: true,
	}); err != nil {
		t.Fatal(err)
	}
	if err := svc.SendMattermost(ctx, 1, "ivan", "hello"); !errors.Is(err, ErrMattermostNotConfigured) {
		t.Fatalf("missing token must disable delivery: got %v", err)
	}
}
