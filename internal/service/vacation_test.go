package service

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"corporate-workspace/internal/domain"
	"corporate-workspace/internal/repository"
	"corporate-workspace/internal/repository/sqlite"
)

func newVacationTestService(t *testing.T) (*VacationService, *sqlite.Store) {
	t.Helper()

	store, err := sqlite.Open(filepath.Join(t.TempDir(), "vacations-test.db"), true)
	if err != nil {
		t.Fatalf("sqlite.Open() = %v, want nil", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	return NewVacationService(store), store
}

func vacationTestDay(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.UTC)
}

func TestVacationServiceCreateRespectsPlanningWindow(t *testing.T) {
	svc, _ := newVacationTestService(t)
	ctx := context.Background()

	input := domain.VacationPeriodInput{
		PlannedStart: "2027-06-01",
		PlannedEnd:   "2027-06-14",
	}

	_, err := svc.CreatePlanned(ctx, 2, 1, 2, input, vacationTestDay(2026, time.October, 31))
	if !errors.Is(err, ErrVacationWindowClosed) {
		t.Errorf("create before window = %v, want ErrVacationWindowClosed", err)
	}

	period, err := svc.CreatePlanned(ctx, 2, 1, 2, input, vacationTestDay(2026, time.November, 1))
	if err != nil {
		t.Fatalf("create at window opening = %v, want nil", err)
	}
	if period.Status != domain.VacationStatusPlanning {
		t.Errorf("status = %q, want planning", period.Status)
	}

	_, err = svc.CreatePlanned(ctx, 2, 1, 2, domain.VacationPeriodInput{
		PlannedStart: "2026-12-01",
		PlannedEnd:   "2026-12-05",
	}, vacationTestDay(2027, time.January, 10))
	if !errors.Is(err, ErrVacationWindowClosed) {
		t.Errorf("create past date after deadline = %v, want ErrVacationWindowClosed", err)
	}

	late, err := svc.CreatePlanned(ctx, 2, 1, 2, domain.VacationPeriodInput{
		PlannedStart: "2027-07-01",
		PlannedEnd:   "2027-07-05",
	}, vacationTestDay(2027, time.January, 10))
	if err != nil {
		t.Fatalf("create future date after deadline = %v, want nil", err)
	}
	if late.Status != domain.VacationStatusPlanning {
		t.Errorf("late request status = %q, want planning", late.Status)
	}
}

func TestVacationServiceUpdateBlockedAfterFix(t *testing.T) {
	svc, store := newVacationTestService(t)
	ctx := context.Background()

	period, err := svc.CreatePlanned(ctx, 2, 1, 2, domain.VacationPeriodInput{
		PlannedStart: "2027-06-01",
		PlannedEnd:   "2027-06-14",
	}, vacationTestDay(2026, time.November, 10))
	if err != nil {
		t.Fatalf("CreatePlanned() = %v, want nil", err)
	}

	if _, err = store.FixVacationPeriods(ctx, 1, 1, []int{period.ID}); err != nil {
		t.Fatalf("FixVacationPeriods() = %v, want nil", err)
	}

	_, err = svc.UpdatePlanned(ctx, 2, 1, 2, period.ID, domain.VacationPeriodInput{
		PlannedStart: "2027-06-02",
		PlannedEnd:   "2027-06-15",
	}, vacationTestDay(2026, time.November, 12))
	if !errors.Is(err, ErrVacationWindowClosed) {
		t.Errorf("update fixed period = %v, want ErrVacationWindowClosed", err)
	}

	err = svc.DeletePlanned(ctx, 2, 1, 2, period.ID, vacationTestDay(2026, time.November, 12))
	if !errors.Is(err, ErrVacationWindowClosed) {
		t.Errorf("delete fixed period = %v, want ErrVacationWindowClosed", err)
	}
}

func TestVacationServiceRequestChangeLimit(t *testing.T) {
	svc, store := newVacationTestService(t)
	ctx := context.Background()

	period, err := svc.CreatePlanned(ctx, 2, 1, 2, domain.VacationPeriodInput{
		PlannedStart: "2027-06-01",
		PlannedEnd:   "2027-06-14",
	}, vacationTestDay(2026, time.November, 10))
	if err != nil {
		t.Fatalf("CreatePlanned() = %v, want nil", err)
	}
	if _, err = store.FixVacationPeriods(ctx, 1, 1, []int{period.ID}); err != nil {
		t.Fatalf("FixVacationPeriods() = %v, want nil", err)
	}

	err = svc.RequestChange(ctx, 2, 1, 2, period.ID, domain.VacationChangeInput{
		ActualStart: "2027-05-24",
		ActualEnd:   "2027-06-14",
	})
	if !errors.Is(err, ErrVacationShiftTooLarge) {
		t.Errorf("eight day shift = %v, want ErrVacationShiftTooLarge", err)
	}

	err = svc.RequestChange(ctx, 2, 1, 2, period.ID, domain.VacationChangeInput{
		ActualStart: "2027-05-25",
		ActualEnd:   "2027-06-14",
	})
	if err != nil {
		t.Fatalf("seven day shift = %v, want nil", err)
	}

	current, err := store.VacationPeriod(ctx, 1, period.ID)
	if err != nil {
		t.Fatalf("VacationPeriod() = %v, want nil", err)
	}
	if current.Status != domain.VacationStatusChangeRequested {
		t.Errorf("status = %q, want change_requested", current.Status)
	}
}

func TestVacationServiceConfirmWindow(t *testing.T) {
	svc, store := newVacationTestService(t)
	ctx := context.Background()

	period, err := svc.CreatePlanned(ctx, 2, 1, 2, domain.VacationPeriodInput{
		PlannedStart: "2027-06-01",
		PlannedEnd:   "2027-06-14",
	}, vacationTestDay(2026, time.November, 10))
	if err != nil {
		t.Fatalf("CreatePlanned() = %v, want nil", err)
	}
	if _, err = store.FixVacationPeriods(ctx, 1, 1, []int{period.ID}); err != nil {
		t.Fatalf("FixVacationPeriods() = %v, want nil", err)
	}

	err = svc.Confirm(ctx, 2, 1, 2, period.ID, vacationTestDay(2027, time.May, 20))
	if !errors.Is(err, ErrVacationConfirmWindow) {
		t.Errorf("early confirm = %v, want ErrVacationConfirmWindow", err)
	}

	err = svc.Confirm(ctx, 2, 1, 2, period.ID, vacationTestDay(2027, time.May, 26))
	if err != nil {
		t.Fatalf("confirm inside window = %v, want nil", err)
	}

	confirmed, err := store.VacationPeriod(ctx, 1, period.ID)
	if err != nil {
		t.Fatalf("VacationPeriod() = %v, want nil", err)
	}
	if !confirmed.Confirmed() {
		t.Error("period is not confirmed")
	}
	if confirmed.ActualStart != "2027-06-01" || confirmed.ActualEnd != "2027-06-14" {
		t.Errorf("actual dates = %s – %s, want planned dates", confirmed.ActualStart, confirmed.ActualEnd)
	}
}

func TestBuildVacationManagementView(t *testing.T) {
	_, store := newVacationTestService(t)
	ctx := context.Background()

	employees, err := store.VacationEmployees(ctx, 1)
	if err != nil {
		t.Fatalf("VacationEmployees() = %v, want nil", err)
	}

	plan, err := store.CreateVacationPeriod(ctx, 2, 1, 2, domain.VacationPeriodInput{
		PlannedStart: "2027-06-01",
		PlannedEnd:   "2027-06-14",
	})
	if err != nil {
		t.Fatalf("CreateVacationPeriod() = %v, want nil", err)
	}
	if _, err = store.FixVacationPeriods(ctx, 1, 1, []int{plan.ID}); err != nil {
		t.Fatalf("FixVacationPeriods() = %v, want nil", err)
	}
	if _, err = store.CreateVacationPeriod(ctx, 2, 1, 1, domain.VacationPeriodInput{
		PlannedStart: "2027-07-01",
		PlannedEnd:   "2027-07-10",
	}); err != nil {
		t.Fatalf("CreateVacationPeriod(admin) = %v, want nil", err)
	}

	periods, err := store.VacationPeriods(ctx, 1, 2027, 0)
	if err != nil {
		t.Fatalf("VacationPeriods() = %v, want nil", err)
	}

	view := BuildVacationManagementView(
		2027, domain.DefaultVacationSettings(1),
		vacationTestDay(2026, time.November, 10),
		employees, periods,
	)

	if len(view.Employees) != len(employees) {
		t.Errorf("employees = %d, want %d", len(view.Employees), len(employees))
	}
	if len(view.WithoutPlan) != len(employees)-2 {
		t.Errorf("WithoutPlan = %d, want %d", len(view.WithoutPlan), len(employees)-2)
	}
	if len(view.Unfixed) != 1 {
		t.Errorf("Unfixed = %d, want 1 (the admin plan)", len(view.Unfixed))
	}
	if !view.PlanningOpen {
		t.Error("planning must be open on 10 November")
	}
}

func TestBuildVacationTimelineMarksOverlaps(t *testing.T) {
	employees := []domain.VacationEmployee{
		{EmployeeID: 1, LastName: "Иванов"},
		{EmployeeID: 2, LastName: "Петров"},
	}
	periods := []domain.VacationPeriod{
		{
			ID: 1, EmployeeID: 1, Status: domain.VacationStatusApproved,
			PlannedStart: "2027-06-01", PlannedEnd: "2027-06-10", LastName: "Иванов",
		},
		{
			ID: 2, EmployeeID: 2, Status: domain.VacationStatusPlanning,
			PlannedStart: "2027-06-05", PlannedEnd: "2027-06-15", LastName: "Петров",
		},
		{
			ID: 3, EmployeeID: 1, Status: domain.VacationStatusApproved,
			PlannedStart: "2027-12-30", PlannedEnd: "2028-01-05", LastName: "Иванов",
		},
		{
			ID: 4, EmployeeID: 2, Status: domain.VacationStatusCancelled,
			PlannedStart: "2027-06-01", PlannedEnd: "2027-06-10", LastName: "Петров",
		},
	}

	timeline := BuildVacationTimeline(2027, employees, periods)

	if len(timeline.Rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(timeline.Rows))
	}
	if len(timeline.Rows[0].Bars) != 2 {
		t.Fatalf("first row bars = %d, want 2", len(timeline.Rows[0].Bars))
	}

	overlaps := 0
	for _, row := range timeline.Rows {
		for _, bar := range row.Bars {
			if bar.Overlap {
				overlaps++
			}
			if bar.Left < 0 || bar.Left > 100 || bar.Width <= 0 || bar.Left+bar.Width > 101 {
				t.Errorf("bar geometry out of range: %+v", bar)
			}
		}
	}
	if overlaps != 2 {
		t.Errorf("overlapping bars = %d, want 2 (June periods of both employees)", overlaps)
	}

	var januaryBar domain.VacationTimelineBar
	for _, bar := range timeline.Rows[0].Bars {
		if bar.PeriodID == 3 {
			januaryBar = bar
		}
	}
	if januaryBar.Left+januaryBar.Width > 101 {
		t.Error("a bar crossing the year boundary must be clipped to the year")
	}
}

func TestParseVacationImportCSV(t *testing.T) {
	data := []byte("Email;Дата начала;Дата окончания;Комментарий\n" +
		"ivan@alpha.example;01.06.2027;14.06.2027;Основной\n" +
		"m.sokolova@alpha.example;2027-08-03;2027-08-16;\n")

	rows, err := ParseVacationImportFile("vacations.csv", data)
	if err != nil {
		t.Fatalf("ParseVacationImportFile() = %v, want nil", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}
	if rows[0].Email != "ivan@alpha.example" || rows[0].Start != "2027-06-01" ||
		rows[0].Comment != "Основной" {
		t.Errorf("first row = %+v", rows[0])
	}
	if rows[1].Start != "2027-08-03" || rows[1].End != "2027-08-16" {
		t.Errorf("second row = %+v", rows[1])
	}
}

func TestParseVacationImportRejectsMissingColumns(t *testing.T) {
	_, err := ParseVacationImportFile("bad.csv", []byte("Email;Комментарий\nivan@alpha.example;x\n"))
	if err == nil {
		t.Fatal("missing date columns must be rejected")
	}
}

func buildTestXLSX(t *testing.T, rows [][]string) []byte {
	t.Helper()

	shared := []string{
		"Email", "Дата начала", "Дата окончания",
		"ivan@alpha.example", "2027-06-01", "2027-06-14",
	}

	var sheet strings.Builder
	sheet.WriteString(`<?xml version="1.0" encoding="UTF-8"?><worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetData>`)

	for rowIndex, row := range rows {
		sheet.WriteString(`<row r="` + strconv.Itoa(rowIndex+1) + `">`)
		for columnIndex, value := range row {
			reference := string(rune('A'+columnIndex)) + strconv.Itoa(rowIndex+1)
			sheet.WriteString(`<c r="` + reference + `" t="s"><v>` + value + `</v></c>`)
		}
		sheet.WriteString(`</row>`)
	}
	sheet.WriteString(`</sheetData></worksheet>`)

	var sharedXML strings.Builder
	sharedXML.WriteString(`<?xml version="1.0" encoding="UTF-8"?><sst xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">`)
	for _, value := range shared {
		sharedXML.WriteString(`<si><t>` + value + `</t></si>`)
	}
	sharedXML.WriteString(`</sst>`)

	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)

	worksheet, err := archive.Create("xl/worksheets/sheet1.xml")
	if err != nil {
		t.Fatalf("zip create worksheet = %v", err)
	}
	if _, err = worksheet.Write([]byte(sheet.String())); err != nil {
		t.Fatalf("write worksheet = %v", err)
	}

	stringsFile, err := archive.Create("xl/sharedStrings.xml")
	if err != nil {
		t.Fatalf("zip create shared strings = %v", err)
	}
	if _, err = stringsFile.Write([]byte(sharedXML.String())); err != nil {
		t.Fatalf("write shared strings = %v", err)
	}

	if err = archive.Close(); err != nil {
		t.Fatalf("zip close = %v", err)
	}

	return buffer.Bytes()
}

func TestParseVacationImportXLSX(t *testing.T) {
	// Shared string indexes: header 0,1,2; data 3,4,5.
	data := buildTestXLSX(t, [][]string{
		{"0", "1", "2"},
		{"3", "4", "5"},
	})

	rows, err := ParseVacationImportFile("vacations.xlsx", data)
	if err != nil {
		t.Fatalf("ParseVacationImportFile(xlsx) = %v, want nil", err)
	}
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	if rows[0].Email != "ivan@alpha.example" ||
		rows[0].Start != "2027-06-01" ||
		rows[0].End != "2027-06-14" {
		t.Errorf("row = %+v", rows[0])
	}
}

func TestParseVacationImportLegacyCSV(t *testing.T) {
	data := []byte("№ Отдела;Сотрудник;Раб. дн.;Клнд. дн.;Клнд. дн.(ТК РФ);Даты (с - по)\n" +
		"13;Петров Иван;=10+10;=14+14;=14+14;05/04/2027 - 18/04/2027;11/10/2027 - 24/10/2027\n")

	rows, err := ParseVacationImportFile("old-vacations.csv", data)
	if err != nil {
		t.Fatalf("ParseVacationImportFile(legacy) = %v, want nil", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}

	first := rows[0]
	if first.EmployeeName != "Петров Иван" || first.DepartmentNo != 13 ||
		first.Start != "2027-04-05" || first.End != "2027-04-18" {
		t.Errorf("first row = %+v", first)
	}

	second := rows[1]
	if second.EmployeeName != "Петров Иван" || second.DepartmentNo != 13 ||
		second.Start != "2027-10-11" || second.End != "2027-10-24" {
		t.Errorf("second row = %+v", second)
	}
}

func TestParseVacationImportLegacyMultilineDates(t *testing.T) {
	data := []byte("№ Отдела;Сотрудник;Раб. дн.;Клнд. дн.;Клнд. дн.(ТК РФ);Даты (с - по)\n" +
		"13;Петров Иван;=10+10;=14+14;=14+14;\"05/04/2027 - 18/04/2027\n" +
		"11/10/2027 - 24/10/2027\"\n")

	rows, err := ParseVacationImportFile("old-vacations.csv", data)
	if err != nil {
		t.Fatalf("ParseVacationImportFile(legacy multiline) = %v, want nil", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2", len(rows))
	}
	if rows[1].Start != "2027-10-11" || rows[1].End != "2027-10-24" {
		t.Errorf("second row = %+v", rows[1])
	}
}

func TestVacationServiceImportByLegacyName(t *testing.T) {
	svc, store := newVacationTestService(t)
	ctx := context.Background()

	report, err := svc.ImportPlanned(ctx, 1, 1, "old-vacations.csv", []ImportVacationRow{
		{Line: 2, EmployeeName: "Петров Иван", DepartmentNo: 13, Start: "2027-04-05", End: "2027-04-18"},
		{Line: 2, EmployeeName: "Петров Иван", DepartmentNo: 13, Start: "2027-10-11", End: "2027-10-24"},
		{Line: 3, EmployeeName: "Неизвестный Сотрудник", DepartmentNo: 13, Start: "2027-05-01", End: "2027-05-10"},
	})
	if err != nil {
		t.Fatalf("ImportPlanned() = %v, want nil", err)
	}
	if report.Created != 2 || report.Failed != 1 {
		t.Errorf("report = %+v, want 2 created and 1 failed", report)
	}

	periods, err := store.VacationPeriods(ctx, 1, 2027, 2)
	if err != nil {
		t.Fatalf("VacationPeriods() = %v, want nil", err)
	}
	if len(periods) != 2 {
		t.Fatalf("stored periods = %d, want 2", len(periods))
	}
	if periods[0].FullName() != "Петров Иван Алексеевич" {
		t.Errorf("employee = %q, want resolved full name", periods[0].FullName())
	}
}

func TestVacationServiceImportPlanned(t *testing.T) {
	svc, store := newVacationTestService(t)
	ctx := context.Background()

	report, err := svc.ImportPlanned(ctx, 1, 1, "vacations.csv", []ImportVacationRow{
		{Line: 2, Email: "ivan@alpha.example", Start: "2027-06-01", End: "2027-06-14"},
		{Line: 3, Email: "m.sokolova@alpha.example", Start: "2027-06-05", End: "2027-06-16"},
		{Line: 4, Email: "unknown@alpha.example", Start: "2027-07-01", End: "2027-07-10"},
		{Line: 5, Email: "ivan@alpha.example", Start: "2027-06-10", End: "2027-06-20"},
		{Line: 6, Email: "ivan@alpha.example", Start: "2027-08-01", End: "2027-08-05"},
	})
	if err != nil {
		t.Fatalf("ImportPlanned() = %v, want nil", err)
	}

	if report.Created != 3 {
		t.Errorf("Created = %d, want 3", report.Created)
	}
	if report.Skipped != 1 {
		t.Errorf("Skipped = %d, want 1 (overlapping period)", report.Skipped)
	}
	if report.Failed != 1 {
		t.Errorf("Failed = %d, want 1 (unknown employee)", report.Failed)
	}

	periods, err := store.VacationPeriods(ctx, 1, 2027, 0)
	if err != nil {
		t.Fatalf("VacationPeriods() = %v, want nil", err)
	}
	if len(periods) != 3 {
		t.Errorf("stored periods = %d, want 3", len(periods))
	}
}

func TestBuildVacationExportOnlyApproved(t *testing.T) {
	periods := []domain.VacationPeriod{
		{
			ID: 1, Status: domain.VacationStatusApproved, LastName: "Иванов",
			PlannedStart: "2027-06-01", PlannedEnd: "2027-06-14",
			ActualStart: "2027-06-01", ActualEnd: "2027-06-14",
			Email: "ivan@alpha.example", DepartmentName: "ИТ",
			ConfirmedAt: "2027-05-26",
		},
		{
			ID: 2, Status: domain.VacationStatusPlanning, LastName: "Петров",
			PlannedStart: "2027-07-01", PlannedEnd: "2027-07-10",
		},
	}

	rows := BuildVacationExport(periods)
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want 1", len(rows))
	}
	if rows[0].Email != "ivan@alpha.example" || rows[0].Status == "" {
		t.Errorf("row = %+v", rows[0])
	}
}

func TestVacationServiceSettingsDefaultAndSaved(t *testing.T) {
	svc, store := newVacationTestService(t)
	ctx := context.Background()

	settings, err := svc.Settings(ctx, 1)
	if err != nil {
		t.Fatalf("Settings() = %v, want nil", err)
	}
	if settings.MaxShiftDays != domain.VacationMaxShiftDays {
		t.Errorf("MaxShiftDays = %d, want default", settings.MaxShiftDays)
	}

	settings.MaxShiftDays = 3
	if err = store.SaveVacationSettings(ctx, 1, settings); err != nil {
		t.Fatalf("SaveVacationSettings() = %v, want nil", err)
	}

	saved, err := svc.Settings(ctx, 1)
	if err != nil {
		t.Fatalf("Settings() after save = %v, want nil", err)
	}
	if saved.MaxShiftDays != 3 {
		t.Errorf("MaxShiftDays = %d, want 3", saved.MaxShiftDays)
	}
}

func TestVacationServiceConfirmIgnoresRepositoryTransition(t *testing.T) {
	svc, _ := newVacationTestService(t)
	ctx := context.Background()

	period, err := svc.CreatePlanned(ctx, 2, 1, 2, domain.VacationPeriodInput{
		PlannedStart: "2027-06-01",
		PlannedEnd:   "2027-06-14",
	}, vacationTestDay(2026, time.November, 10))
	if err != nil {
		t.Fatalf("CreatePlanned() = %v, want nil", err)
	}

	err = svc.Confirm(ctx, 2, 1, 2, period.ID, vacationTestDay(2027, time.May, 26))
	if !errors.Is(err, repository.ErrVacationTransition) {
		t.Errorf("confirm planned = %v, want ErrVacationTransition", err)
	}
}
