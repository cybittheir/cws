package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

const importReportTTL = 24 * time.Hour

var ErrImportNothingSelected = errors.New("nothing selected for import")

const (
	importResultCreated      = "created"
	importResultInvited      = "invited"
	importResultInviteFailed = "invite_failed"
	importResultUpdated      = "updated"
	importResultLinked       = "linked"
	importResultSkipped      = "skipped"
	importResultFailed       = "failed"
	importResultPending      = "pending"
)

type ImportOutcome struct {
	Line    int
	Name    string
	Email   string
	Action  ImportAction
	Result  string
	Message string
}

func (o ImportOutcome) ResultLabel() string {
	switch o.Result {
	case importResultCreated:
		return "Создан"
	case importResultInvited:
		return "Создан, приглашение отправлено"
	case importResultInviteFailed:
		return "Создан, приглашение не отправлено"
	case importResultUpdated:
		return "Обновлён"
	case importResultLinked:
		return "Связан с компанией"
	case importResultSkipped:
		return "Пропущено"
	default:
		return "Ошибка"
	}
}

// ProblemRow marks outcomes that need attention in the report.
func (o ImportOutcome) ProblemRow() bool {
	return o.Result == importResultInviteFailed || o.Result == importResultFailed
}

type ImportReport struct {
	Kind         string
	FileName     string
	Outcomes     []ImportOutcome
	Created      int
	Invited      int
	InviteFailed int
	Updated      int
	Linked       int
	Skipped      int
	Failed       int
}

// Apply re-plans the stored batch against the current data and applies the
// rows that are safe: new employees, plus the updates and links the user
// ticked. A row whose plan changed since the preview is skipped.
// The returned report id is empty when the report could not be stored.
func (s *ImportService) Apply(
	ctx context.Context,
	actor domain.SessionContext,
	batchID string,
	confirmed map[int]bool,
) (ImportReport, string, error) {
	batch, err := s.LoadBatch(ctx, actor, batchID)
	if err != nil {
		return ImportReport{}, "", err
	}

	records := make([]ImportRecord, len(batch.Plan.Rows))
	for i, row := range batch.Plan.Rows {
		records[i] = row.ImportRecord
	}

	fresh, err := s.BuildPlan(ctx, actor, records)
	if err != nil {
		return ImportReport{}, "", err
	}

	report := ImportReport{Kind: importKindReport, FileName: batch.FileName}
	expiresAt := s.now().Add(defaultInvitationTTL).UTC()
	tokens := make(map[int]string)
	outcomeIndex := make(map[int]int)

	var ops []repository.ImportOp

	for i, planned := range batch.Plan.Rows {
		current := fresh.Rows[i]

		outcome := ImportOutcome{
			Line:   planned.Line,
			Name:   importDisplayName(planned.ImportRecord),
			Email:  planned.WorkEmail,
			Action: planned.Action,
		}

		finish := func(result, message string) {
			outcome.Result = result
			outcome.Message = message
			outcomeIndex[outcome.Line] = len(report.Outcomes)
			report.Outcomes = append(report.Outcomes, outcome)
		}

		switch planned.Action {
		case ImportActionError:
			report.Failed++
			finish(importResultFailed, strings.Join(planned.Errors, "; "))

			continue
		case ImportActionSkip:
			report.Skipped++
			finish(importResultSkipped, "без изменений")

			continue
		case ImportActionDeferred:
			report.Skipped++
			finish(importResultSkipped, planned.Note)

			continue
		case ImportActionUpdate, ImportActionLink:
			if !confirmed[planned.Line] {
				report.Skipped++
				finish(importResultSkipped, "не подтверждено")

				continue
			}
		}

		if current.Action == ImportActionDeferred {
			report.Skipped++
			finish(importResultSkipped, current.Note)

			continue
		}

		if !sameImportRow(planned, current) {
			report.Skipped++
			finish(importResultSkipped, "данные изменились после предпросмотра: загрузите файл заново")

			continue
		}

		op, token, err := importOpFor(current, expiresAt)
		if err != nil {
			return ImportReport{}, "", err
		}

		if token != "" {
			tokens[current.Line] = token
		}

		ops = append(ops, op)
		finish(importResultPending, "")
	}

	if len(ops) == 0 {
		return ImportReport{}, "", ErrImportNothingSelected
	}

	applied, err := s.store.ApplyImport(ctx, actor.User.ID, actor.ActiveCompanyID, batchID, ops)
	if err != nil {
		return ImportReport{}, "", err
	}

	for _, item := range applied {
		outcome := &report.Outcomes[outcomeIndex[item.Line]]

		switch item.Kind {
		case repository.ImportOpCreate:
			report.Created++

			account := domain.Account{
				UserID:    item.UserID,
				CompanyID: actor.ActiveCompanyID,
				Email:     strings.ToLower(outcome.Email),
				FullName:  outcome.Name,
			}

			if err := s.deliverInvitation(ctx, actor, account, tokens[item.Line], expiresAt); err != nil {
				outcome.Result = importResultInviteFailed
				outcome.Message = "приглашение не отправлено, сотрудник остаётся неактивным: " + err.Error()
				report.InviteFailed++
			} else {
				outcome.Result = importResultInvited
				outcome.Message = "приглашение отправлено"
				report.Invited++
			}
		case repository.ImportOpUpdate:
			outcome.Result = importResultUpdated
			report.Updated++
		case repository.ImportOpLink:
			outcome.Result = importResultLinked
			report.Linked++
		}
	}

	reportID, err := s.savePayload(ctx, actor, report, importReportTTL)
	if err != nil {
		reportID = ""
	}

	return report, reportID, nil
}

func (s *ImportService) LoadReport(
	ctx context.Context,
	actor domain.SessionContext,
	id string,
) (ImportReport, error) {
	payload, err := s.loadPayload(ctx, actor, id)
	if err != nil {
		return ImportReport{}, err
	}

	var report ImportReport

	if err := json.Unmarshal(payload, &report); err != nil {
		return ImportReport{}, err
	}

	if report.Kind != importKindReport {
		return ImportReport{}, repository.ErrImportBatchNotFound
	}

	return report, nil
}

func (s *ImportService) deliverInvitation(
	ctx context.Context,
	actor domain.SessionContext,
	account domain.Account,
	token string,
	expiresAt time.Time,
) error {
	if s.invitations == nil {
		return errors.New("отправка приглашений не настроена")
	}

	return s.invitations.Deliver(ctx, actor, account, token, expiresAt)
}

func sameImportRow(a, b ImportRow) bool {
	if a.Action != b.Action ||
		a.UserID != b.UserID ||
		a.DepartmentID != b.DepartmentID ||
		len(a.Changes) != len(b.Changes) {
		return false
	}

	for i := range a.Changes {
		if a.Changes[i] != b.Changes[i] {
			return false
		}
	}

	return true
}

func hasImportChange(row ImportRow, field string) bool {
	for _, change := range row.Changes {
		if change.Field == field {
			return true
		}
	}

	return false
}

func importDisplayName(record ImportRecord) string {
	var parts []string

	for _, part := range []string{record.LastName, record.FirstName, record.MiddleName} {
		if part != "" {
			parts = append(parts, part)
		}
	}

	return strings.Join(parts, " ")
}

func importOpFor(row ImportRow, expiresAt time.Time) (repository.ImportOp, string, error) {
	op := repository.ImportOp{Line: row.Line, UserID: row.UserID}
	workEmail := strings.ToLower(row.WorkEmail)

	switch row.Action {
	case ImportActionCreate:
		token, hash, err := newInvitationToken()
		if err != nil {
			return op, "", err
		}

		op.Kind = repository.ImportOpCreate
		op.LastName = row.LastName
		op.FirstName = row.FirstName
		op.MiddleName = row.MiddleName
		op.Position = row.Position
		op.WorkEmail = workEmail
		op.InternalPhone = row.InternalPhone
		op.MobilePhone = row.MobilePhone
		op.City = row.City
		op.DepartmentID = row.DepartmentID
		op.TokenHash = hash
		op.ExpiresAt = expiresAt

		return op, token, nil

	case ImportActionLink:
		op.Kind = repository.ImportOpLink
		op.Position = row.Position
		op.WorkEmail = workEmail
		op.InternalPhone = row.InternalPhone
		op.DepartmentID = row.DepartmentID

		return op, "", nil

	case ImportActionUpdate:
		op.Kind = repository.ImportOpUpdate
		op.LastName = row.LastName
		op.FirstName = row.FirstName
		op.MiddleName = row.MiddleName
		op.Position = row.Position
		op.InternalPhone = row.InternalPhone
		op.MobilePhone = row.MobilePhone
		op.City = row.City

		if hasImportChange(row, "Рабочий email") {
			op.WorkEmail = workEmail
		}

		if hasImportChange(row, "Подразделение") {
			op.SetDepartment = true
			op.DepartmentID = row.DepartmentID
		}

		return op, "", nil
	}

	return op, "", fmt.Errorf("unsupported import action %q", row.Action)
}
