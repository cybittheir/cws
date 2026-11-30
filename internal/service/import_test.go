package service

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
)

func TestParseImportCSV(t *testing.T) {
	data := "\uFEFFФамилия;Имя;Должность;Рабочий email;Email для входа;Роль;Лишняя\r\n" +
		"Иванов;Иван;Аналитик;ivan@example.com;x@example.com;company_admin;?\r\n" +
		"'=Злой;Пётр;Аналитик;p@example.com;;;\r\n"

	file, err := ParseImportCSV(strings.NewReader(data))
	if err != nil {
		t.Fatalf("ParseImportCSV() = %v", err)
	}

	if len(file.Records) != 2 || file.Records[0].Line != 2 {
		t.Fatalf("records: %+v", file.Records)
	}
	if file.Records[1].LastName != "=Злой" {
		t.Errorf("export apostrophe must be stripped: %q", file.Records[1].LastName)
	}

	want := []string{"Email для входа", "Роль", "Лишняя"}
	if strings.Join(file.Ignored, "|") != strings.Join(want, "|") {
		t.Errorf("ignored = %v, want %v", file.Ignored, want)
	}

	comma, err := ParseImportCSV(strings.NewReader("Имя,Рабочий email\nПётр,p@example.com\n"))
	if err != nil || len(comma.Records) != 1 || comma.Records[0].WorkEmail != "p@example.com" {
		t.Fatalf("comma delimiter: %+v %v", comma, err)
	}
}

func TestParseImportCSVRejectsBadFiles(t *testing.T) {
	cases := map[string]string{
		"empty":         "",
		"no work email": "Фамилия;Имя\nИванов;Иван\n",
		"no rows":       "Фамилия;Рабочий email\n",
		"not utf8":      "\xCF\xF0;\xD0\xE0\n",
	}

	for name, data := range cases {
		_, err := ParseImportCSV(strings.NewReader(data))

		var fileErr *ImportFileError
		if !errors.As(err, &fileErr) {
			t.Errorf("%s: error = %v, want *ImportFileError", name, err)
		}
	}
}

type fakeImportStore struct {
	repository.Store

	accounts    []domain.Account
	positions   []domain.Position
	departments []domain.Department
	lookup      repository.ImportLookup
	maxNew      int
	noSite      bool
}

func (f *fakeImportStore) CompanySettings(_ context.Context, companyID int) (domain.CompanySettings, error) {
	settings := domain.DefaultCompanySettings(companyID)

	if f.maxNew > 0 {
		settings.ImportMaxNew = f.maxNew
	}

	return settings, nil
}

func (f *fakeImportStore) CompanyHosts(_ context.Context, companyID int) ([]domain.CompanyHost, error) {
	if f.noSite {
		return nil, nil
	}

	return []domain.CompanyHost{
		{Host: "cs.alpha.example", CompanyID: companyID, Kind: domain.HostKindApp},
	}, nil
}

func (f *fakeImportStore) Accounts(context.Context, int) ([]domain.Account, error) {
	return f.accounts, nil
}

func (f *fakeImportStore) Positions(context.Context, int) ([]domain.Position, error) {
	return f.positions, nil
}

func (f *fakeImportStore) Departments(context.Context, int) ([]domain.Department, error) {
	return f.departments, nil
}

func (f *fakeImportStore) ImportLookup(context.Context, int, []string) (repository.ImportLookup, error) {
	return f.lookup, nil
}

func TestBuildImportPlan(t *testing.T) {
	store := &fakeImportStore{
		accounts: []domain.Account{
			{UserID: 10, Email: "ivan@alpha.example", WorkEmail: "ivan@alpha.example", LastName: "Петров", FirstName: "Иван", Position: "Разработчик", DepartmentID: 1, InternalPhone: "205", Role: domain.RoleEmployee, Active: true},
			{UserID: 11, Email: "boss@alpha.example", WorkEmail: "b@alpha.example", Role: domain.RoleCompanyAdmin, Active: true},
			{UserID: 12, Email: "login@alpha.example", Role: domain.RoleEmployee, Active: true},
			{UserID: 13, Email: "same@alpha.example", WorkEmail: "same@alpha.example", LastName: "Сидоров", Role: domain.RoleEmployee, Active: true},
		},
		positions: []domain.Position{
			{ID: 1, Name: "Разработчик"},
			{ID: 2, Name: "Аналитик"},
		},
		departments: []domain.Department{
			{ID: 1, Path: "Дирекция → ИТ"},
			{ID: 2, Path: "Дирекция"},
		},
		lookup: repository.ImportLookup{
			UsersByLogin: map[string]int{"other@beta.example": 77},
			EmployeesByWorkEmail: map[string]repository.ImportEmployeeRef{
				"orphan@alpha.example": {EmployeeID: 9},
			},
		},
	}

	records := []ImportRecord{
		{Line: 2, LastName: "Новый", FirstName: "Сотрудник", Position: "Аналитик", Department: "Дирекция", WorkEmail: "new@alpha.example"},
		{Line: 3, WorkEmail: "ivan@alpha.example", InternalPhone: "999", Position: "разработчик", Department: "дирекция → ит"},
		{Line: 4, WorkEmail: "same@alpha.example"},
		{Line: 5, WorkEmail: "other@beta.example", Position: "Аналитик"},
		{Line: 6, LastName: "Икс", FirstName: "Игрек", Position: "Космонавт", WorkEmail: "x@alpha.example"},
		{Line: 7, LastName: "Новый", FirstName: "Дубль", Position: "Аналитик", WorkEmail: "new@alpha.example"},
		{Line: 8, WorkEmail: "orphan@alpha.example", City: "Томск"},
		{Line: 9, WorkEmail: "login@alpha.example", City: "Москва"},
		{Line: 10, WorkEmail: "b@alpha.example", City: "Омск"},
	}

	svc := NewImportService(store, nil)

	plan, err := svc.BuildPlan(context.Background(), sessionWithRole(domain.RoleHR), records)
	if err != nil {
		t.Fatalf("BuildPlan() = %v", err)
	}

	want := []ImportAction{
		ImportActionCreate,
		ImportActionUpdate,
		ImportActionSkip,
		ImportActionLink,
		ImportActionError,
		ImportActionError,
		ImportActionError,
		ImportActionUpdate,
		ImportActionError,
	}

	if len(plan.Rows) != len(want) {
		t.Fatalf("rows = %d, want %d", len(plan.Rows), len(want))
	}

	for i, action := range want {
		if plan.Rows[i].Action != action {
			t.Errorf("row %d: action = %s, want %s (%v)", i+1, plan.Rows[i].Action, action, plan.Rows[i].Errors)
		}
	}

	if plan.Creates != 1 || plan.Updates != 2 || plan.Links != 1 || plan.Skips != 1 || plan.Failures != 4 {
		t.Errorf("counters: %+v", plan)
	}

	if plan.Rows[0].DepartmentID != 2 {
		t.Errorf("created row department = %d, want 2", plan.Rows[0].DepartmentID)
	}

	if got := plan.Rows[1].Changes; len(got) != 1 || got[0].Field != "Внутренний телефон" || got[0].New != "999" {
		t.Errorf("update changes: %+v", got)
	}

	if plan.Rows[3].UserID != 77 {
		t.Errorf("link user = %d, want 77", plan.Rows[3].UserID)
	}

	if got := plan.Rows[7].Changes; len(got) != 2 || got[0].Field != "Рабочий email" {
		t.Errorf("update by login changes: %+v", got)
	}
}

func TestBuildImportPlanForbidden(t *testing.T) {
	svc := NewImportService(&fakeImportStore{}, nil)

	_, err := svc.BuildPlan(context.Background(), sessionWithRole(domain.RoleEmployee), nil)
	if !errors.Is(err, ErrAccountForbidden) {
		t.Fatalf("BuildPlan() error = %v, want ErrAccountForbidden", err)
	}
}

type fakeApplyStore struct {
	fakeImportStore

	saved        map[string][]byte
	ops          []repository.ImportOp
	appliedBatch string
	activated    []int
}

func (f *fakeApplyStore) SaveImportBatch(_ context.Context, id string, _, _ int, payload []byte, _ time.Time) error {
	if f.saved == nil {
		f.saved = make(map[string][]byte)
	}

	f.saved[id] = payload

	return nil
}

func (f *fakeApplyStore) ImportBatch(_ context.Context, id string, _, _ int) ([]byte, error) {
	payload, ok := f.saved[id]
	if !ok {
		return nil, repository.ErrImportBatchNotFound
	}

	return payload, nil
}

func (f *fakeApplyStore) ApplyImport(
	_ context.Context,
	_, _ int,
	batchID string,
	ops []repository.ImportOp,
) ([]repository.ImportApplied, error) {
	f.appliedBatch = batchID
	f.ops = ops

	applied := make([]repository.ImportApplied, 0, len(ops))

	for i, op := range ops {
		userID := op.UserID
		if op.Kind == repository.ImportOpCreate {
			userID = 500 + i
		}

		applied = append(applied, repository.ImportApplied{Line: op.Line, Kind: op.Kind, UserID: userID})
	}

	return applied, nil
}

func (f *fakeApplyStore) GetCompany(_ context.Context, id int) (domain.Company, error) {
	return domain.Company{ID: id, Name: "Альфа"}, nil
}

func (f *fakeApplyStore) ActivateInvitedAccount(_ context.Context, _, _, userID int) error {
	f.activated = append(f.activated, userID)

	return nil
}

func newApplyFixture() (*fakeApplyStore, *fakeInviteSender, *ImportService) {
	store := &fakeApplyStore{fakeImportStore: fakeImportStore{
		accounts: []domain.Account{
			{UserID: 10, Email: "ivan@alpha.example", WorkEmail: "ivan@alpha.example", LastName: "Петров", FirstName: "Иван", Position: "Разработчик", InternalPhone: "205", Role: domain.RoleEmployee, Active: true},
		},
		positions: []domain.Position{{ID: 1, Name: "Разработчик"}, {ID: 2, Name: "Аналитик"}},
		lookup: repository.ImportLookup{
			UsersByLogin: map[string]int{"other@beta.example": 77},
		},
	}}

	sender := &fakeInviteSender{}
	invitations := NewInvitationService(store, sender, StaticBaseURL("https://workspace.example"))

	return store, sender, NewImportService(store, invitations)
}

func importApplyRecords() []ImportRecord {
	return []ImportRecord{
		{Line: 2, LastName: "Новый", FirstName: "Сотрудник", Position: "Аналитик", WorkEmail: "new@alpha.example"},
		{Line: 3, WorkEmail: "ivan@alpha.example", InternalPhone: "999"},
		{Line: 4, WorkEmail: "other@beta.example", Position: "Аналитик"},
	}
}

func TestApplyImport(t *testing.T) {
	ctx := context.Background()
	store, sender, svc := newApplyFixture()
	actor := sessionWithRole(domain.RoleHR)

	plan, err := svc.BuildPlan(ctx, actor, importApplyRecords())
	if err != nil {
		t.Fatal(err)
	}

	id, err := svc.SaveBatch(ctx, actor, ImportBatch{FileName: "t.csv", Plan: plan})
	if err != nil {
		t.Fatal(err)
	}

	report, reportID, err := svc.Apply(ctx, actor, id, map[int]bool{3: true})
	if err != nil {
		t.Fatalf("Apply() = %v", err)
	}

	if store.appliedBatch != id || len(store.ops) != 2 {
		t.Fatalf("batch=%q ops=%+v", store.appliedBatch, store.ops)
	}

	create, update := store.ops[0], store.ops[1]

	if create.Kind != repository.ImportOpCreate || len(create.TokenHash) != 64 || create.WorkEmail != "new@alpha.example" {
		t.Errorf("create op: %+v", create)
	}

	if update.Kind != repository.ImportOpUpdate || update.UserID != 10 || update.InternalPhone != "999" ||
		update.WorkEmail != "" || update.SetDepartment {
		t.Errorf("update op: %+v", update)
	}

	if len(sender.sent) != 1 || sender.sent[0].Email != "new@alpha.example" {
		t.Fatalf("invitations: %+v", sender.sent)
	}

	if len(store.activated) != 1 || store.activated[0] != 500 {
		t.Errorf("activated = %v, want [500]", store.activated)
	}

	if report.Created != 1 || report.Invited != 1 || report.Updated != 1 || report.Skipped != 1 || report.Linked != 0 {
		t.Errorf("report counters: %+v", report)
	}

	loaded, err := svc.LoadReport(ctx, actor, reportID)
	if err != nil || loaded.Created != 1 {
		t.Fatalf("LoadReport() = %+v, %v", loaded, err)
	}

	if _, err = svc.LoadBatch(ctx, actor, reportID); !errors.Is(err, repository.ErrImportBatchNotFound) {
		t.Errorf("a report must not load as a plan: got %v", err)
	}
}

func TestApplyImportInviteFailureAndStalePlan(t *testing.T) {
	ctx := context.Background()
	store, sender, svc := newApplyFixture()
	sender.err = errors.New("smtp down")
	actor := sessionWithRole(domain.RoleHR)

	plan, err := svc.BuildPlan(ctx, actor, importApplyRecords())
	if err != nil {
		t.Fatal(err)
	}

	id, err := svc.SaveBatch(ctx, actor, ImportBatch{Plan: plan})
	if err != nil {
		t.Fatal(err)
	}

	store.accounts[0].InternalPhone = "999"

	report, _, err := svc.Apply(ctx, actor, id, map[int]bool{3: true, 4: true})
	if err != nil {
		t.Fatalf("Apply() = %v", err)
	}

	if report.InviteFailed != 1 || report.Invited != 0 || len(store.activated) != 0 {
		t.Errorf("failed invitation must keep the account inactive: %+v activated=%v", report, store.activated)
	}

	if report.Linked != 1 {
		t.Errorf("confirmed link must be applied: %+v", report)
	}

	var stale ImportOutcome

	for _, outcome := range report.Outcomes {
		if outcome.Line == 3 {
			stale = outcome
		}
	}

	if stale.Result != importResultSkipped || !strings.Contains(stale.Message, "изменились") {
		t.Errorf("stale update must be skipped: %+v", stale)
	}
}

func TestApplyImportNothingSelected(t *testing.T) {
	ctx := context.Background()
	store, _, svc := newApplyFixture()
	actor := sessionWithRole(domain.RoleHR)

	plan, err := svc.BuildPlan(ctx, actor, []ImportRecord{{Line: 2, WorkEmail: "ivan@alpha.example", InternalPhone: "999"}})
	if err != nil {
		t.Fatal(err)
	}

	id, err := svc.SaveBatch(ctx, actor, ImportBatch{Plan: plan})
	if err != nil {
		t.Fatal(err)
	}

	if _, _, err = svc.Apply(ctx, actor, id, nil); !errors.Is(err, ErrImportNothingSelected) {
		t.Fatalf("Apply() error = %v, want ErrImportNothingSelected", err)
	}
	if store.appliedBatch != "" {
		t.Error("nothing must be written when nothing is selected")
	}
}

func newLimitRecords() []ImportRecord {
	return []ImportRecord{
		{Line: 2, LastName: "Первый", FirstName: "Новый", Position: "Аналитик", WorkEmail: "n1@alpha.example"},
		{Line: 3, LastName: "Второй", FirstName: "Новый", Position: "Аналитик", WorkEmail: "n2@alpha.example"},
		{Line: 4, LastName: "Третий", FirstName: "Новый", Position: "Аналитик", WorkEmail: "n3@alpha.example"},
	}
}

func TestBuildImportPlanNewLimit(t *testing.T) {
	store := &fakeImportStore{
		positions: []domain.Position{{ID: 2, Name: "Аналитик"}},
		maxNew:    2,
	}

	plan, err := NewImportService(store, nil).BuildPlan(
		context.Background(), sessionWithRole(domain.RoleHR), newLimitRecords(),
	)
	if err != nil {
		t.Fatalf("BuildPlan() = %v", err)
	}

	want := []ImportAction{ImportActionCreate, ImportActionCreate, ImportActionDeferred}
	for i, action := range want {
		if plan.Rows[i].Action != action {
			t.Errorf("row %d: action = %s, want %s (%v)", i+1, plan.Rows[i].Action, action, plan.Rows[i].Errors)
		}
	}

	if plan.Creates != 2 || plan.Deferred != 1 || plan.MaxNew != 2 || plan.NewTotal() != 3 || plan.Failures != 0 {
		t.Errorf("counters: %+v", plan)
	}

	if !strings.Contains(plan.Rows[2].Note, "лимит") {
		t.Errorf("deferred note = %q", plan.Rows[2].Note)
	}
}

func TestBuildImportPlanNoSite(t *testing.T) {
	ctx := context.Background()
	actor := sessionWithRole(domain.RoleHR)
	positions := []domain.Position{{ID: 2, Name: "Аналитик"}}

	noSite := NewImportService(&fakeImportStore{positions: positions, noSite: true}, nil)

	plan, err := noSite.BuildPlan(ctx, actor, newLimitRecords()[:1])
	if err != nil || !plan.NoSite {
		t.Fatalf("new employee without a site address must warn: %+v, %v", plan, err)
	}

	plan, err = noSite.BuildPlan(ctx, actor, nil)
	if err != nil || plan.NoSite {
		t.Fatalf("no new employees means no warning: %+v, %v", plan, err)
	}

	withSite := NewImportService(&fakeImportStore{positions: positions}, nil)

	plan, err = withSite.BuildPlan(ctx, actor, newLimitRecords()[:1])
	if err != nil || plan.NoSite {
		t.Fatalf("site address is set, no warning expected: %+v, %v", plan, err)
	}
}

func TestApplyImportRespectsLimitLoweredAfterPreview(t *testing.T) {
	ctx := context.Background()
	store, sender, svc := newApplyFixture()
	actor := sessionWithRole(domain.RoleHR)

	plan, err := svc.BuildPlan(ctx, actor, newLimitRecords()[:2])
	if err != nil {
		t.Fatal(err)
	}

	if plan.Creates != 2 || plan.Deferred != 0 {
		t.Fatalf("both rows must be creates at the default limit: %+v", plan)
	}

	id, err := svc.SaveBatch(ctx, actor, ImportBatch{Plan: plan})
	if err != nil {
		t.Fatal(err)
	}

	store.maxNew = 1

	report, _, err := svc.Apply(ctx, actor, id, nil)
	if err != nil {
		t.Fatalf("Apply() = %v", err)
	}

	if len(store.ops) != 1 || store.ops[0].WorkEmail != "n1@alpha.example" {
		t.Fatalf("only the first new employee must be created: %+v", store.ops)
	}

	if len(sender.sent) != 1 || report.Created != 1 || report.Skipped != 1 {
		t.Errorf("report: %+v invitations=%d", report, len(sender.sent))
	}

	var second ImportOutcome

	for _, outcome := range report.Outcomes {
		if outcome.Line == 3 {
			second = outcome
		}
	}

	if second.Result != importResultSkipped || !strings.Contains(second.Message, "лимит") {
		t.Errorf("second row must be skipped by the limit: %+v", second)
	}
}
