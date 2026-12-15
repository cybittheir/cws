package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/mail"
	"strings"
	"time"

	"corporate-workspace/internal/access"
	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

const importBatchTTL = 30 * time.Minute

type ImportAction string

const (
	ImportActionCreate   ImportAction = "create"
	ImportActionUpdate   ImportAction = "update"
	ImportActionLink     ImportAction = "link"
	ImportActionSkip     ImportAction = "skip"
	ImportActionError    ImportAction = "error"
	ImportActionDeferred ImportAction = "deferred"
	importKindPlan                    = "plan"
	importKindReport                  = "report"
)

func (a ImportAction) Label() string {
	switch a {
	case ImportActionCreate:
		return "Создать"
	case ImportActionUpdate:
		return "Обновить"
	case ImportActionLink:
		return "Связать с компанией"
	case ImportActionSkip:
		return "Без изменений"
	case ImportActionDeferred:
		return "Отложено (лимит)"
	default:
		return "Ошибка"
	}
}

type ImportChange struct {
	Field string
	Old   string
	New   string
}

type ImportRow struct {
	ImportRecord
	DepartmentID int
	Action       ImportAction
	UserID       int
	Changes      []ImportChange
	Note         string
	Errors       []string
}

type ImportPlan struct {
	Rows     []ImportRow
	Creates  int
	Updates  int
	Links    int
	Skips    int
	Failures int
	Deferred int
	MaxNew   int
	NoSite   bool
}

type ImportBatch struct {
	Kind     string
	FileName string
	Ignored  []string
	Plan     ImportPlan
}

type ImportService struct {
	store       repository.Store
	invitations *InvitationService
	now         func() time.Time
}

// NewTotal is the number of new employees in the file, including the ones
// postponed because of the per-import limit.
func (p ImportPlan) NewTotal() int {
	return p.Creates + p.Deferred
}

func NewImportService(store repository.Store, invitations *InvitationService) *ImportService {
	return &ImportService{store: store, invitations: invitations, now: time.Now}
}

type importEnv struct {
	byWork      map[string]domain.Account
	byLogin     map[string]domain.Account
	positions   map[string]string
	departments map[string]int
	pathByID    map[int]string
	lookup      repository.ImportLookup
}

func importRole(actor domain.SessionContext) (domain.Role, error) {
	role, ok := effectiveRole(actor)
	if !ok || !access.CanCreateAccounts(role) || !access.CanEditAccounts(role) {
		return "", ErrAccountForbidden
	}

	return role, nil
}

// BuildPlan classifies every row. It never writes anything.
func (s *ImportService) BuildPlan(
	ctx context.Context,
	actor domain.SessionContext,
	records []ImportRecord,
) (ImportPlan, error) {
	role, err := importRole(actor)
	if err != nil {
		return ImportPlan{}, err
	}

	companyID := actor.ActiveCompanyID

	accounts, err := s.store.Accounts(ctx, companyID)
	if err != nil {
		return ImportPlan{}, err
	}

	positions, err := s.store.Positions(ctx, companyID)
	if err != nil {
		return ImportPlan{}, err
	}

	departments, err := s.store.Departments(ctx, companyID)
	if err != nil {
		return ImportPlan{}, err
	}

	env := &importEnv{
		byWork:      make(map[string]domain.Account),
		byLogin:     make(map[string]domain.Account),
		positions:   make(map[string]string),
		departments: make(map[string]int),
		pathByID:    make(map[int]string),
	}

	for _, account := range accounts {
		if key := strings.ToLower(strings.TrimSpace(account.WorkEmail)); key != "" {
			env.byWork[key] = account
		}

		if key := strings.ToLower(strings.TrimSpace(account.Email)); key != "" {
			env.byLogin[key] = account
		}
	}

	for _, position := range positions {
		env.positions[normalizeImportKey(position.Name)] = position.Name
	}

	for _, department := range departments {
		env.departments[normalizeImportPath(department.Path)] = department.ID
		env.pathByID[department.ID] = department.Path
	}

	emails := make([]string, 0, len(records))

	for _, record := range records {
		if email := strings.ToLower(record.WorkEmail); email != "" {
			emails = append(emails, email)
		}
	}

	env.lookup, err = s.store.ImportLookup(ctx, companyID, emails)
	if err != nil {
		return ImportPlan{}, err
	}

	settings, err := s.store.CompanySettings(ctx, companyID)
	if err != nil {
		return ImportPlan{}, err
	}

	maxNew := settings.ImportMaxNew
	if maxNew < domain.ImportMaxNewMin {
		maxNew = domain.ImportMaxNewDefault
	}
	if maxNew > domain.ImportMaxNewMax {
		maxNew = domain.ImportMaxNewMax
	}

	plan := ImportPlan{Rows: make([]ImportRow, 0, len(records)), MaxNew: maxNew}

	firstLine := make(map[string]int)

	for _, record := range records {
		row := planImportRow(env, role, record, firstLine)
		if row.Action == ImportActionCreate && plan.Creates >= plan.MaxNew {
			row.Action = ImportActionDeferred
			row.Note = fmt.Sprintf(
				"превышен лимит: за один импорт создаётся не более %d новых сотрудников",
				plan.MaxNew,
			)
		}
		switch row.Action {
		case ImportActionCreate:
			plan.Creates++
		case ImportActionUpdate:
			plan.Updates++
		case ImportActionLink:
			plan.Links++
		case ImportActionSkip:
			plan.Skips++
		case ImportActionDeferred:
			plan.Deferred++
		default:
			plan.Failures++
		}

		plan.Rows = append(plan.Rows, row)
	}

	if plan.Creates > 0 {
		hosts, err := s.store.CompanyHosts(ctx, companyID)
		if err != nil {
			return ImportPlan{}, err
		}

		plan.NoSite = true

		for _, host := range hosts {
			if host.Kind == domain.HostKindApp {
				plan.NoSite = false
			}
		}
	}

	return plan, nil
}

func planImportRow(
	env *importEnv,
	role domain.Role,
	record ImportRecord,
	firstLine map[string]int,
) ImportRow {
	row := ImportRow{ImportRecord: record}
	email := strings.ToLower(record.WorkEmail)

	if record.WorkEmail == "" {
		row.Errors = append(row.Errors, "не указан рабочий email")
	} else if addr, err := mail.ParseAddress(record.WorkEmail); err != nil || addr.Address != record.WorkEmail {
		row.Errors = append(row.Errors, "некорректный рабочий email")
	} else if line, dup := firstLine[email]; dup {
		row.Errors = append(row.Errors, fmt.Sprintf("рабочий email повторяется (строка %d)", line))
	} else {
		firstLine[email] = record.Line
	}

	if record.Position != "" {
		if canonical, ok := env.positions[normalizeImportKey(record.Position)]; ok {
			row.Position = canonical
		} else {
			row.Errors = append(row.Errors, fmt.Sprintf("должность «%s» не найдена в справочнике", record.Position))
		}
	}

	if record.Department != "" {
		if id, ok := env.departments[normalizeImportPath(record.Department)]; ok {
			row.DepartmentID = id
		} else {
			row.Errors = append(row.Errors, fmt.Sprintf("подразделение «%s» не найдено", record.Department))
		}
	}

	if len(row.Errors) > 0 {
		row.Action = ImportActionError

		return row
	}

	if existing, ok := env.byWork[email]; ok {
		return planImportUpdate(env, role, row, existing, false)
	}

	if ref, ok := env.lookup.EmployeesByWorkEmail[email]; ok {
		row.Action = ImportActionError

		if ref.UserID == 0 {
			row.Errors = append(row.Errors, "карточка сотрудника без учётной записи: создайте учётную запись вручную")
		} else {
			row.Errors = append(row.Errors, "сотрудник найден, но недоступен для изменения")
		}

		return row
	}

	if existing, ok := env.byLogin[email]; ok {
		return planImportUpdate(env, role, row, existing, true)
	}

	if userID, ok := env.lookup.UsersByLogin[email]; ok {
		if row.Position == "" {
			row.Action = ImportActionError
			row.Errors = append(row.Errors, "не указана должность")

			return row
		}

		row.Action = ImportActionLink
		row.UserID = userID
		row.Note = "в системе уже есть аккаунт с таким email (другая компания): он будет связан с вашей компанией, пароль и профиль не меняются"

		return row
	}

	if row.LastName == "" {
		row.Errors = append(row.Errors, "не указана фамилия")
	}

	if row.FirstName == "" {
		row.Errors = append(row.Errors, "не указано имя")
	}

	if row.Position == "" {
		row.Errors = append(row.Errors, "не указана должность")
	}

	if len(row.Errors) > 0 {
		row.Action = ImportActionError

		return row
	}

	row.Action = ImportActionCreate
	row.Note = "будет создан без пароля, приглашение уйдёт на рабочий email"

	return row
}

func planImportUpdate(
	env *importEnv,
	role domain.Role,
	row ImportRow,
	existing domain.Account,
	byLogin bool,
) ImportRow {
	row.UserID = existing.UserID

	if !access.CanAssignRole(role, existing.Role) {
		row.Action = ImportActionError
		row.Errors = append(row.Errors, "нет прав изменять эту учётную запись")

		return row
	}

	var changes []ImportChange

	if byLogin {
		changes = appendImportChange(changes, "Рабочий email", existing.WorkEmail, row.WorkEmail)
	}

	changes = appendImportChange(changes, "Фамилия", existing.LastName, row.LastName)
	changes = appendImportChange(changes, "Имя", existing.FirstName, row.FirstName)
	changes = appendImportChange(changes, "Отчество", existing.MiddleName, row.MiddleName)
	changes = appendImportChange(changes, "Должность", existing.Position, row.Position)

	if row.Department != "" && row.DepartmentID != existing.DepartmentID {
		old := env.pathByID[existing.DepartmentID]
		if old == "" {
			old = existing.Department
		}

		changes = append(changes, ImportChange{
			Field: "Подразделение",
			Old:   old,
			New:   env.pathByID[row.DepartmentID],
		})
	}

	changes = appendImportChange(changes, "Внутренний телефон", existing.InternalPhone, row.InternalPhone)
	changes = appendImportChange(changes, "Мобильный телефон", existing.MobilePhone, row.MobilePhone)
	changes = appendImportChange(changes, "Город", existing.City, row.City)

	row.Changes = changes

	if len(changes) == 0 {
		row.Action = ImportActionSkip
		row.Note = "без изменений"

		return row
	}

	row.Action = ImportActionUpdate

	if byLogin {
		row.Note = "найден по email для входа; рабочий email будет заменён"
	}

	return row
}

func appendImportChange(changes []ImportChange, field, oldValue, newValue string) []ImportChange {
	if newValue == "" || newValue == oldValue {
		return changes
	}

	return append(changes, ImportChange{Field: field, Old: oldValue, New: newValue})
}

// SaveBatch stores the plan for the preview page and the later confirmation.

func (s *ImportService) savePayload(
	ctx context.Context,
	actor domain.SessionContext,
	value any,
	ttl time.Duration,
) (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("generate import batch id: %w", err)
	}

	id := hex.EncodeToString(raw)

	payload, err := json.Marshal(value)
	if err != nil {
		return "", err
	}

	if err := s.store.SaveImportBatch(
		ctx, id, actor.ActiveCompanyID, actor.User.ID, payload, s.now().Add(ttl),
	); err != nil {
		return "", err
	}

	return id, nil
}

func (s *ImportService) loadPayload(
	ctx context.Context,
	actor domain.SessionContext,
	id string,
) ([]byte, error) {
	if _, err := importRole(actor); err != nil {
		return nil, err
	}

	if _, err := hex.DecodeString(id); err != nil || len(id) != 32 {
		return nil, repository.ErrImportBatchNotFound
	}

	return s.store.ImportBatch(ctx, id, actor.ActiveCompanyID, actor.User.ID)
}

// SaveBatch stores the plan for the preview page and the later confirmation.
func (s *ImportService) SaveBatch(
	ctx context.Context,
	actor domain.SessionContext,
	batch ImportBatch,
) (string, error) {
	if _, err := importRole(actor); err != nil {
		return "", err
	}

	batch.Kind = importKindPlan

	return s.savePayload(ctx, actor, batch, importBatchTTL)
}

func (s *ImportService) LoadBatch(
	ctx context.Context,
	actor domain.SessionContext,
	id string,
) (ImportBatch, error) {
	payload, err := s.loadPayload(ctx, actor, id)
	if err != nil {
		return ImportBatch{}, err
	}

	var batch ImportBatch

	if err := json.Unmarshal(payload, &batch); err != nil {
		return ImportBatch{}, err
	}

	if batch.Kind != importKindPlan {
		return ImportBatch{}, repository.ErrImportBatchNotFound
	}

	return batch, nil
}

// NeedsConfirmation marks rows that change existing data and need a manual tick.
func (r ImportRow) NeedsConfirmation() bool {
	return r.Action == ImportActionUpdate || r.Action == ImportActionLink
}
