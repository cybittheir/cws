package domain

import (
	"strings"
	"time"
	"unicode"
)

const (
	OnboardingStatusAwaitingServices = "awaiting_services"
	OnboardingStatusWaitingStart     = "waiting_start"
	OnboardingStatusActive           = "active"
	OnboardingStatusCancelled        = "cancelled"

	OnboardingServicePendingEmail   = "pending_email"
	OnboardingServicePending        = "pending"
	OnboardingServiceDone           = "done"
	OnboardingServiceDeletion       = "deletion_pending"
	OnboardingServiceDeletionDone   = "deletion_done"
	OnboardingServiceNotConnected   = "not_connected"
	OnboardingServiceCancelled      = "cancelled"
	OnboardingEquipmentPending      = "pending"
	OnboardingEquipmentDone         = "done"
	OnboardingEquipmentNotRequired  = "not_required"
	OnboardingEquipmentDeletion     = "deletion_pending"
	OnboardingEquipmentDeleted      = "deletion_done"
	OnboardingEquipmentNotInstalled = "not_installed"

	OnboardingStage1         = "stage1"
	OnboardingStage2         = "stage2"
	OnboardingStageServices  = "services"
	OnboardingStageEquipment = "equipment"
	OnboardingStageActivate  = "activation"
	OnboardingStageCancel    = "cancellation"
)

// OnboardingInput is the stage-1 data entered by HR or a company administrator.
type OnboardingInput struct {
	LastName     string
	FirstName    string
	MiddleName   string
	DepartmentID int
	PositionID   int
	StartDate    string
	Comment      string
}

// OnboardingSelectionInput is the stage-2 data saved by department heads,
// HR or a company administrator.
type OnboardingSelectionInput struct {
	ServiceIDs          []int
	ServicesNotRequired bool
	WaitForEmail        bool
	EquipmentRequired   bool
	AdditionalComment   string
	ConfirmChange       bool
}

// OnboardingRequest is one pre-hire workplace request with its candidate card.
type OnboardingRequest struct {
	ID                         int
	CompanyID                  int
	EmployeeID                 int
	UserID                     int
	CreatedByUserID            int
	CreatorName                string
	LastName                   string
	FirstName                  string
	MiddleName                 string
	DepartmentID               int
	DepartmentName             string
	ParentDepartmentID         int
	ParentDepartmentHeadUserID int
	DepartmentHeadUserID       int
	PositionID                 int
	PositionName               string
	StartDate                  string
	Email                      string
	Status                     string
	ServicesNotRequired        bool
	WaitForEmail               bool
	EquipmentRequired          bool
	EquipmentExecutorUserID    int
	EquipmentExecutorName      string
	EquipmentStatus            string
	EquipmentComment           string
	ReminderSentAt             string
	InvitationSentAt           string
	HasSysadmin                bool
	CreatedAt                  string
	UpdatedAt                  string
	ActivatedAt                string
	CancelledAt                string
	Services                   []OnboardingServiceRequest
	Comments                   []OnboardingComment
}

// AvatarURL is empty because candidates do not have a profile avatar yet.
func (r OnboardingRequest) AvatarURL() string {
	return ""
}

// Initials returns the fallback avatar initials in first + last name order.
func (r OnboardingRequest) Initials() string {
	first := []rune(strings.TrimSpace(r.FirstName))
	last := []rune(strings.TrimSpace(r.LastName))
	result := make([]rune, 0, 2)
	if len(first) > 0 {
		result = append(result, unicode.ToUpper(first[0]))
	}
	if len(last) > 0 {
		result = append(result, unicode.ToUpper(last[0]))
	}
	if len(result) == 0 {
		return "?"
	}
	return string(result)
}

// FullName returns the candidate name in last-first-middle order.
func (r OnboardingRequest) FullName() string {
	parts := make([]string, 0, 3)
	for _, value := range []string{r.LastName, r.FirstName, r.MiddleName} {
		if value = strings.TrimSpace(value); value != "" {
			parts = append(parts, value)
		}
	}
	return strings.Join(parts, " ")
}

// HasActiveService reports whether the given service is currently selected
// (not cancelled) in the request.
func (r OnboardingRequest) HasActiveService(serviceID int) bool {
	for _, service := range r.Services {
		if service.ServiceID == serviceID && service.Status != OnboardingServiceCancelled {
			return true
		}
	}
	return false
}

// OnboardingServiceRequest is one selected service of a candidate.
type OnboardingServiceRequest struct {
	ID                 int
	RequestID          int
	ServiceID          int
	ServiceName        string
	IsEmailService     bool
	ExecutorUserID     int
	ExecutorEmployeeID int
	ExecutorName       string
	ExecutorEmail      string
	Status             string
	Login              string
	Note               string
	ServiceAccountID   int
	CompletedAt        string
}

func (s OnboardingServiceRequest) IsDeletion() bool {
	return s.Status == OnboardingServiceDeletion
}

// StatusLabel returns the Russian status of the onboarding request.
func (r OnboardingRequest) StatusLabel() string {
	switch r.Status {
	case OnboardingStatusAwaitingServices:
		return "Ожидает выбора сервисов"
	case OnboardingStatusWaitingStart:
		return "Ожидает выхода"
	case OnboardingStatusActive:
		return "Вышел на работу"
	case OnboardingStatusCancelled:
		return "Отменена"
	default:
		return r.Status
	}
}

// StatusLabel returns the Russian service request status.
func (s OnboardingServiceRequest) StatusLabel() string {
	switch s.Status {
	case OnboardingServicePendingEmail:
		return "Ожидает email"
	case OnboardingServicePending:
		return "Ожидает исполнителя"
	case OnboardingServiceDone:
		return "Учётная запись создана"
	case OnboardingServiceDeletion:
		return "Требуется удаление"
	case OnboardingServiceDeletionDone:
		return "Удалено"
	case OnboardingServiceNotConnected:
		return "Не был подключён"
	case OnboardingServiceCancelled:
		return "Отменён"
	default:
		return s.Status
	}
}

// EquipmentStatusLabel returns the Russian equipment status.
func (r OnboardingRequest) EquipmentStatusLabel() string {
	switch r.EquipmentStatus {
	case OnboardingEquipmentPending:
		return "Ожидает выполнения"
	case OnboardingEquipmentDone:
		return "Выполнено"
	case OnboardingEquipmentNotRequired:
		return "Не требуется"
	case OnboardingEquipmentDeletion:
		return "Требуется удаление/возврат"
	case OnboardingEquipmentDeleted:
		return "Удалено"
	case OnboardingEquipmentNotInstalled:
		return "Не устанавливалось"
	default:
		return r.EquipmentStatus
	}
}

// StageLabel returns a readable comment stage.
func (c OnboardingComment) StageLabel() string {
	switch c.Stage {
	case OnboardingStage1:
		return "Этап 1"
	case OnboardingStage2:
		return "Этап 2"
	case OnboardingStageServices:
		return "Службы"
	case OnboardingStageEquipment:
		return "Оборудование"
	case OnboardingStageActivate:
		return "Активация"
	case OnboardingStageCancel:
		return "Отмена"
	default:
		return c.Stage
	}
}

// OnboardingComment is one entry of the request comment journal.
type OnboardingComment struct {
	ID           int
	RequestID    int
	AuthorUserID int
	AuthorName   string
	Stage        string
	Body         string
	CreatedAt    string
}

// OnboardingRecipient is a manager or creator who receives a magic link.
type OnboardingRecipient struct {
	UserID    int
	Email     string
	FirstName string
	LastName  string
	FullName  string
	IsCreator bool
}

// OnboardingTokenInput is a freshly generated one-time link token.
type OnboardingTokenInput struct {
	RecipientUserID int
	Email           string
	TokenHash       string
	ExpiresAt       time.Time
}

// OnboardingTokenResult identifies the recipient after a magic-link login.
type OnboardingTokenResult struct {
	RequestID int
	CompanyID int
	UserID    int
}

// OnboardingNotificationService is one service in an executor notification.
type OnboardingNotificationService struct {
	RequestServiceID int
	ServiceName      string
	Deletion         bool
}

// OnboardingNotificationTask is a grouped notification for one executor.
type OnboardingNotificationTask struct {
	ExecutorUserID int
	Pool           bool
	Services       []OnboardingNotificationService
}

// OnboardingConfirmation is one service request completed by an executor.
type OnboardingConfirmation struct {
	RequestServiceID int
	Status           string
	Login            string
	Note             string
}

// OnboardingNotificationPlan contains pending notifications that have not yet
// been sent for a request.
type OnboardingNotificationPlan struct {
	Request           OnboardingRequest
	ServiceTasks      []OnboardingNotificationTask
	ServiceIDs        []int
	DeletionIDs       []int
	EquipmentTask     *OnboardingEquipmentTask
	EquipmentDeletion bool
}

// OnboardingEquipmentTask describes an unnotified equipment assignment.
type OnboardingEquipmentTask struct {
	ExecutorUserID int
	ExecutorName   string
	ExecutorEmail  string
	Pool           bool
}

// Service request action values for executor completion.
const (
	OnboardingActionDone         = "done"
	OnboardingActionDeletionDone = "deletion_done"
	OnboardingActionNotConnected = "not_connected"
)
