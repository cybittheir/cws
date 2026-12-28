package http

import (
	"context"
	"corporate-workspace/internal/access"
	"corporate-workspace/internal/config"
	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
	sqlstore "corporate-workspace/internal/repository/sqlite"
	"corporate-workspace/internal/service"
	"corporate-workspace/internal/version"
	"crypto/subtle"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net/http"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"
)

//go:embed web/templates/*.html web/static/*
var assets embed.FS

type Handler struct {
	cfg                  config.Config
	logger               *log.Logger
	t                    *template.Template
	store                repository.Store
	dir                  *service.DirectoryService
	accounts             *service.AccountService
	hosts                *service.HostService
	organizations        *service.OrganizationService
	imports              *service.ImportService
	settings             *service.SettingsService
	mailing              *service.MailingService
	invitations          *service.InvitationService
	loginLinks           *service.LoginLinkService
	linkLimiter          *rateLimiter
	offboardingTemplates *service.OffboardingTemplateService
	vacations            *service.VacationService
	now                  func() time.Time
}

type Page struct {
	Title                           string
	ActivePage                      string
	Version                         string
	HasCustomFavicon                bool
	Telegram                        *TelegramConnectView
	Channels                        *NotificationChannelsView
	User                            domain.User
	ActiveCompanyID                 int
	Employees                       []domain.DirectoryEntry
	DirectoryGroups                 []DirectoryGroup
	Departments                     []domain.Department
	HeadCandidates                  []domain.Account
	HeadEmployeeID                  int
	Accounts                        []domain.Account
	Account                         *domain.Account
	AccountQuery                    string
	AccountDepartmentID             int
	AccountState                    string
	AccountDepartments              []domain.DepartmentOption
	AccountsTotal                   int
	AccountsFound                   int
	AccountPage                     int
	AccountPageSize                 int
	AccountPageSizes                []int
	AccountTotalPages               int
	AccountShownFrom                int
	AccountShownTo                  int
	AccountPagination               []PaginationLink
	AccountPrevPageURL              string
	AccountNextPageURL              string
	AccountsExportURL               string
	Companies                       []domain.Company
	Company                         *domain.Company
	OrgSettings                     *organizationSettingsView
	AvailableRoles                  []domain.Role
	CanManageDepartments            bool
	Department                      *domain.Department
	DepartmentFilter                int
	Positions                       []domain.Position
	Position                        *domain.Position
	CanManagePositions              bool
	Tags                            []domain.Tag
	TagFilter                       int
	AccountTagIDs                   map[int]bool
	EmployeeTags                    map[int][]domain.Tag
	VacationTagFilter               int
	Services                        []domain.Service
	Service                         *domain.Service
	SignerSlots                     []SignerSlot
	CanManageServices               bool
	CanEditServiceAccounts          bool
	Total, Cities                   int
	Employee                        *domain.DirectoryEntry
	EmployeeCard                    domain.EmployeeCard
	EmployeeCardPersonalEmail       bool
	EmployeeCardBirthday            bool
	EmployeeCardLastWorkDay         bool
	EmployeeCardDateHired           bool
	EmployeeCardIsSelf              bool
	ShowServicesLink                bool
	Error                           string
	Notice                          string
	Query                           string
	FormAction                      string
	SubmitLabel                     string
	TemporaryPassword               string
	CSRFToken                       string
	CompanyLogoURL                  string
	CanManageAccounts               bool
	CanViewDirectoryTags            bool
	CanEditLoginEmail               bool
	IsSystemAdmin                   bool
	CompanyAdmins                   []domain.User
	RoleOptions                     []RoleOption
	CanManage                       bool
	CanManageOrganization           bool
	CanManageCalendar               bool
	ServiceAccounts                 []domain.ServiceAccount
	ServiceSummaries                map[int]domain.ServiceSummary
	AccountCandidates               []domain.Account
	Found                           int
	ImportBatch                     *service.ImportBatch
	ImportBatchID                   string
	ImportReport                    *service.ImportReport
	ImportReportID                  string
	LinkToken                       string
	LinkInvalid                     bool
	InviteName                      string
	InviteEmail                     string
	LinkLogin                       bool
	LoginLocked                     bool
	LoginEmail                      string
	OffboardingPositionOptions      []OffboardingPositionOption
	OffboardingTemplates            []domain.OffboardingTemplate
	OffboardingTemplate             domain.OffboardingTemplate
	OffboardingSheetEmployee        domain.OffboardingSheetEmployee
	OffboardingSignerOptions        []OffboardingTemplateSignerOption
	OffboardingSheetEmployeeOptions []domain.OffboardingSheetEmployee
	OffboardingSheetDraft           *domain.OffboardingSheetDraft
	OffboardingSheet                *domain.OffboardingSheet
	SelectedPositionIDs             []int
	Calendar                        *service.CalendarView
	CalendarSettings                domain.CalendarSettings
	CalendarDays                    []domain.CalendarDay
	CalendarYear                    int
	CalendarPrevYear                int
	CalendarNextYear                int
	CalendarDayKinds                []CalendarKindOption
	CalendarTransfersAvailable      bool
	CalendarEvent                   *domain.CalendarEvent
	CalendarKindOptions             []CalendarKindOption
	CalendarRecurrenceOptions       []CalendarKindOption
	CalendarWeekdays                []domain.CalendarOption
	CalendarMonths                  []domain.CalendarOption
	CalendarLayers                  []CalendarLayerOption
	DutyDepartmentOptions           []DutyDepartmentOption
	CalendarReturn                  string
	CalendarBookingsPath            string
	CalendarBookingsEnabled         bool
	CalendarDutiesEnabled           bool
	DutyCanManage                   bool
	BookingCarEnabled               bool
	BookingMeetingRoomEnabled       bool
	Booking                         *domain.CalendarBooking
	BookingDate                     string
	BookingDateLabel                string
	BookingPrevDate                 string
	BookingNextDate                 string
	BookingToday                    string
	Bookings                        []BookingListView
	BookingBlocks                   []BookingBlockView
	BookingResource                 string
	BookingResourceSlug             string
	BookingResourceLabel            string
	BookingGoalLabel                string
	BookingCanCompanion             bool
	BookingScale                    domain.BookingScale
	BookingScaleHint                string
	BookingStartOptions             []domain.CalendarOption
	BookingEndOptions               []domain.CalendarOption
	BookingTimeLabels               []string
	BookingTrackHeight              int
	VacationYear                    int
	VacationYears                   []int
	VacationSettings                domain.VacationSettings
	VacationPeriods                 []domain.VacationPeriod
	VacationPeriodViews             []VacationPeriodView
	VacationPeriod                  *domain.VacationPeriod
	VacationHistory                 []domain.VacationHistoryEntry
	VacationEmployee                domain.VacationEmployee
	VacationManagement              *domain.VacationManagementView
	VacationTimeline                *domain.VacationTimeline
	VacationDepartments             []domain.Department
	VacationDepartmentFilter        int
	VacationImportReport            *service.VacationImportReport
	VacationPrintYear               int
	VacationPrintDepartment         string
	VacationPrintSlice              string
	VacationPrintStatusParam        string
	VacationPrintGroups             []VacationPrintGroup
	VacationPrintCompany            string
	VacationPrintDate               string
	VacationCanManage               bool
	VacationCanAdminDelete          bool
	VacationPlanningOpen            bool
	VacationDeadlinePast            bool
	VacationConfirmWindowOpen       bool
	VacationPeriodView              VacationPeriodView
	OnboardingRequests              []domain.OnboardingRequest
	OnboardingRequest               *domain.OnboardingRequest
	OnboardingForm                  domain.OnboardingInput
	OnboardingArchive               bool
	OnboardingCanEditSelection      bool
	OnboardingCanEditEmail          bool
	OnboardingCanManage             bool
	OnboardingCanActivate           bool
	OnboardingCanCancel             bool
	OnboardingCanCompleteEquipment  bool
	OnboardingUserID                int
	DutyAssignments                 []domain.DutyAssignment
	DutyHistory                     []domain.DutyHistoryEntry
	DutyEmployees                   []domain.VacationEmployee
	DutyForm                        domain.DutyAssignment
	DutyEditingID                   int
	Themes                          []domain.Theme
	ThemeInherited                  bool
	CompanyTheme                    string
	CompanyThemeTitle               string
	Theme                           string
	DirectoryPage                   int
	DirectoryPageSize               int
	DirectoryPageSizes              []int
	DirectoryTotalPages             int
	DirectoryShownFrom              int
	DirectoryShownTo                int
	DirectoryPagination             []PaginationLink
	DirectoryPrevPageURL            string
	DirectoryNextPageURL            string
	DirectoryAllEmployeeIDs         string
	DirectorySelectionKey           string
	DirectoryPrintSheets            []DirectoryPrintSheet
	DirectoryPrintTotal             int
	DirectoryPrintShown             int
	DirectoryPrintLimit             int
	DirectoryPrintCompany           string
	DirectoryPrintDate              string
	Widgets                         []SidebarWidget
	MattermostEnabled               bool
	MattermostBaseURL               string
}

type DirectoryGroup struct {
	Department *domain.Department
	Entries    []domain.DirectoryEntry
}

type userKey struct{}

type csrfKey struct{}

func NewHandler(
	c config.Config,
	l *log.Logger,
	s repository.Store,
	d *service.DirectoryService,
) (http.Handler, error) {
	t, err := template.ParseFS(assets, "web/templates/*.html")
	if err != nil {
		return nil, err
	}

	box, err := service.NewSecretBox(c.Security.SecretKey)
	if err != nil {
		l.Printf("secret key is not usable, SMTP passwords cannot be saved: %v", err)
	}

	settings := service.NewSettingsService(s, box)
	hosts := service.NewHostService(s, c.PublicBaseURL, c.IsAdminHost)

	invitations := service.NewInvitationService(
		s,
		service.NewSMTPInvitationSender(settings),
		hosts,
	)

	loginLinks := service.NewLoginLinkService(s, settings, hosts)

	offboardingTemplates := service.NewOffboardingTemplateService(s)

	invitations.UseLoginLinks(loginLinks)

	h := &Handler{
		cfg:                  c,
		logger:               l,
		t:                    t,
		store:                s,
		dir:                  d,
		accounts:             service.NewAccountService(s),
		hosts:                hosts,
		organizations:        service.NewOrganizationService(s),
		imports:              service.NewImportService(s, invitations),
		settings:             settings,
		mailing:              service.NewMailingService(s, settings),
		invitations:          invitations,
		loginLinks:           loginLinks,
		linkLimiter:          newRateLimiter(5, 10*time.Minute),
		offboardingTemplates: offboardingTemplates,
		vacations:            service.NewVacationService(s),
		now:                  time.Now,
	}

	mux := http.NewServeMux()

	mux.HandleFunc("GET /", h.home)
	mux.HandleFunc("GET /login", h.loginPage)
	mux.HandleFunc("POST /login", h.login)
	mux.HandleFunc("POST /login/link", h.loginLinkRequest)
	mux.HandleFunc("GET /login/link/{token}", h.loginLinkPage)
	mux.HandleFunc("POST /login/link/{token}", h.loginLinkSubmit)
	mux.HandleFunc("GET /invite/{token}", h.invitePage)
	mux.HandleFunc("POST /invite/{token}", h.inviteSubmit)
	mux.HandleFunc("GET /profile/password", h.auth(h.ownPasswordPage))
	mux.HandleFunc("POST /profile/password", h.auth(h.csrf(h.ownPasswordSave)))
	mux.HandleFunc("POST /profile/avatar", h.auth(limitBody(maxAvatarBytes+(2<<20), h.csrf(h.avatarUpload))))
	mux.HandleFunc("POST /profile/avatar/delete", h.auth(h.csrf(h.avatarDelete)))
	mux.HandleFunc("GET /avatars/{id}", h.auth(h.avatarImage))
	mux.HandleFunc("POST /logout", h.logout)
	mux.HandleFunc("GET /phonebook/yealink.xml", h.phonebookFile("yealink"))
	mux.HandleFunc("GET /phonebook/fanvil.xml", h.phonebookFile("fanvil"))

	mux.HandleFunc("GET /super/login", h.superLoginPage)
	mux.HandleFunc("POST /super/login", h.superLogin)
	mux.HandleFunc("POST /super/logout", h.superLogout)

	mux.HandleFunc(
		"GET /directory/employees/{id}",
		h.auth(h.employeeCard),
	)

	mux.HandleFunc(
		"POST /directory/employees/{id}/last-work-day",
		h.auth(h.csrf(h.employeeLastWorkDaySave)),
	)

	mux.HandleFunc(
		"GET /management/offboarding-sheets",
		h.auth(h.offboardingSheetTemplates),
	)

	mux.HandleFunc("GET /management/organizations", h.authManagement(h.organizationsList))
	mux.HandleFunc("GET /management/organizations/new", h.authManagement(h.organizationNew))
	mux.HandleFunc("POST /management/organizations/new", h.authManagement(h.csrf(h.organizationCreate)))
	mux.HandleFunc("GET /management/organizations/{id}/edit", h.authManagement(h.organizationEdit))
	mux.HandleFunc("POST /management/organizations/{id}/edit", h.authManagement(h.csrf(h.organizationUpdate)))
	mux.HandleFunc("GET /management/organizations/{id}/admins", h.authManagement(h.organizationAdmins))
	mux.HandleFunc("POST /management/organizations/{id}/admins", h.authManagement(h.csrf(h.organizationAssignAdmin)))
	mux.HandleFunc("POST /management/organizations/{id}/admins/create", h.authManagement(h.csrf(h.organizationAdminCreate)))
	mux.HandleFunc("POST /management/organizations/{id}/admins/{userID}/remove", h.authManagement(h.csrf(h.organizationAdminRemove)))
	mux.HandleFunc("POST /management/organizations/{id}/admins/{userID}/reset-password", h.authManagement(h.csrf(h.organizationAdminResetPassword)))
	mux.HandleFunc("GET /management/organizations/{id}/settings", h.authManagement(h.organizationSettings))
	mux.HandleFunc("GET /management/notifications", h.authManagement(h.notificationsSettings))
	mux.HandleFunc("GET /management/organizations/{id}/notifications", h.authManagement(h.organizationNotifications))
	mux.HandleFunc("POST /management/organizations/{id}/settings/host", h.authManagement(h.csrf(h.organizationHostSave)))
	mux.HandleFunc("POST /management/organizations/{id}/settings/mail", h.authManagement(h.csrf(h.organizationMailSave)))
	mux.HandleFunc("POST /management/organizations/{id}/settings/import-limit", h.authManagement(h.csrf(h.organizationImportLimitSave)))
	mux.HandleFunc("POST /management/organizations/{id}/settings/favicon", h.authManagement(h.csrf(limitBody(maxFaviconBytes+1<<20, h.faviconUpload))))
	mux.HandleFunc("POST /management/organizations/{id}/settings/favicon/delete", h.authManagement(h.csrf(h.faviconDelete)))
	mux.HandleFunc("POST /management/organizations/{id}/settings/mattermost", h.authManagement(h.csrf(h.organizationMattermostSave)))
	mux.HandleFunc("POST /management/organizations/{id}/settings/telegram", h.authManagement(h.csrf(h.organizationTelegramSave)))
	mux.HandleFunc("POST /management/organizations/{id}/settings/templates", h.authManagement(h.csrf(h.organizationNotificationTemplateSave)))
	mux.HandleFunc("POST /management/organizations/{id}/settings/links", h.authManagement(h.csrf(h.organizationLinkCreate)))
	mux.HandleFunc("POST /management/organizations/{id}/settings/links/{linkID}/update", h.authManagement(h.csrf(h.organizationLinkUpdate)))
	mux.HandleFunc("POST /management/organizations/{id}/settings/links/{linkID}/delete", h.authManagement(h.csrf(h.organizationLinkDelete)))
	mux.HandleFunc("POST /management/organizations/{id}/settings/bookings", h.authManagement(h.csrf(h.organizationBookingSave)))
	mux.HandleFunc("POST /management/organizations/{id}/settings/calendars", h.authManagement(h.csrf(h.organizationCalendarsSave)))
	mux.HandleFunc("POST /management/organizations/{id}/settings/login", h.authManagement(h.csrf(h.organizationLoginPolicySave)))
	mux.HandleFunc("POST /management/organizations/{id}/settings/test-mail", h.authManagement(h.csrf(h.organizationMailTest)))
	mux.HandleFunc("POST /management/organizations/{id}/settings/test-telegram", h.authManagement(h.csrf(h.organizationTelegramTest)))
	mux.HandleFunc("POST /management/organizations/{id}/settings/test-mattermost", h.authManagement(h.csrf(h.organizationMattermostTest)))
	mux.HandleFunc("POST /management/organizations/{id}/settings/phonebook", h.authManagement(h.csrf(h.organizationPhonebook)))
	mux.HandleFunc("POST /management/organizations/{id}/settings/logo", h.authManagement(h.csrf(limitBody(maxCompanyLogoBytes+1<<20, h.organizationLogoUpload))))
	mux.HandleFunc("POST /management/organizations/{id}/settings/logo/delete", h.authManagement(h.csrf(h.organizationLogoDelete)))
	mux.HandleFunc("GET /management/organizations/{id}/logo", h.authManagement(h.organizationLogo))
	mux.HandleFunc("GET /company/logo", h.auth(h.companyLogo))

	mux.HandleFunc("GET /management/departments", h.auth(h.departmentsList))
	mux.HandleFunc("GET /management/departments/new", h.auth(h.departmentNew))
	mux.HandleFunc("POST /management/departments/new", h.auth(h.csrf(h.departmentCreate)))
	mux.HandleFunc("POST /management/departments/{id}/head", h.auth(h.csrf(h.departmentHeadSet)))
	mux.HandleFunc("GET /management/departments/{id}/edit", h.auth(h.departmentEdit))
	mux.HandleFunc("POST /management/departments/{id}/edit", h.auth(h.csrf(h.departmentUpdate)))
	mux.HandleFunc("POST /management/departments/{id}/delete", h.auth(h.csrf(h.departmentDelete)))

	mux.HandleFunc("GET /management/positions", h.auth(h.positionsList))
	mux.HandleFunc("GET /management/positions/new", h.auth(h.positionNew))
	mux.HandleFunc("POST /management/positions/new", h.auth(h.csrf(h.positionCreate)))
	mux.HandleFunc("GET /management/positions/{id}/edit", h.auth(h.positionEdit))
	mux.HandleFunc("POST /management/positions/{id}/edit", h.auth(h.csrf(h.positionUpdate)))
	mux.HandleFunc("POST /management/positions/{id}/delete", h.auth(h.csrf(h.positionDelete)))
	mux.HandleFunc("POST /management/positions/tags", h.auth(h.csrf(h.tagCreate)))
	mux.HandleFunc("POST /management/positions/tags/{id}/rename", h.auth(h.csrf(h.tagRename)))
	mux.HandleFunc("POST /management/positions/tags/{id}/delete", h.auth(h.csrf(h.tagDelete)))

	mux.HandleFunc("GET /management/services", h.auth(h.servicesList))
	mux.HandleFunc("GET /management/services/new", h.auth(h.serviceNew))
	mux.HandleFunc("POST /management/services/new", h.auth(h.csrf(h.serviceCreate)))
	mux.HandleFunc("GET /management/services/{id}/edit", h.auth(h.serviceEdit))
	mux.HandleFunc("POST /management/services/{id}/edit", h.auth(h.csrf(h.serviceUpdate)))
	mux.HandleFunc("POST /management/services/{id}/signers", h.auth(h.csrf(h.serviceSignersSet)))

	mux.HandleFunc("GET /management/offboarding-templates", h.auth(h.offboardingTemplatesList))
	mux.HandleFunc("GET /management/offboarding-templates/new", h.auth(h.offboardingTemplateNew))
	mux.HandleFunc("POST /management/offboarding-templates/new", h.auth(h.csrf(h.offboardingTemplateCreate)))
	mux.HandleFunc("GET /management/offboarding-templates/{id}/edit", h.auth(h.offboardingTemplateEdit))
	mux.HandleFunc("POST /management/offboarding-templates/{id}/edit", h.auth(h.csrf(h.offboardingTemplateUpdate)))
	mux.HandleFunc("POST /management/offboarding-templates/{id}/delete", h.auth(h.csrf(h.offboardingTemplateDelete)))
	mux.HandleFunc(
		"POST /management/offboarding-templates/{id}/signers/{positionID}/move",
		h.auth(h.csrf(h.offboardingTemplateSignerMove)),
	)
	mux.HandleFunc(
		"GET /management/offboarding-templates/{id}/sheet",
		h.auth(h.offboardingTemplateSheet),
	)

	mux.HandleFunc(
		"POST /management/offboarding-templates/{id}/sheet",
		h.auth(h.csrf(h.offboardingTemplateSheetGenerate)),
	)

	mux.HandleFunc("GET /services", h.auth(h.serviceCatalog))
	mux.HandleFunc("GET /services/{id}/accounts", h.auth(h.serviceAccountsPage))
	mux.HandleFunc("POST /services/{id}/accounts", h.auth(h.csrf(h.serviceAccountAdd)))
	mux.HandleFunc("POST /services/{id}/accounts/{accountId}/close", h.auth(h.csrf(h.serviceAccountClose)))

	mux.HandleFunc("GET /directory", h.auth(h.directory))
	mux.HandleFunc("POST /directory/mailing", h.auth(h.csrf(h.directoryMailing)))
	mux.HandleFunc("POST /directory/print", h.auth(h.csrf(h.directoryPrint)))
	mux.HandleFunc("POST /switch-company", h.auth(h.csrf(h.switchCompany)))
	mux.HandleFunc("GET /calendar", h.auth(h.calendarPage))
	mux.HandleFunc("POST /calendar/layers", h.auth(h.csrf(h.calendarLayersSave)))
	mux.HandleFunc("POST /calendar/duty-departments", h.auth(h.csrf(h.calendarDutyDepartmentsSave)))
	mux.HandleFunc("GET /calendar/events/new", h.auth(h.calendarEventNew))
	mux.HandleFunc("POST /calendar/events/new", h.auth(h.csrf(h.calendarEventCreate)))
	mux.HandleFunc("GET /calendar/events/{id}/edit", h.auth(h.calendarEventEdit))
	mux.HandleFunc("POST /calendar/events/{id}/edit", h.auth(h.csrf(h.calendarEventUpdate)))
	mux.HandleFunc("POST /calendar/events/{id}/delete", h.auth(h.csrf(h.calendarEventDelete)))
	mux.HandleFunc("GET /calendar/export.ics", h.auth(h.calendarExportICS))
	mux.HandleFunc("POST /calendar/import", h.auth(limitBody(importUploadLimit, h.csrf(h.calendarImport))))
	mux.HandleFunc("GET /calendar/bookings", h.auth(h.calendarBookingsIndex))
	mux.HandleFunc("GET /calendar/bookings/{resource}", h.auth(h.calendarBookingsPage))
	mux.HandleFunc("GET /calendar/bookings/{resource}/new", h.auth(h.calendarBookingNew))
	mux.HandleFunc("POST /calendar/bookings/{resource}/new", h.auth(h.csrf(h.calendarBookingCreate)))
	mux.HandleFunc("GET /calendar/bookings/{id}/edit", h.auth(h.calendarBookingEdit))
	mux.HandleFunc("POST /calendar/bookings/{id}/edit", h.auth(h.csrf(h.calendarBookingUpdate)))
	mux.HandleFunc("POST /calendar/bookings/{id}/delete", h.auth(h.csrf(h.calendarBookingDelete)))
	mux.HandleFunc("GET /management/calendar", h.auth(h.calendarSettingsPage))
	mux.HandleFunc("POST /management/calendar/settings", h.auth(h.csrf(h.calendarSettingsSave)))
	mux.HandleFunc("POST /management/calendar/days", h.auth(h.csrf(h.calendarDaySave)))
	mux.HandleFunc("POST /management/calendar/days/{id}/delete", h.auth(h.csrf(h.calendarDayDelete)))
	mux.HandleFunc("POST /management/calendar/seed", h.auth(h.csrf(h.calendarYearSeed)))

	mux.HandleFunc("GET /management/duties", h.auth(h.dutyManagementPage))
	mux.HandleFunc("GET /management/duties/{id}/edit", h.auth(h.dutyAssignmentEditPage))
	mux.HandleFunc("POST /management/duties/new", h.auth(h.csrf(h.dutyAssignmentCreate)))
	mux.HandleFunc("POST /management/duties/{id}/edit", h.auth(h.csrf(h.dutyAssignmentUpdate)))
	mux.HandleFunc("POST /management/duties/{id}/delete", h.auth(h.csrf(h.dutyAssignmentDelete)))

	mux.HandleFunc("GET /vacations", h.auth(h.vacationsPage))
	mux.HandleFunc("POST /vacations/new", h.auth(h.csrf(h.vacationCreate)))
	mux.HandleFunc("GET /vacations/{id}/edit", h.auth(h.vacationEditPage))
	mux.HandleFunc("POST /vacations/{id}/edit", h.auth(h.csrf(h.vacationUpdate)))
	mux.HandleFunc("POST /vacations/{id}/delete", h.auth(h.csrf(h.vacationDelete)))
	mux.HandleFunc("POST /vacations/{id}/change", h.auth(h.csrf(h.vacationChangeRequest)))
	mux.HandleFunc("POST /vacations/{id}/cancel", h.auth(h.csrf(h.vacationCancelRequest)))
	mux.HandleFunc("POST /vacations/{id}/confirm", h.auth(h.csrf(h.vacationConfirm)))
	mux.HandleFunc("GET /management/onboarding", h.auth(h.onboardingList))
	mux.HandleFunc("GET /management/onboarding/new", h.auth(h.onboardingNewPage))
	mux.HandleFunc("POST /management/onboarding/new", h.auth(h.csrf(h.onboardingCreate)))
	mux.HandleFunc("GET /management/onboarding/{id}", h.auth(h.onboardingCard))
	mux.HandleFunc("POST /management/onboarding/{id}/selection", h.auth(h.csrf(h.onboardingSelectionUpdate)))
	mux.HandleFunc("POST /management/onboarding/{id}/email", h.auth(h.csrf(h.onboardingEmailUpdate)))
	mux.HandleFunc("POST /management/onboarding/{id}/comment", h.auth(h.csrf(h.onboardingCommentAdd)))
	mux.HandleFunc("POST /management/onboarding/{id}/activate", h.auth(h.csrf(h.onboardingActivate)))
	mux.HandleFunc("POST /management/onboarding/{id}/cancel", h.auth(h.csrf(h.onboardingCancel)))
	mux.HandleFunc("POST /management/onboarding/{id}/links", h.auth(h.csrf(h.onboardingLinksReissue)))
	mux.HandleFunc("POST /management/onboarding/{id}/equipment", h.auth(h.csrf(h.onboardingEquipmentUpdate)))
	mux.HandleFunc("POST /management/onboarding/{id}/services/{serviceID}", h.auth(h.csrf(h.onboardingServiceComplete)))
	mux.HandleFunc("GET /onboarding/link/{token}", h.onboardingMagicLink)

	mux.HandleFunc("GET /management/vacations", h.auth(h.vacationManagementPage))
	mux.HandleFunc("POST /management/vacations/fix", h.auth(h.csrf(h.vacationFix)))
	mux.HandleFunc("POST /management/vacations/{id}/delete", h.auth(h.csrf(h.vacationAdminDelete)))
	mux.HandleFunc("POST /management/vacations/{id}/resolve", h.auth(h.csrf(h.vacationResolve)))
	mux.HandleFunc("POST /management/vacations/settings", h.auth(h.csrf(h.vacationSettingsSave)))
	mux.HandleFunc("GET /management/vacations/import", h.auth(h.vacationImportPage))
	mux.HandleFunc("POST /management/vacations/import", h.auth(limitBody(importUploadLimit, h.csrf(h.vacationImportUpload))))
	mux.HandleFunc("GET /management/vacations/export.csv", h.auth(h.vacationExportCSV))
	mux.HandleFunc("GET /management/vacations/print", h.auth(h.vacationPrintPage))

	mux.HandleFunc("GET /profile", h.auth(h.profile))
	mux.HandleFunc("GET /profile/edit", h.auth(h.edit))
	mux.HandleFunc("POST /profile/edit", h.auth(h.csrf(h.update)))
	mux.HandleFunc("GET /settings", h.auth(h.settingsPage))
	mux.HandleFunc("POST /settings", h.auth(h.csrf(h.settingsSave)))
	mux.HandleFunc("POST /settings/test/email", h.auth(h.csrf(h.settingsTestEmail)))
	mux.HandleFunc("POST /settings/test/telegram", h.auth(h.csrf(h.settingsTestTelegram)))
	mux.HandleFunc("POST /settings/test/mattermost", h.auth(h.csrf(h.settingsTestMattermost)))

	mux.HandleFunc("GET /accounts", h.auth(h.accountsList))
	mux.HandleFunc("GET /accounts/new", h.auth(h.accountNew))
	mux.HandleFunc("GET /accounts/{id}/edit", h.auth(h.accountEdit))
	mux.HandleFunc("POST /accounts/new", h.auth(h.csrf(h.accountCreate)))
	mux.HandleFunc("GET /accounts/link", h.auth(h.accountLinkNew))
	mux.HandleFunc("POST /accounts/link", h.auth(h.csrf(h.accountLink)))
	mux.HandleFunc("POST /accounts/{id}/edit", h.auth(h.csrf(h.accountUpdate)))
	mux.HandleFunc("POST /accounts/{id}/reset-password", h.auth(h.csrf(h.accountResetPassword)))
	mux.HandleFunc("POST /accounts/{id}/deactivate", h.auth(h.csrf(h.accountDeactivate)))
	mux.HandleFunc("POST /accounts/{id}/invite", h.auth(h.csrf(h.accountInvite)))
	mux.HandleFunc("GET /accounts/export.csv", h.auth(h.accountsExport))
	mux.HandleFunc("GET /accounts/import", h.auth(h.accountImportPage))
	mux.HandleFunc("POST /accounts/import", h.auth(limitBody(importUploadLimit, h.csrf(h.accountImportUpload))))
	mux.HandleFunc("GET /accounts/import/preview/{batch}", h.auth(h.accountImportPreview))
	mux.HandleFunc("POST /accounts/import/apply/{batch}", h.auth(h.csrf(h.accountImportApply)))
	mux.HandleFunc("GET /accounts/import/report/{id}", h.auth(h.accountImportReport))
	mux.HandleFunc("GET /accounts/import/report/{id}/csv", h.auth(h.accountImportReportCSV))

	mux.HandleFunc("GET /healthz", h.health)
	mux.HandleFunc("GET /favicon.ico", h.favicon)
	mux.HandleFunc("POST /integrations/telegram/webhook", limitBody(maxTelegramWebhookBytes+1, h.telegramWebhook))
	mux.HandleFunc("GET /management", h.auth(h.management))

	mux.HandleFunc("GET /api/users/search", h.auth(h.userSearch))

	staticFS, err := fs.Sub(assets, "web/static")
	if err != nil {
		return nil, err
	}
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServer(http.FS(staticFS))))

	return h.log(h.hostScope(mux)), nil
}

func (h *Handler) home(w http.ResponseWriter, r *http.Request) {
	http.Redirect(w, r, "/directory", http.StatusFound)
}

func (h *Handler) health(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]string{
		"status":  "ok",
		"version": version.Short(),
	})
}

func (h *Handler) loginPage(w http.ResponseWriter, r *http.Request) {
	h.render(w, r, http.StatusOK, "login.html", Page{Title: "Вход"})
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	email := strings.TrimSpace(r.FormValue("email"))
	password := r.FormValue("password")
	ctx := r.Context()
	now := h.loginTime()
	companyID, onCompanyHost := companyHostID(r)

	if onCompanyHost {
		status, err := h.store.PasswordLoginStatus(ctx, companyID, email, now)
		if err != nil {
			h.logger.Printf("load password login status: %v", err)
			http.Error(w, "session error", http.StatusInternalServerError)
			return
		}
		if status.Locked(now) {
			h.renderLoginLocked(w, r, email, status.LockedUntil, now)
			return
		}
	}

	u, err := h.store.Authenticate(ctx, email, password)
	if err != nil {
		if onCompanyHost {
			policy, policyErr := h.store.LoginPolicy(ctx, companyID)
			if policyErr != nil {
				h.logger.Printf("load login policy: %v", policyErr)
			} else {
				policy = policy.Normalize()
				status, registerErr := h.store.RegisterPasswordLoginFailure(
					ctx,
					companyID,
					email,
					policy.MaxFailedAttempts,
					time.Duration(policy.LockoutMinutes)*time.Minute,
					now,
				)
				if registerErr != nil {
					h.logger.Printf("register password login failure: %v", registerErr)
				} else if status.Locked(now) {
					h.renderLoginLocked(w, r, email, status.LockedUntil, now)
					return
				}
			}
		}

		h.render(w, r, http.StatusUnauthorized, "login.html", Page{
			Title:      "Вход",
			Error:      "Неверный email или пароль.",
			LoginEmail: email,
		})
		return
	}

	if onCompanyHost {
		if err := h.store.ClearPasswordLoginFailures(ctx, companyID, u.ID); err != nil {
			h.logger.Printf("clear password login failures: %v", err)
		}
	}

	activeCompanyID := 0
	if hostCompanyID, ok := companyHostID(r); ok {
		activeCompanyID = activeMembershipCompanyID(u, hostCompanyID)
	}

	if activeCompanyID == 0 {
		h.render(w, r, http.StatusUnauthorized, "login.html", Page{
			Title:      "Вход",
			Error:      "Неверный email или пароль.",
			LoginEmail: email,
		})
		return
	}

	if err := h.store.DeleteExpiredSessions(r.Context()); err != nil {
		h.logger.Printf("delete expired sessions: %v", err)
	}

	token, err := sqlstore.NewToken()
	if err != nil {
		http.Error(w, "session error", http.StatusInternalServerError)
		return
	}

	csrfToken, err := sqlstore.NewToken()
	if err != nil {
		http.Error(w, "session error", http.StatusInternalServerError)
		return
	}

	ttl := time.Duration(h.cfg.Security.SessionTTLSeconds) * time.Second

	if err := h.store.CreateSession(
		r.Context(),
		u.ID,
		activeCompanyID,
		token,
		csrfToken,
		ttl,
	); err != nil {
		http.Error(w, "session error", http.StatusInternalServerError)
		return
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "cw_session",
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   h.cfg.Security.SessionTTLSeconds,
		Secure:   h.cfg.Security.CookieSecure,
	})

	http.Redirect(w, r, "/directory", http.StatusSeeOther)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie("cw_session"); err == nil {
		_ = h.store.DeleteSession(r.Context(), c.Value)
	}

	http.SetCookie(w, &http.Cookie{
		Name:     "cw_session",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   h.cfg.Security.CookieSecure,
	})

	http.Redirect(w, r, "/login", http.StatusSeeOther)
}

func (h *Handler) auth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie("cw_session")
		if err != nil {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}

		session, err := h.store.Session(r.Context(), c.Value)
		if err != nil {
			h.clearSessionCookie(w)
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}

		companyID, onCompanyHost := companyHostID(r)
		if !onCompanyHost || session.ActiveCompanyID != companyID {
			h.clearSessionCookie(w)
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}

		csrfToken, err := h.store.CSRFToken(r.Context(), c.Value)
		if err != nil {
			h.logger.Printf("load csrf token: %v", err)
			http.Error(w, "session error", http.StatusInternalServerError)
			return
		}

		ctx := context.WithValue(r.Context(), userKey{}, session)
		ctx = context.WithValue(ctx, csrfKey{}, csrfToken)
		next(w, r.WithContext(ctx))
	}
}

func (h *Handler) csrf(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		expected, ok := r.Context().Value(csrfKey{}).(string)
		if !ok || expected == "" {
			http.Error(w, msgCSRFTokenMissing, http.StatusForbidden)
			return
		}

		// Parse multipart bodies explicitly so an oversized upload is reported
		// as a file-size error instead of an empty CSRF token.
		if strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/") {
			if err := r.ParseMultipartForm(32 << 20); err != nil {
				var tooLarge *http.MaxBytesError
				if errors.As(err, &tooLarge) {
					http.Error(w, "Файл слишком большой.", http.StatusRequestEntityTooLarge)
					return
				}
				http.Error(w, msgCSRFTokenInvalid, http.StatusForbidden)
				return
			}
		}

		submitted := r.FormValue("csrf_token")
		if submitted == "" || subtle.ConstantTimeCompare([]byte(submitted), []byte(expected)) != 1 {
			http.Error(w, msgCSRFTokenInvalid, http.StatusForbidden)
			return
		}

		next(w, r)
	}
}

func (h *Handler) csrfToken(r *http.Request) string {
	token, _ := r.Context().Value(csrfKey{}).(string)
	return token
}

func (h *Handler) clearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     "cw_session",
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   h.cfg.Security.CookieSecure,
	})
}

func (h *Handler) directory(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	notice, message := directoryMailNotice(r.URL.Query())
	if r.URL.Query().Get("print") == "none" {
		if message != "" {
			message += " "
		}
		message += msgDirectoryPrintNone
	}

	selectedDepartment, _ := strconv.Atoi(r.URL.Query().Get("department"))
	selectedTag, _ := strconv.Atoi(r.URL.Query().Get("tag"))

	pageSize, explicitPageSize := directoryPageSizeFromRequest(r)
	if explicitPageSize {
		h.setDirectoryPageSizeCookie(w, pageSize)
	}

	entries, departments, total, cities, err := h.dir.List(
		r.Context(),
		session.ActiveCompanyID,
		query,
	)
	if err != nil {
		h.logger.Printf("load directory: %v", err)
		http.Error(w, "directory error", http.StatusInternalServerError)
		return
	}

	canViewTags := session.IsSystemAdmin ||
		(session.Membership != nil && session.Membership.Active &&
			access.CanViewDirectoryTags(session.Membership.Role))

	var tags []domain.Tag
	var employeeTags map[int][]domain.Tag
	if canViewTags {
		tags, err = h.store.Tags(r.Context(), session.ActiveCompanyID)
		if err != nil {
			h.logger.Printf("load directory tags: %v", err)
			http.Error(w, "directory error", http.StatusInternalServerError)
			return
		}
		if _, ok := findTag(tags, selectedTag); !ok {
			selectedTag = 0
		}

		employeeTags, err = h.store.EmployeeTagsByCompany(
			r.Context(), session.ActiveCompanyID,
		)
		if err != nil {
			h.logger.Printf("load directory employee tags: %v", err)
			http.Error(w, "directory error", http.StatusInternalServerError)
			return
		}
	} else {
		// Tags are hidden from ordinary users and department managers: ignore
		// a manually supplied tag filter instead of filtering by hidden data.
		selectedTag = 0
	}

	// Search happens in the repository, the department filter comes next, and
	// only then is the result split into pages.
	filtered := entries

	if selectedDepartment == departmentFilterHeads {
		_, filtered = headGroups(entries, departments)
	} else {
		filtered, selectedDepartment = filterEntriesByDepartment(
			entries,
			departments,
			selectedDepartment,
		)
	}

	filtered = filterEntriesByTag(filtered, employeeTags, selectedTag)
	sortDirectoryEntries(filtered)

	found := len(filtered)
	totalPages := pageCount(found, pageSize)

	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	page = clampPage(page, totalPages)

	pageEntries, shownFrom, shownTo := paginateDirectory(filtered, page, pageSize)

	var groups []DirectoryGroup

	if selectedDepartment == departmentFilterHeads {
		groups, _ = headGroups(pageEntries, departments)
	} else {
		groups = groupDirectoryEntries(pageEntries, departments)
	}

	pagination, prevURL, nextURL := directoryPagination(
		query,
		selectedDepartment,
		selectedTag,
		page,
		totalPages,
		pageSize,
	)

	if found == 0 {
		shownFrom, shownTo = 0, 0
	}

	h.render(w, r, http.StatusOK, "directory.html", Page{
		Title:                   msgDirectoryTitle,
		ActivePage:              "directory",
		User:                    session.User,
		ActiveCompanyID:         session.ActiveCompanyID,
		Employees:               pageEntries,
		DirectoryGroups:         groups,
		Departments:             departments,
		DepartmentFilter:        selectedDepartment,
		Tags:                    tags,
		TagFilter:               selectedTag,
		EmployeeTags:            employeeTags,
		Total:                   total,
		Cities:                  cities,
		Query:                   query,
		CSRFToken:               h.csrfToken(r),
		CanManage:               h.canManage(session),
		CanManageAccounts:       h.canManageAccounts(session),
		CanViewDirectoryTags:    canViewTags,
		Found:                   found,
		Notice:                  notice,
		Error:                   message,
		DirectoryPage:           page,
		DirectoryPageSize:       pageSize,
		DirectoryPageSizes:      directoryPageSizes,
		DirectoryTotalPages:     totalPages,
		DirectoryShownFrom:      shownFrom,
		DirectoryShownTo:        shownTo,
		DirectoryPagination:     pagination,
		DirectoryPrevPageURL:    prevURL,
		DirectoryNextPageURL:    nextURL,
		DirectoryAllEmployeeIDs: directoryEmployeeIDs(filtered),
		DirectorySelectionKey:   directorySelectionKey(session.ActiveCompanyID, selectedDepartment, selectedTag, query),
	})
}

func (h *Handler) directoryMailing(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	if err := r.ParseForm(); err != nil {
		http.Redirect(w, r, "/directory?mail=invalid", http.StatusSeeOther)
		return
	}

	report, err := h.mailing.SendToEmployees(
		r.Context(),
		session.User,
		session.ActiveCompanyID,
		parseEmployeeIDs(r.Form["employee_ids"]),
		r.FormValue("subject"),
		r.FormValue("message"),
	)
	if err != nil {
		code := "failed"

		switch {
		case errors.Is(err, service.ErrMailingNoRecipients):
			code = "no-recipients"
		case errors.Is(err, service.ErrMailingInvalid):
			code = "invalid"
		case errors.Is(err, service.ErrMailingNoAuthor):
			code = "no-author"
		case errors.Is(err, service.ErrSMTPNotConfigured):
			code = "smtp"
		default:
			h.logger.Printf("directory mailing: %v", err)
		}

		http.Redirect(w, r, "/directory?mail="+code, http.StatusSeeOther)
		return
	}

	location := fmt.Sprintf(
		"/directory?mail=sent&sent=%d&failed=%d&skipped=%d",
		report.Sent, report.Failed, report.Skipped,
	)
	http.Redirect(w, r, location, http.StatusSeeOther)
}

func parseEmployeeIDs(values []string) []int {
	var ids []int

	for _, value := range values {
		for _, part := range strings.Split(value, ",") {
			id, err := strconv.Atoi(strings.TrimSpace(part))
			if err != nil || id < 1 {
				continue
			}

			ids = append(ids, id)
		}
	}

	return ids
}

func directoryMailNotice(query url.Values) (notice, message string) {
	switch query.Get("mail") {
	case "sent":
		sent, _ := strconv.Atoi(query.Get("sent"))
		failed, _ := strconv.Atoi(query.Get("failed"))
		skipped, _ := strconv.Atoi(query.Get("skipped"))

		if sent > 0 {
			notice = fmt.Sprintf("Рассылка отправлена: %d.", sent)
		}
		if failed > 0 {
			message = fmt.Sprintf("Не удалось отправить: %d. Проверьте адреса получателей.", failed)
		}
		if skipped > 0 {
			if message != "" {
				message += " "
			}
			message += fmt.Sprintf("Пропущено: %d.", skipped)
		}
	case "no-recipients":
		message = "Выберите хотя бы одного сотрудника для рассылки."
	case "invalid":
		message = "Заполните тему и текст письма."
	case "no-author":
		message = "У вашей учётной записи не задан корректный email для Reply-To."
	case "smtp":
		message = "Почта не настроена: обратитесь к администратору организации."
	case "failed":
		message = "Не удалось отправить рассылку. Попробуйте позже."
	}

	return notice, message
}

func groupDirectoryEntries(
	entries []domain.DirectoryEntry,
	departments []domain.Department,
) []DirectoryGroup {
	byDepartment := make(map[int][]domain.DirectoryEntry)
	var noDepartment []domain.DirectoryEntry

	for _, entry := range entries {
		departmentID := entry.Employee.PrimaryDepartmentID

		if departmentID == 0 {
			noDepartment = append(noDepartment, entry)
			continue
		}

		byDepartment[departmentID] = append(byDepartment[departmentID], entry)
	}

	var groups []DirectoryGroup

	for _, department := range departments {
		entriesForDepartment := byDepartment[department.ID]
		if len(entriesForDepartment) == 0 {
			continue
		}

		sortDirectoryEntries(entriesForDepartment)

		department := department
		groups = append(groups, DirectoryGroup{
			Department: &department,
			Entries:    headFirst(entriesForDepartment, department.HeadEmployeeID),
		})
	}

	if len(noDepartment) > 0 {
		sortDirectoryEntries(noDepartment)
		groups = append(groups, DirectoryGroup{
			Department: nil,
			Entries:    noDepartment,
		})
	}

	return groups
}

// headFirst moves the department head to the front, keeping the order of the rest.
func headFirst(
	entries []domain.DirectoryEntry,
	headID int,
) []domain.DirectoryEntry {
	if headID == 0 {
		return entries
	}

	for i, entry := range entries {
		if entry.Employee.ID != headID {
			continue
		}
		if i == 0 {
			return entries
		}

		result := make([]domain.DirectoryEntry, 0, len(entries))
		result = append(result, entry)
		result = append(result, entries[:i]...)
		result = append(result, entries[i+1:]...)

		return result
	}

	return entries
}

func (h *Handler) profile(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	entry, err := h.dir.Employee(
		r.Context(),
		session.ActiveCompanyID,
		session.User.ID,
	)
	if err != nil {
		http.Error(w, "profile not found", http.StatusNotFound)
		return
	}

	notice := ""
	if r.URL.Query().Get("saved") == "1" {
		notice = msgContactsSaved
	}

	h.render(w, r, http.StatusOK, "profile.html", Page{
		Title:             msgProfileTitle,
		ActivePage:        "profile",
		User:              session.User,
		ActiveCompanyID:   session.ActiveCompanyID,
		Employee:          &entry,
		Notice:            notice,
		CSRFToken:         h.csrfToken(r),
		CanManage:         h.canManage(session),
		CanManageAccounts: h.canManageAccounts(session),
	})
}

func (h *Handler) edit(w http.ResponseWriter, r *http.Request) {
	h.profileTemplate(w, r, "profile_edit.html", msgProfileEditTitle, "")
}

func (h *Handler) profileTemplate(
	w http.ResponseWriter,
	r *http.Request,
	name, title, message string,
) {
	session := h.currentUser(r)

	entry, err := h.dir.Employee(
		r.Context(),
		session.ActiveCompanyID,
		session.User.ID,
	)
	if err != nil {
		http.Error(w, "profile not found", http.StatusNotFound)
		return
	}

	notice := ""
	switch r.URL.Query().Get("avatar") {
	case "saved":
		notice = msgAvatarSaved
	case "deleted":
		notice = msgAvatarDeleted
	}

	h.render(w, r, http.StatusOK, name, Page{
		Title:             title,
		ActivePage:        "profile",
		User:              session.User,
		ActiveCompanyID:   session.ActiveCompanyID,
		Employee:          &entry,
		Notice:            notice,
		Error:             message,
		CSRFToken:         h.csrfToken(r),
		CanManage:         h.canManage(session),
		CanManageAccounts: h.canManageAccounts(session),
	})
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	if err := r.ParseForm(); err != nil {
		http.Error(w, "invalid form", http.StatusBadRequest)
		return
	}

	version, err := strconv.Atoi(r.FormValue("version"))
	if err != nil || version < 1 {
		h.profileTemplate(
			w, r,
			"profile_edit.html",
			msgProfileEditTitle,
			msgInvalidContactVersion,
		)
		return
	}

	birthday, err := parseBirthday(r.FormValue("birthday"), time.Now())
	if err != nil {
		h.profileTemplate(
			w, r,
			"profile_edit.html",
			msgProfileEditTitle,
			msgInvalidBirthday,
		)
		return
	}

	lastName := session.User.LastName
	firstName := session.User.FirstName
	middleName := session.User.MiddleName
	updateName := false
	if r.PostForm.Has("last_name") {
		updateName = true
		lastName = strings.TrimSpace(r.PostForm.Get("last_name"))
	}
	if r.PostForm.Has("first_name") {
		updateName = true
		firstName = strings.TrimSpace(r.PostForm.Get("first_name"))
	}
	if r.PostForm.Has("middle_name") {
		updateName = true
		middleName = strings.TrimSpace(r.PostForm.Get("middle_name"))
	}

	mattermostFromForm := r.PostForm.Has("mattermost_username")
	telegramFromForm := r.PostForm.Has("telegram_username")

	var entry domain.DirectoryEntry
	if !mattermostFromForm || !telegramFromForm {
		loaded, err := h.store.EmployeeByUser(r.Context(), session.ActiveCompanyID, session.User.ID)
		if err != nil {
			h.logger.Printf("load current profile contacts: user=%d: %v", session.User.ID, err)
			h.profileTemplate(
				w, r, "profile_edit.html", msgProfileEditTitle, msgContactsSaveFailed,
			)
			return
		}
		entry = loaded
	}

	mattermostUsername := strings.TrimSpace(entry.Employee.MattermostUsername)
	if mattermostFromForm {
		mattermostUsername = strings.TrimSpace(r.PostForm.Get("mattermost_username"))
		if !h.mattermostEnabled(r.Context(), session.ActiveCompanyID) &&
			mattermostUsername != "" {
			h.profileTemplate(
				w, r,
				"profile_edit.html",
				msgProfileEditTitle,
				msgMattermostDisabled,
			)
			return
		}
	}

	telegramUsername := strings.TrimSpace(entry.User.TelegramUsername)
	if telegramFromForm {
		telegramUsername = strings.TrimSpace(r.PostForm.Get("telegram_username"))
	}

	update := repository.ContactUpdate{
		FirstName:          firstName,
		LastName:           lastName,
		MiddleName:         middleName,
		UpdateName:         updateName,
		MobilePhone:        strings.TrimSpace(r.FormValue("mobile_phone")),
		PersonalEmail:      strings.TrimSpace(r.FormValue("personal_email")),
		ShowPersonalEmail:  r.FormValue("show_personal_email") != "",
		TelegramUsername:   telegramUsername,
		MattermostUsername: mattermostUsername,
		Birthday:           birthday,
		ShowBirthday:       r.FormValue("show_birthday") != "",
		Version:            version,
	}

	if message := validateContactUpdate(update); message != "" {
		h.profileTemplate(
			w, r,
			"profile_edit.html",
			msgProfileEditTitle,
			message,
		)
		return
	}

	_, err = h.dir.Update(
		r.Context(),
		session.User.ID,
		session.ActiveCompanyID,
		session.User.ID,
		update,
	)
	if err != nil {
		h.logger.Printf("update own contacts: user=%d company=%d: %v",
			session.User.ID, session.ActiveCompanyID, err)

		h.profileTemplate(
			w, r,
			"profile_edit.html",
			msgProfileEditTitle,
			msgContactsSaveFailed,
		)
		return
	}

	http.Redirect(w, r, "/profile?saved=1", http.StatusSeeOther)
}

func (h *Handler) switchCompany(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	id, err := strconv.Atoi(r.FormValue("company_id"))
	if err != nil || id < 1 {
		http.Error(w, "invalid company", http.StatusBadRequest)
		return
	}

	if id == session.ActiveCompanyID {
		http.Redirect(w, r, "/directory", http.StatusSeeOther)
		return
	}

	if activeMembershipCompanyID(session.User, id) == 0 {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	baseURL, err := h.hosts.AppBaseURL(r.Context(), id)
	if errors.Is(err, service.ErrNoAppHost) {
		http.Error(w, "У организации не задан адрес сайта", http.StatusConflict)
		return
	}

	if err != nil {
		h.logger.Printf("switch company: %v", err)
		http.Error(w, "server error", http.StatusInternalServerError)
		return
	}

	http.Redirect(w, r, baseURL+"/login", http.StatusSeeOther)
}

func (h *Handler) accountsList(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	notice := ""
	if r.URL.Query().Get("linked") == "1" {
		notice = msgAccountLinked
	}

	pageSize, explicitPageSize := accountsPageSizeFromRequest(r)
	if explicitPageSize {
		h.setAccountsPageSizeCookie(w, pageSize)
	}

	accounts, departments, selectedDepartment, err := h.filteredAccounts(r, session)
	if err != nil {
		h.accountError(w, err)
		return
	}

	// Search and the department filter are applied by filteredAccounts, so the
	// pager only splits the result that is already visible to the actor.
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	found := len(accounts)
	totalPages := pageCount(found, pageSize)

	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	page = clampPage(page, totalPages)

	pageAccounts, shownFrom, shownTo := paginateEntries(accounts, page, pageSize)

	pagination, prevURL, nextURL := accountsPagination(
		query,
		selectedDepartment,
		page,
		totalPages,
		pageSize,
	)

	if found == 0 {
		shownFrom, shownTo = 0, 0
	}

	h.render(w, r, http.StatusOK, "accounts.html", Page{
		Title:              msgAccountsTitle,
		ActivePage:         "accounts",
		User:               session.User,
		ActiveCompanyID:    session.ActiveCompanyID,
		Accounts:           pageAccounts,
		Departments:        departments,
		DepartmentFilter:   selectedDepartment,
		AccountQuery:       query,
		AccountsTotal:      found,
		AccountsFound:      found,
		AccountPage:        page,
		AccountPageSize:    pageSize,
		AccountPageSizes:   accountsPageSizes,
		AccountTotalPages:  totalPages,
		AccountShownFrom:   shownFrom,
		AccountShownTo:     shownTo,
		AccountPagination:  pagination,
		AccountPrevPageURL: prevURL,
		AccountNextPageURL: nextURL,
		AccountsExportURL:  accountsExportURL(query, selectedDepartment),
		CSRFToken:          h.csrfToken(r),
		CanManage:          h.canManage(session),
		CanManageAccounts:  h.canManageAccounts(session),
		Notice:             notice,
	})
}

func (h *Handler) management(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	if !h.canManage(session) && !session.IsSystemAdmin {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	h.renderManagement(w, r, session, http.StatusOK, "", "")
}

func (h *Handler) renderManagement(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	status int,
	message, notice string,
) {
	h.render(w, r, status, "management.html", Page{
		Title:                 msgManagementTitle,
		ActivePage:            "management",
		User:                  session.User,
		ActiveCompanyID:       session.ActiveCompanyID,
		CSRFToken:             h.csrfToken(r),
		CanManage:             h.canManage(session),
		CanManageAccounts:     h.canManageAccounts(session),
		CanManageOrganization: h.canManageOrganization(session, session.ActiveCompanyID),
		CanManageDepartments:  h.canManageDepartments(session),
		CanManagePositions:    h.canManagePositions(session),
		CanManageServices:     h.canManageServices(session),
		IsSystemAdmin:         session.IsSystemAdmin,
		VacationCanManage:     h.canManageVacations(session),
		DutyCanManage:         h.dutyScheduleAvailable(r, session),
		Error:                 message,
		Notice:                notice,
	})
}

func (h *Handler) accountNew(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	if !h.canManageAccounts(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	departments, err := h.departments(r.Context(), session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load departments for account form: %v", err)
		http.Error(w, "departments error", http.StatusInternalServerError)
		return
	}

	account := &domain.Account{Active: true, Role: domain.RoleEmployee}

	h.render(w, r, http.StatusOK, "account_form.html", Page{
		Title:             msgAccountNewTitle,
		ActivePage:        "accounts",
		User:              session.User,
		ActiveCompanyID:   session.ActiveCompanyID,
		Account:           account,
		Departments:       departments,
		AvailableRoles:    h.availableRoles(session),
		FormAction:        "/accounts/new",
		SubmitLabel:       msgAccountCreateSubmit,
		CSRFToken:         h.csrfToken(r),
		CanManageAccounts: h.canManageAccounts(session),
		CanManage:         h.canManage(session),
		CanEditLoginEmail: h.canEditLoginEmail(session),
	})
}

func (h *Handler) accountLinkNew(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	if !h.canManageAccounts(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	departments, err := h.departments(r.Context(), session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load departments for account link form: %v", err)
		http.Error(w, "departments error", http.StatusInternalServerError)
		return
	}

	account := &domain.Account{Active: true, Role: domain.RoleEmployee}

	h.render(w, r, http.StatusOK, "account_link.html", Page{
		Title:             msgAccountLinkTitle,
		ActivePage:        "accounts",
		User:              session.User,
		ActiveCompanyID:   session.ActiveCompanyID,
		Account:           account,
		Departments:       departments,
		AvailableRoles:    h.availableRoles(session),
		FormAction:        "/accounts/link",
		SubmitLabel:       msgAccountLinkSubmit,
		CSRFToken:         h.csrfToken(r),
		CanManageAccounts: h.canManageAccounts(session),
		CanManage:         h.canManage(session),
	})
}

func (h *Handler) accountLink(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	input, err := accountInputFromForm(r)
	if err != nil {
		h.accountFormError(
			w, r, session, nil,
			err.Error(),
			"/accounts/link",
			msgAccountLinkSubmit,
		)
		return
	}

	if !h.mattermostEnabled(r.Context(), session.ActiveCompanyID) && input.MattermostUsername != "" {
		h.accountFormError(
			w, r, session, nil,
			msgMattermostDisabled,
			"/accounts/link",
			msgAccountLinkSubmit,
		)
		return
	}

	if _, err := h.accounts.Link(r.Context(), session, input); err != nil {
		h.accountFormError(
			w, r, session, nil,
			accountUserMessage(err),
			"/accounts/link",
			msgAccountLinkSubmit,
		)
		return
	}

	http.Redirect(w, r, "/accounts?linked=1", http.StatusSeeOther)
}

func (h *Handler) accountEdit(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	targetUserID, err := accountIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	account, err := h.accounts.Get(r.Context(), session, targetUserID)
	if err != nil {
		h.accountError(w, err)
		return
	}

	departments, err := h.departments(r.Context(), session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load departments for account form: %v", err)
		http.Error(w, "departments error", http.StatusInternalServerError)
		return
	}

	notice, problem := "", ""
	if r.URL.Query().Get("updated") == "1" {
		notice = msgAccountUpdated
	}

	switch r.URL.Query().Get("created") {
	case "sent":
		notice = msgInvitationSent
	case "saved":
		notice = msgAccountCreatedNoInvite
	case "failed":
		problem = msgInvitationSendFailed
	}

	switch r.URL.Query().Get("invite") {
	case "sent":
		notice = msgInvitationResent
	case "reactivated":
		notice = msgInvitationReactivated
	case "toosoon":
		problem = msgInvitationTooSoon
	case "failed":
		problem = msgInvitationResendFailed
	}

	tags, err := h.store.Tags(r.Context(), session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load tags for account form: %v", err)
		http.Error(w, "tags error", http.StatusInternalServerError)
		return
	}

	selectedTags := make(map[int]bool)
	if account.EmployeeID > 0 {
		employeeTags, err := h.store.EmployeeTags(
			r.Context(), session.ActiveCompanyID, account.EmployeeID,
		)
		if err != nil {
			h.logger.Printf("load employee tags for account form: %v", err)
			http.Error(w, "tags error", http.StatusInternalServerError)
			return
		}
		for _, tag := range employeeTags {
			selectedTags[tag.ID] = true
		}
	}

	if r.URL.Query().Get("tags") == "error" {
		problem = msgTagAssignmentFailed
	}

	h.render(w, r, http.StatusOK, "account_form.html", Page{
		Title:             msgAccountEditTitle,
		ActivePage:        "accounts",
		User:              session.User,
		ActiveCompanyID:   session.ActiveCompanyID,
		Account:           &account,
		Departments:       departments,
		AvailableRoles:    h.availableRoles(session),
		Tags:              tags,
		AccountTagIDs:     selectedTags,
		FormAction:        "/accounts/" + strconv.Itoa(targetUserID) + "/edit",
		SubmitLabel:       msgAccountUpdateSubmit,
		Notice:            notice,
		Error:             problem,
		CSRFToken:         h.csrfToken(r),
		CanManageAccounts: h.canManageAccounts(session),
		CanManage:         h.canManage(session),
		CanEditLoginEmail: h.canEditLoginEmail(session),
	})
}

func (h *Handler) accountCreate(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	input, err := accountInputFromForm(r)
	if err != nil {
		h.accountFormError(
			w, r, session, nil,
			err.Error(),
			"/accounts/new",
			msgAccountCreateSubmit,
		)
		return
	}

	if !h.mattermostEnabled(r.Context(), session.ActiveCompanyID) && input.MattermostUsername != "" {
		h.accountFormError(
			w, r, session, nil,
			msgMattermostDisabled,
			"/accounts/new",
			msgAccountCreateSubmit,
		)
		return
	}

	result, err := h.invitations.Create(
		r.Context(),
		session,
		input,
		r.FormValue("send_invitation") != "",
	)
	if err != nil {
		h.accountFormError(
			w, r, session, nil,
			accountUserMessage(err),
			"/accounts/new",
			msgAccountCreateSubmit,
		)
		return
	}

	outcome := "saved"

	switch {
	case result.SendError != nil:
		h.logger.Printf("send invitation: user=%d: %v", result.Account.UserID, result.SendError)

		outcome = "failed"
	case result.Sent:
		outcome = "sent"
	}

	http.Redirect(
		w, r,
		"/accounts/"+strconv.Itoa(result.Account.UserID)+"/edit?created="+outcome,
		http.StatusSeeOther,
	)
}

func (h *Handler) accountUpdate(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	targetUserID, err := accountIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	current, err := h.accounts.Get(r.Context(), session, targetUserID)
	if err != nil {
		h.accountError(w, err)
		return
	}

	input, err := accountInputFromForm(r)
	if err != nil {
		h.accountFormError(
			w, r, session, &targetUserID,
			err.Error(),
			"/accounts/"+strconv.Itoa(targetUserID)+"/edit",
			msgAccountUpdateSubmit,
		)
		return
	}

	mattermostEnabled := h.mattermostEnabled(r.Context(), session.ActiveCompanyID)
	if !mattermostEnabled && input.MattermostUsername != "" {
		h.accountFormError(
			w, r, session, &targetUserID,
			msgMattermostDisabled,
			"/accounts/"+strconv.Itoa(targetUserID)+"/edit",
			msgAccountUpdateSubmit,
		)
		return
	}

	// Profile-only contacts (mobile phone, personal email, Telegram and the
	// personal email visibility flag) are intentionally not updated by the
	// account card or repository. When Mattermost is disabled the hidden
	// field must not wipe a previously saved nickname.
	if !mattermostEnabled {
		input.MattermostUsername = current.MattermostUsername
	}

	updated, err := h.accounts.Update(
		r.Context(),
		session,
		targetUserID,
		input,
	)
	if err != nil {
		h.accountFormError(
			w, r, session, &targetUserID,
			accountUserMessage(err),
			"/accounts/"+strconv.Itoa(targetUserID)+"/edit",
			msgAccountUpdateSubmit,
		)
		return
	}

	tagsFailed := false
	if updated.EmployeeID > 0 {
		if err := h.store.SetEmployeeTags(
			r.Context(),
			session.User.ID,
			session.ActiveCompanyID,
			updated.EmployeeID,
			tagIDsFromForm(r),
		); err != nil {
			h.logger.Printf("save employee tags: employee=%d: %v", updated.EmployeeID, err)
			tagsFailed = true
		}
	}

	target := "/accounts/" + strconv.Itoa(targetUserID) + "/edit?updated=1"
	if tagsFailed {
		target += "&tags=error"
	}

	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (h *Handler) accountResetPassword(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	targetUserID, err := accountIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	temporaryPassword, err := h.accounts.ResetPassword(
		r.Context(),
		session,
		targetUserID,
	)
	if err != nil {
		h.accountError(w, err)
		return
	}

	account, err := h.accounts.Get(r.Context(), session, targetUserID)
	if err != nil {
		h.accountError(w, err)
		return
	}

	h.render(w, r, http.StatusOK, "account_password.html", Page{
		Title:             msgPasswordResetTitle,
		ActivePage:        "accounts",
		User:              session.User,
		ActiveCompanyID:   session.ActiveCompanyID,
		Account:           &account,
		Notice:            msgPasswordReset,
		TemporaryPassword: temporaryPassword,
		CSRFToken:         h.csrfToken(r),
		CanManageAccounts: h.canManageAccounts(session),
		CanManage:         h.canManage(session),
	})
}

func (h *Handler) accountDeactivate(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	targetUserID, err := accountIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	if err := h.accounts.Deactivate(
		r.Context(),
		session,
		targetUserID,
	); err != nil {
		h.accountError(w, err)
		return
	}

	http.Redirect(w, r, "/accounts", http.StatusSeeOther)
}

func (h *Handler) departments(
	ctx context.Context,
	companyID int,
) ([]domain.Department, error) {
	_, departments, _, _, err := h.dir.List(ctx, companyID, "")
	return departments, err
}

func (h *Handler) canManageAccounts(session domain.SessionContext) bool {
	if session.IsSystemAdmin {
		return true
	}

	if session.Membership == nil || !session.Membership.Active {
		return false
	}

	return access.CanViewAccounts(session.Membership.Role)
}

func (h *Handler) canManage(session domain.SessionContext) bool {
	return h.canManageAccounts(session)
}

func (h *Handler) availableRoles(session domain.SessionContext) []domain.Role {
	if session.IsSystemAdmin {
		return []domain.Role{
			domain.RoleSystemAdmin,
			domain.RoleCompanyAdmin,
			domain.RoleHR,
			domain.RoleDepartmentManager,
			domain.RoleEmployee,
		}
	}

	if session.Membership == nil || !session.Membership.Active {
		return nil
	}

	actorRole := session.Membership.Role

	candidates := []domain.Role{
		domain.RoleSystemAdmin,
		domain.RoleCompanyAdmin,
		domain.RoleHR,
		domain.RoleDepartmentManager,
		domain.RoleEmployee,
	}

	var roles []domain.Role
	for _, candidate := range candidates {
		if access.CanAssignRole(actorRole, candidate) {
			roles = append(roles, candidate)
		}
	}

	return roles
}

func accountIDFromPath(r *http.Request) (int, error) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id < 1 {
		return 0, errors.New("invalid account id")
	}
	return id, nil
}

func accountInputFromForm(r *http.Request) (domain.AccountInput, error) {
	departmentID, err := strconv.Atoi(r.FormValue("department_id"))
	if err != nil || departmentID < 0 {
		return domain.AccountInput{}, errors.New(msgInvalidDepartment)
	}

	positionID, err := strconv.Atoi(r.FormValue("position_id"))
	if err != nil || positionID < 0 {
		return domain.AccountInput{}, errors.New(msgInvalidPosition)
	}

	return domain.AccountInput{
		Email:              strings.TrimSpace(r.FormValue("email")),
		FirstName:          strings.TrimSpace(r.FormValue("first_name")),
		LastName:           strings.TrimSpace(r.FormValue("last_name")),
		MiddleName:         strings.TrimSpace(r.FormValue("middle_name")),
		PositionID:         positionID,
		City:               strings.TrimSpace(r.FormValue("city")),
		WorkEmail:          strings.TrimSpace(r.FormValue("work_email")),
		InternalPhone:      strings.TrimSpace(r.FormValue("internal_phone")),
		ShowInDirectory:    r.FormValue("show_in_directory") != "",
		IsSysadmin:         r.FormValue("is_sysadmin") != "",
		MattermostUsername: strings.TrimSpace(r.FormValue("mattermost_username")),
		DepartmentID:       departmentID,
		Role:               domain.Role(r.FormValue("role")),
		Active:             r.FormValue("active") != "",
	}, nil
}

// canEditLoginEmail reports whether the actor may change an employee's login
// email. Company and system administrators can do it; HR keeps it read-only.
func (h *Handler) canEditLoginEmail(session domain.SessionContext) bool {
	if session.IsSystemAdmin {
		return true
	}

	return session.Membership != nil && session.Membership.Active &&
		session.Membership.Role == domain.RoleCompanyAdmin
}

func (h *Handler) accountFormError(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	targetUserID *int,
	message, action, submitLabel string,
) {
	departments, err := h.departments(r.Context(), session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load departments for account form error: %v", err)
		http.Error(w, "departments error", http.StatusInternalServerError)
		return
	}

	var account *domain.Account
	if targetUserID != nil {
		loaded, err := h.accounts.Get(r.Context(), session, *targetUserID)
		if err == nil {
			account = &loaded
		}
	}

	if account == nil {
		account = &domain.Account{Active: true, Role: domain.RoleEmployee}
	}

	tags, err := h.store.Tags(r.Context(), session.ActiveCompanyID)
	if err != nil {
		h.logger.Printf("load tags for account form error: %v", err)
		http.Error(w, "tags error", http.StatusInternalServerError)
		return
	}

	selectedTags := make(map[int]bool)
	if targetUserID != nil {
		if r.Method == http.MethodPost {
			for _, tagID := range tagIDsFromForm(r) {
				selectedTags[tagID] = true
			}
		} else if account.EmployeeID > 0 {
			employeeTags, err := h.store.EmployeeTags(
				r.Context(), session.ActiveCompanyID, account.EmployeeID,
			)
			if err != nil {
				h.logger.Printf("load employee tags for account form error: %v", err)
				http.Error(w, "tags error", http.StatusInternalServerError)
				return
			}
			for _, tag := range employeeTags {
				selectedTags[tag.ID] = true
			}
		}
	}

	h.render(w, r, http.StatusBadRequest, "account_form.html", Page{
		Title:             "Учётная запись",
		ActivePage:        "accounts",
		User:              session.User,
		ActiveCompanyID:   session.ActiveCompanyID,
		Account:           account,
		Departments:       departments,
		AvailableRoles:    h.availableRoles(session),
		Tags:              tags,
		AccountTagIDs:     selectedTags,
		FormAction:        action,
		SubmitLabel:       submitLabel,
		Error:             message,
		CSRFToken:         h.csrfToken(r),
		CanManageAccounts: h.canManageAccounts(session),
		CanManage:         h.canManage(session),
		CanEditLoginEmail: h.canEditLoginEmail(session),
	})
}

func (h *Handler) accountError(w http.ResponseWriter, err error) {
	if errors.Is(err, service.ErrAccountForbidden) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, nil)
		return
	}

	h.logger.Printf("account handler: %v", err)
	http.Error(w, "account error", http.StatusInternalServerError)
}

func (h *Handler) currentUser(r *http.Request) domain.SessionContext {
	return r.Context().Value(userKey{}).(domain.SessionContext)
}

func (h *Handler) render(w http.ResponseWriter, r *http.Request, status int, name string, p Page) {
	h.fillChrome(r, &p)
	h.syncThemeCookie(w, r, p.Theme)

	if (name == "account_form.html" || name == "account_link.html") && p.Positions == nil {
		positions, err := h.store.Positions(r.Context(), p.ActiveCompanyID)
		if err != nil {
			h.logger.Printf("load positions for %s: %v", name, err)
		} else {
			p.Positions = positions
		}
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)

	if err := h.t.ExecuteTemplate(w, name, p); err != nil {
		h.logger.Printf("template: %v", err)
	}
}

// fillChrome adds what the sidebar needs on every signed-in page: the user,
// permissions, CSRF token, the "signed in by link" note and the widgets.
// Pages outside a user session (login, super admin) are left untouched.
func (h *Handler) fillChrome(r *http.Request, p *Page) {
	p.Version = version.Current().Full

	session, ok := r.Context().Value(userKey{}).(domain.SessionContext)
	if !ok {
		return
	}

	if p.User.ID == 0 {
		p.User = session.User
		p.ActiveCompanyID = session.ActiveCompanyID
	}
	if p.ActiveCompanyID == 0 {
		p.ActiveCompanyID = session.ActiveCompanyID
	}

	if p.CSRFToken == "" {
		p.CSRFToken = h.csrfToken(r)
	}

	if session.Company != nil && session.Company.LogoImage != "" {
		p.CompanyLogoURL = "/company/logo"
	}

	p.Theme = p.User.Theme
	if !domain.ValidTheme(p.Theme) {
		p.Theme = ""
		if session.Company != nil {
			p.Theme = domain.EffectiveTheme("", session.Company.DefaultTheme)
		}
	}

	p.CanManage = p.CanManage || h.canManage(session)
	p.CanManageAccounts = p.CanManageAccounts || h.canManageAccounts(session)
	p.CanManageCalendar = p.CanManageCalendar || h.canManageCalendar(session)
	p.Widgets = h.sidebarWidgets(r.Context(), session)

	// Mattermost is configured per organization: the nickname field and links
	// appear only when the current organization has its own server URL.
	mattermost := h.companyMattermostSettings(r.Context(), p.ActiveCompanyID)
	p.MattermostBaseURL = mattermostDeepLinkBase(mattermost.MattermostURL)
	p.MattermostEnabled = mattermost.MattermostEnabled() && p.MattermostBaseURL != ""

	// The service catalog is the only entry point to service accounts for a
	// responsible employee, who usually has no access to management pages.
	if session.ActiveCompanyID > 0 && !session.IsSystemAdmin {
		if h.canViewAllServices(session) {
			p.ShowServicesLink = true
		} else if session.User.ID > 0 && session.Membership != nil && session.Membership.Active {
			ids, err := h.store.ResponsibleServiceIDs(
				r.Context(), session.ActiveCompanyID, session.User.ID,
			)
			if err != nil {
				h.logger.Printf("sidebar services: %v", err)
			} else {
				p.ShowServicesLink = len(ids) > 0
			}
		}
	}

	if c, err := r.Cookie("cw_session"); err == nil {
		p.LinkLogin, _ = h.store.SessionViaLink(r.Context(), c.Value)
	}
}

func (h *Handler) log(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		next.ServeHTTP(w, r)
		h.logger.Printf(
			"%s %s %s",
			r.Method,
			r.URL.Path,
			time.Since(started).Round(time.Millisecond),
		)
	})
}

func validateContactUpdate(update repository.ContactUpdate) string {
	if update.UpdateName {
		lastName := strings.TrimSpace(update.LastName)
		firstName := strings.TrimSpace(update.FirstName)
		middleName := strings.TrimSpace(update.MiddleName)
		if lastName == "" || firstName == "" {
			return msgInvalidProfileName
		}
		for _, value := range []string{lastName, firstName, middleName} {
			if len([]rune(value)) > 100 || strings.ContainsAny(value, "\r\n\t") {
				return msgInvalidProfileNameTooLong
			}
		}
	}

	if update.PersonalEmail != "" {
		if _, err := mail.ParseAddress(update.PersonalEmail); err != nil {
			return msgInvalidPersonalEmail
		}
	}

	if err := validateMessengerUsername(update.TelegramUsername); err != nil {
		return msgInvalidTelegramUsername
	}

	if err := validateMessengerUsername(update.MattermostUsername); err != nil {
		return msgInvalidMattermostUsername
	}

	return ""
}

func validateExternalURL(raw string, telegram bool) error {
	if raw == "" {
		return nil
	}

	parsed, err := url.ParseRequestURI(raw)
	if err != nil {
		return err
	}

	if telegram {
		if parsed.Scheme == "tg" {
			return nil
		}

		if parsed.Scheme == "https" && strings.EqualFold(parsed.Host, "t.me") {
			return nil
		}

		return errors.New("unsupported telegram URL")
	}

	if parsed.Scheme != "https" || parsed.Host == "" {
		return errors.New("mattermost URL must be HTTPS")
	}

	return nil
}

func validateTelegramChatID(value string) error {
	if value == "" {
		return nil
	}
	if len(value) > 32 {
		return errors.New("telegram chat id is too long")
	}

	digits := value
	if strings.HasPrefix(digits, "-") {
		digits = digits[1:]
	}
	if digits == "" {
		return errors.New("telegram chat id must contain digits")
	}

	for _, r := range digits {
		if r < '0' || r > '9' {
			return errors.New("telegram chat id must be numeric")
		}
	}

	return nil
}

func validateMessengerUsername(value string) error {
	if value == "" {
		return nil
	}

	if strings.HasPrefix(value, "@") {
		return errors.New("username must not start with @")
	}

	if strings.ContainsAny(value, " \t\r\n/") {
		return errors.New("username must not contain whitespace or slash")
	}

	if len(value) < 2 || len(value) > 64 {
		return errors.New("username length must be between 2 and 64 characters")
	}

	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9':
		case r == '.' || r == '_' || r == '-':
		default:
			return errors.New("username contains unsupported character")
		}
	}

	return nil
}

func (h *Handler) organizationsList(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)
	canManage := h.canManageOrganization(session, session.ActiveCompanyID)

	if !session.IsSystemAdmin && !canManage {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	notice := ""
	switch r.URL.Query().Get("status") {
	case "created":
		notice = msgOrganizationCreated
	case "updated":
		notice = msgOrganizationUpdated
	case "admin-assigned":
		notice = "Администратор организации назначен."
	}

	var (
		companies []domain.Company
		err       error
	)

	if session.IsSystemAdmin {
		companies, err = h.organizations.List(r.Context())
	} else {
		var company domain.Company

		company, err = h.organizations.Get(r.Context(), session.ActiveCompanyID)
		if err == nil {
			companies = []domain.Company{company}
		}
	}

	if err != nil {
		h.logger.Printf("list organizations: %v", err)
		http.Error(w, "organizations error", http.StatusInternalServerError)
		return
	}

	title := msgOrganizationsTitle
	if !session.IsSystemAdmin {
		title = "Организация"
	}

	h.render(w, r, http.StatusOK, "organizations.html", Page{
		Title:                 title,
		ActivePage:            "management",
		User:                  session.User,
		ActiveCompanyID:       session.ActiveCompanyID,
		Companies:             companies,
		CSRFToken:             h.csrfToken(r),
		CanManage:             h.canManage(session),
		CanManageAccounts:     h.canManageAccounts(session),
		CanManageOrganization: canManage,
		IsSystemAdmin:         session.IsSystemAdmin,
		Notice:                notice,
	})
}

func (h *Handler) organizationNew(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	if !session.IsSystemAdmin {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	h.render(w, r, http.StatusOK, "organization_form.html", Page{
		Title:             msgOrganizationNewTitle,
		ActivePage:        "management",
		User:              session.User,
		ActiveCompanyID:   session.ActiveCompanyID,
		Company:           &domain.Company{TimeZone: "UTC", DefaultTheme: domain.DefaultThemeCode},
		Themes:            domain.Themes,
		FormAction:        "/management/organizations/new",
		SubmitLabel:       msgOrganizationCreateSubmit,
		CSRFToken:         h.csrfToken(r),
		CanManageAccounts: h.canManageAccounts(session),
		CanManage:         h.canManage(session),
		IsSystemAdmin:     session.IsSystemAdmin,
	})
}

func (h *Handler) organizationCreate(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	if !session.IsSystemAdmin {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	company := organizationFromForm(r)
	company, err := h.organizations.Create(r.Context(), session.User.ID, company)
	if err != nil {
		h.organizationFormError(
			w, r, session, &company,
			err.Error(),
			"/management/organizations/new",
			msgOrganizationCreateSubmit,
		)
		return
	}
	if session.User.ID == 0 {
		http.Redirect(
			w,
			r,
			"/management/organizations/"+strconv.Itoa(company.ID)+"/admins?status=created",
			http.StatusSeeOther,
		)
		return
	}

	if err := h.store.SetActiveCompany(
		r.Context(),
		session.User.ID,
		company.ID,
	); err != nil {
		h.logger.Printf("set active company after creation: %v", err)
		http.Error(w, "organization created, but switching failed", http.StatusInternalServerError)
		return
	}

	cookie, err := r.Cookie("cw_session")
	if err != nil {
		http.Redirect(w, r, "/login", http.StatusFound)
		return
	}

	if err := h.store.UpdateSessionCompany(
		r.Context(),
		cookie.Value,
		company.ID,
	); err != nil {
		h.logger.Printf("update session company after creation: %v", err)
		http.Error(w, "organization created, but session update failed", http.StatusInternalServerError)
		return
	}

	http.Redirect(
		w, r,
		"/management/organizations?status=created",
		http.StatusSeeOther,
	)
}

func (h *Handler) organizationEdit(w http.ResponseWriter, r *http.Request) {
	id, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	session, ok := h.requireOrganizationAccess(w, r, id)
	if !ok {
		return
	}

	company, err := h.organizations.Get(r.Context(), id)
	if err != nil {
		h.organizationError(w, err)
		return
	}

	h.render(w, r, http.StatusOK, "organization_form.html", Page{
		Title:             msgOrganizationEditTitle,
		ActivePage:        "management",
		User:              session.User,
		ActiveCompanyID:   session.ActiveCompanyID,
		Company:           &company,
		Themes:            domain.Themes,
		FormAction:        "/management/organizations/" + strconv.Itoa(id) + "/edit",
		SubmitLabel:       msgOrganizationUpdateSubmit,
		CSRFToken:         h.csrfToken(r),
		CanManageAccounts: h.canManageAccounts(session),
		CanManage:         h.canManage(session),
		IsSystemAdmin:     session.IsSystemAdmin,
	})
}

func (h *Handler) organizationUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := organizationIDFromPath(r)
	if err != nil {
		http.NotFound(w, r)
		return
	}

	session, ok := h.requireOrganizationAccess(w, r, id)
	if !ok {
		return
	}

	company := organizationFromForm(r)
	company.ID = id

	if err := h.organizations.Update(r.Context(), company); err != nil {
		h.organizationFormError(
			w, r, session, &company,
			err.Error(),
			"/management/organizations/"+strconv.Itoa(id)+"/edit",
			msgOrganizationUpdateSubmit,
		)
		return
	}

	http.Redirect(
		w, r,
		"/management/organizations?status=updated",
		http.StatusSeeOther,
	)
}

func organizationFromForm(r *http.Request) domain.Company {
	return domain.Company{
		Name:         r.FormValue("name"),
		LogoText:     r.FormValue("logo_text"),
		TimeZone:     r.FormValue("time_zone"),
		DefaultTheme: r.FormValue("default_theme"),
	}
}

func organizationIDFromPath(r *http.Request) (int, error) {
	id, err := strconv.Atoi(r.PathValue("id"))
	if err != nil || id < 1 {
		return 0, errors.New("invalid organization id")
	}
	return id, nil
}

func (h *Handler) organizationFormError(
	w http.ResponseWriter,
	r *http.Request,
	session domain.SessionContext,
	c *domain.Company,
	message, action, submitLabel string,
) {
	if c == nil {
		c = &domain.Company{TimeZone: "UTC", DefaultTheme: domain.DefaultThemeCode}
	}

	h.render(w, r, http.StatusBadRequest, "organization_form.html", Page{
		Title:             "Организация",
		ActivePage:        "management",
		User:              session.User,
		ActiveCompanyID:   session.ActiveCompanyID,
		Company:           c,
		Themes:            domain.Themes,
		Error:             message,
		FormAction:        action,
		SubmitLabel:       submitLabel,
		CSRFToken:         h.csrfToken(r),
		CanManageAccounts: h.canManageAccounts(session),
		CanManage:         h.canManage(session),
	})
}

func (h *Handler) organizationError(w http.ResponseWriter, err error) {
	if errors.Is(err, sql.ErrNoRows) {
		http.NotFound(w, nil)
		return
	}

	h.logger.Printf("organization handler: %v", err)
	http.Error(w, "organization error", http.StatusInternalServerError)
}

func accountUserMessage(err error) string {
	if errors.Is(err, service.ErrAccountForbidden) {
		return msgAccountForbidden
	}

	if errors.Is(err, repository.ErrPositionNotFound) {
		return msgPositionNotInDirectory
	}

	if errors.Is(err, service.ErrAccountInvalid) {
		return err.Error()
	}

	message := err.Error()

	switch {
	case errors.Is(err, repository.ErrUserNotFound):
		return "Пользователь с таким email не найден."
	case errors.Is(err, repository.ErrAccountAlreadyLinked):
		return "Пользователь уже связан с этой компанией."
	case strings.Contains(
		message,
		"UNIQUE constraint failed: employees.company_id, employees.work_email",
	):
		return msgWorkEmailAlreadyUsed
	case strings.Contains(message, "UNIQUE constraint failed: users.email"):
		return msgLoginEmailAlreadyUsed
	case strings.Contains(message, "department does not belong to company"):
		return msgDepartmentForeignCompany
	}

	return msgAccountSaveFailed
}

func (h *Handler) userSearch(w http.ResponseWriter, r *http.Request) {
	session := h.currentUser(r)

	if !h.canManageAccounts(session) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}

	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if len(query) < 2 {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"results": []domain.UserSearchResult{},
		})
		return
	}

	results, err := h.store.SearchUsers(r.Context(), query, 10)
	if err != nil {
		h.logger.Printf("search users: %v", err)
		http.Error(w, "search error", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"results": results,
	})
}

func firstActiveCompanyID(user domain.User) int {
	for _, membership := range user.Memberships {
		if membership.Active {
			return membership.CompanyID
		}
	}

	return 0
}
