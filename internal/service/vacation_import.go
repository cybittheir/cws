package service

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"corporate-workspace/internal/domain"
)

const MaxVacationImportRows = 5000

// ParseVacationImportFile reads a CSV or XLSX file with planned vacations.
// Required columns are employee email, start date and end date. The comment
// column is optional.
func ParseVacationImportFile(fileName string, data []byte) ([]ImportVacationRow, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, importFileError("файл пуст")
	}

	ext := strings.ToLower(path.Ext(fileName))

	switch ext {
	case ".xlsx":
		matrix, err := parseVacationXLSX(data)
		if err != nil {
			return nil, err
		}

		return vacationRowsFromMatrix(matrix)
	case ".csv", "":
		// A ZIP payload without the expected extension is still XLSX: this
		// happens when a file is uploaded from a phone or a download link.
		if len(data) > 2 && data[0] == 'P' && data[1] == 'K' {
			matrix, err := parseVacationXLSX(data)
			if err != nil {
				return nil, err
			}

			return vacationRowsFromMatrix(matrix)
		}

		matrix, err := parseVacationCSV(data)
		if err != nil {
			return nil, err
		}

		return vacationRowsFromMatrix(matrix)
	default:
		return nil, importFileError("поддерживаются только файлы CSV и XLSX")
	}
}

func parseVacationCSV(data []byte) ([][]string, error) {
	data = bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))

	if !utf8.Valid(data) {
		return nil, importFileError("файл должен быть в кодировке UTF-8 (в Excel: «CSV UTF-8»)")
	}

	reader := csv.NewReader(bytes.NewReader(data))
	reader.Comma = detectImportDelimiter(data)
	reader.FieldsPerRecord = -1

	var matrix [][]string

	for {
		row, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, importFileError("ошибка разбора CSV: %v", err)
		}

		matrix = append(matrix, row)
	}

	return matrix, nil
}

var vacationImportHeaders = map[string]string{
	"email":          "email",
	"e-mail":         "email",
	"рабочий email":  "email",
	"рабочая почта":  "email",
	"почта":          "email",
	"логин":          "email",
	"work email":     "email",
	"начало":         "start",
	"дата начала":    "start",
	"дата с":         "start",
	"с":              "start",
	"start":          "start",
	"start date":     "start",
	"date_start":     "start",
	"окончание":      "end",
	"дата окончания": "end",
	"дата по":        "end",
	"по":             "end",
	"end":            "end",
	"end date":       "end",
	"date_end":       "end",
	"комментарий":    "comment",
	"примечание":     "comment",
	"comment":        "comment",
	"note":           "comment",
}

func vacationRowsFromMatrix(matrix [][]string) ([]ImportVacationRow, error) {
	if len(matrix) == 0 {
		return nil, importFileError("в файле нет строк с данными")
	}

	if columns, headerRow, ok := detectLegacyVacationHeader(matrix); ok {
		return vacationRowsFromLegacyMatrix(matrix, columns, headerRow)
	}

	headerRow := -1
	columns := make(map[string]int)

	for index, row := range matrix {
		if vacationRowEmpty(row) {
			continue
		}

		candidate := make(map[string]int)
		for i, cell := range row {
			key := normalizeVacationHeader(cell)
			if field, ok := vacationImportHeaders[key]; ok {
				if _, duplicate := candidate[field]; duplicate {
					return nil, importFileError("колонка «%s» повторяется", cell)
				}

				candidate[field] = i
			}
		}

		if len(candidate) == 0 {
			break
		}

		headerRow = index
		columns = candidate
		break
	}

	if headerRow == -1 {
		// No recognizable header: email, start, end, comment.
		columns = map[string]int{"email": 0, "start": 1, "end": 2, "comment": 3}
	}

	if _, ok := columns["email"]; !ok {
		return nil, importFileError("нет обязательной колонки «Email»")
	}
	if _, ok := columns["start"]; !ok {
		return nil, importFileError("нет обязательной колонки «Дата начала»")
	}
	if _, ok := columns["end"]; !ok {
		return nil, importFileError("нет обязательной колонки «Дата окончания»")
	}

	var rows []ImportVacationRow

	for index := headerRow + 1; index < len(matrix); index++ {
		row := matrix[index]
		if vacationRowEmpty(row) {
			continue
		}

		if len(rows) >= MaxVacationImportRows {
			return nil, importFileError("в файле больше %d строк", MaxVacationImportRows)
		}

		get := func(field string) string {
			position, ok := columns[field]
			if !ok || position >= len(row) {
				return ""
			}

			return cleanImportCell(row[position])
		}

		rows = append(rows, ImportVacationRow{
			Line:    index + 1,
			Email:   get("email"),
			Start:   normalizeVacationDate(get("start")),
			End:     normalizeVacationDate(get("end")),
			Comment: get("comment"),
		})
	}

	if len(rows) == 0 {
		return nil, importFileError("в файле нет строк с данными")
	}

	return rows, nil
}

func normalizeVacationHeader(value string) string {
	return strings.ToLower(strings.Join(strings.Fields(value), " "))
}

// legacyVacationColumns are the positions of the columns in the CSV export of
// the previous portal version.
type legacyVacationColumns struct {
	Department int
	Employee   int
	Dates      int
}

// detectLegacyVacationHeader recognizes the "№ Отдела;Сотрудник;...;Даты"
// layout used by the old site export. The columns with day counts are ignored,
// because the periods are defined by the date ranges.
func detectLegacyVacationHeader(
	matrix [][]string,
) (legacyVacationColumns, int, bool) {
	for index, row := range matrix {
		if vacationRowEmpty(row) {
			continue
		}

		candidate := legacyVacationColumns{Department: -1, Employee: -1, Dates: -1}

		for i, cell := range row {
			key := normalizeVacationHeader(cell)

			switch {
			case candidate.Department < 0 && strings.Contains(key, "отдел"):
				candidate.Department = i
			case candidate.Employee < 0 && strings.Contains(key, "сотрудник"):
				candidate.Employee = i
			case candidate.Dates < 0 && strings.HasPrefix(key, "даты"):
				candidate.Dates = i
			}
		}

		if candidate.Employee >= 0 && candidate.Dates >= 0 {
			return candidate, index, true
		}
	}

	return legacyVacationColumns{}, -1, false
}

var (
	legacyVacationDatePattern       = regexp.MustCompile(`(\d{1,2})[./](\d{1,2})[./](\d{4})`)
	legacyVacationDepartmentPattern = regexp.MustCompile(`\d+`)
)

func vacationRowsFromLegacyMatrix(
	matrix [][]string,
	columns legacyVacationColumns,
	headerRow int,
) ([]ImportVacationRow, error) {
	var rows []ImportVacationRow

	for index := headerRow + 1; index < len(matrix); index++ {
		row := matrix[index]
		if vacationRowEmpty(row) {
			continue
		}

		get := func(position int) string {
			if position < 0 || position >= len(row) {
				return ""
			}

			return strings.TrimSpace(row[position])
		}

		name := cleanImportCell(get(columns.Employee))
		lowerName := strings.ToLower(name)
		if name == "" || lowerName == "сотрудник" || strings.HasPrefix(lowerName, "сотрудник ") {
			continue
		}

		departmentNo := 0
		if digits := legacyVacationDepartmentPattern.FindString(get(columns.Department)); digits != "" {
			departmentNo, _ = strconv.Atoi(digits)
		}

		var dateParts []string
		for i := columns.Dates; i < len(row); i++ {
			if value := strings.TrimSpace(row[i]); value != "" {
				dateParts = append(dateParts, value)
			}
		}

		dates := legacyVacationDates(strings.Join(dateParts, "\n"))

		appendRow := func(start, end string) error {
			if len(rows) >= MaxVacationImportRows {
				return importFileError("в файле больше %d строк", MaxVacationImportRows)
			}

			rows = append(rows, ImportVacationRow{
				Line:         index + 1,
				EmployeeName: name,
				DepartmentNo: departmentNo,
				Start:        start,
				End:          end,
			})

			return nil
		}

		if len(dates) == 0 {
			if len(dateParts) > 0 {
				// Keep one row so the report points at the malformed cell.
				if err := appendRow(strings.Join(dateParts, " "), ""); err != nil {
					return nil, err
				}
			}

			continue
		}

		for i := 0; i+1 < len(dates); i += 2 {
			if err := appendRow(dates[i], dates[i+1]); err != nil {
				return nil, err
			}
		}

		if len(dates)%2 != 0 {
			if err := appendRow(dates[len(dates)-1], ""); err != nil {
				return nil, err
			}
		}
	}

	if len(rows) == 0 {
		return nil, importFileError("в файле нет строк с данными")
	}

	return rows, nil
}

// legacyVacationDates extracts date pairs from a cell that may contain one or
// more "DD/MM/YYYY - DD/MM/YYYY" ranges separated by spaces, dashes or line
// breaks. Only the dates themselves are used, so the surrounding punctuation
// of the old export does not matter.
func legacyVacationDates(value string) []string {
	matches := legacyVacationDatePattern.FindAllStringSubmatch(value, -1)
	dates := make([]string, 0, len(matches))

	for _, match := range matches {
		day, errDay := strconv.Atoi(match[1])
		month, errMonth := strconv.Atoi(match[2])
		year, errYear := strconv.Atoi(match[3])
		if errDay != nil || errMonth != nil || errYear != nil {
			continue
		}

		date := time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
		if date.Year() != year || int(date.Month()) != month || date.Day() != day {
			continue
		}

		dates = append(dates, date.Format("2006-01-02"))
	}

	return dates
}

func normalizeVacationImportName(value string) string {
	value = strings.ToLower(strings.TrimSpace(value))
	value = strings.ReplaceAll(value, "ё", "е")
	value = strings.NewReplacer(".", " ", ",", " ").Replace(value)

	return strings.Join(strings.Fields(value), " ")
}

func vacationImportNameKey(parts ...string) string {
	nonEmpty := make([]string, 0, len(parts))

	for _, part := range parts {
		if part = strings.TrimSpace(part); part != "" {
			nonEmpty = append(nonEmpty, part)
		}
	}

	return strings.Join(nonEmpty, " ")
}

func vacationEmployeeNameKeys(employee domain.VacationEmployee) []string {
	last := normalizeVacationImportName(employee.LastName)
	first := normalizeVacationImportName(employee.FirstName)
	middle := normalizeVacationImportName(employee.MiddleName)

	keys := make(map[string]bool)
	add := func(parts ...string) {
		if key := vacationImportNameKey(parts...); key != "" {
			keys[key] = true
		}
	}

	add(last, first, middle)
	add(first, last, middle)

	if last != "" && first != "" {
		add(last, first)
		add(first, last)
	}

	result := make([]string, 0, len(keys))
	for key := range keys {
		result = append(result, key)
	}

	return result
}

func vacationEmployeeNameIndex(
	employees []domain.VacationEmployee,
) map[string][]domain.VacationEmployee {
	index := make(map[string][]domain.VacationEmployee)

	for _, employee := range employees {
		for _, key := range vacationEmployeeNameKeys(employee) {
			duplicate := false

			for _, existing := range index[key] {
				if existing.EmployeeID == employee.EmployeeID {
					duplicate = true
					break
				}
			}

			if !duplicate {
				index[key] = append(index[key], employee)
			}
		}
	}

	return index
}

// matchVacationEmployeeByName resolves the "Фамилия Имя" value from the old
// export. The department number is used only to disambiguate equal names,
// because the old numbering is not guaranteed to match the current database.
func matchVacationEmployeeByName(
	index map[string][]domain.VacationEmployee,
	name string,
	departmentNo int,
) (domain.VacationEmployee, bool, bool) {
	normalized := normalizeVacationImportName(name)
	if normalized == "" {
		return domain.VacationEmployee{}, false, false
	}

	tokens := strings.Fields(normalized)
	candidates := make(map[int]domain.VacationEmployee)

	addCandidates := func(key string) {
		for _, employee := range index[key] {
			candidates[employee.EmployeeID] = employee
		}
	}

	addCandidates(normalized)

	if len(tokens) >= 3 {
		addCandidates(vacationImportNameKey(tokens[0], tokens[1]))
		addCandidates(vacationImportNameKey(tokens[1], tokens[0]))
		addCandidates(vacationImportNameKey(tokens[1], tokens[0], tokens[2]))
	} else if len(tokens) == 2 {
		addCandidates(vacationImportNameKey(tokens[1], tokens[0]))
	}

	if len(candidates) == 0 {
		return domain.VacationEmployee{}, false, false
	}

	matches := make([]domain.VacationEmployee, 0, len(candidates))
	for _, employee := range candidates {
		matches = append(matches, employee)
	}

	if len(matches) == 1 {
		return matches[0], true, false
	}

	if departmentNo > 0 {
		var inDepartment []domain.VacationEmployee

		for _, employee := range matches {
			if employee.DepartmentID == departmentNo {
				inDepartment = append(inDepartment, employee)
			}
		}

		if len(inDepartment) == 1 {
			return inDepartment[0], true, false
		}
	}

	return domain.VacationEmployee{}, false, true
}

func vacationRowEmpty(row []string) bool {
	for _, cell := range row {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}

	return true
}

var vacationDateLayouts = []string{
	"2006-01-02",
	"02.01.2006",
	"02/01/2006",
	"2.1.2006",
	"2006/01/02",
	"02-01-2006",
	"2006-01-02 15:04:05",
	"02.01.2006 15:04",
}

// normalizeVacationDate converts common Excel and human date formats into the
// storage layout. Unrecognized values are returned untouched so validation can
// report a precise error.
func normalizeVacationDate(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}

	for _, layout := range vacationDateLayouts {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed.Format("2006-01-02")
		}
	}

	// Excel stores dates as the number of days since 30 December 1899.
	if serial, err := strconv.ParseFloat(value, 64); err == nil &&
		serial > 0 && serial < 2958466 {
		days := int(serial)
		date := time.Date(1899, time.December, 30, 0, 0, 0, 0, time.UTC).
			AddDate(0, 0, days)

		return date.Format("2006-01-02")
	}

	return value
}

type xlsxSharedStrings struct {
	Items []xlsxSharedString `xml:"si"`
}

type xlsxSharedString struct {
	Text string    `xml:"t"`
	Runs []xlsxRun `xml:"r"`
}

type xlsxRun struct {
	Text string `xml:"t"`
}

type xlsxWorksheet struct {
	Rows []xlsxRow `xml:"sheetData>row"`
}

type xlsxRow struct {
	Cells []xlsxCell `xml:"c"`
}

type xlsxCell struct {
	Reference string     `xml:"r,attr"`
	Type      string     `xml:"t,attr"`
	Value     string     `xml:"v"`
	Inline    xlsxInline `xml:"is"`
}

type xlsxInline struct {
	Text string    `xml:"t"`
	Runs []xlsxRun `xml:"r"`
}

func parseVacationXLSX(data []byte) ([][]string, error) {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, importFileError("не удалось открыть XLSX: %v", err)
	}

	shared, err := readXLSXSharedStrings(archive)
	if err != nil {
		return nil, err
	}

	sheet, err := readXLSXWorksheet(archive)
	if err != nil {
		return nil, err
	}

	matrix := make([][]string, 0, len(sheet.Rows))

	for _, row := range sheet.Rows {
		maxColumn := -1
		cells := make(map[int]string)

		for _, cell := range row.Cells {
			column := xlsxColumnIndex(cell.Reference)
			if column < 0 {
				column = len(cells)
			}

			cells[column] = xlsxCellValue(cell, shared)
			if column > maxColumn {
				maxColumn = column
			}
		}

		if maxColumn < 0 {
			matrix = append(matrix, nil)
			continue
		}

		values := make([]string, maxColumn+1)
		for column, value := range cells {
			values[column] = value
		}

		matrix = append(matrix, values)
	}

	return matrix, nil
}

func readXLSXSharedStrings(archive *zip.Reader) ([]string, error) {
	file := findXLSXFile(archive, "xl/sharedStrings.xml")
	if file == nil {
		return nil, nil
	}

	reader, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()

	var document xlsxSharedStrings
	if err := xml.NewDecoder(reader).Decode(&document); err != nil {
		return nil, importFileError("не удалось прочитать XLSX: %v", err)
	}

	result := make([]string, 0, len(document.Items))
	for _, item := range document.Items {
		value := item.Text
		for _, run := range item.Runs {
			value += run.Text
		}

		result = append(result, value)
	}

	return result, nil
}

func readXLSXWorksheet(archive *zip.Reader) (xlsxWorksheet, error) {
	var names []string
	for _, file := range archive.File {
		if strings.HasPrefix(file.Name, "xl/worksheets/sheet") &&
			strings.HasSuffix(file.Name, ".xml") {
			names = append(names, file.Name)
		}
	}

	if len(names) == 0 {
		return xlsxWorksheet{}, importFileError("в XLSX не найден лист")
	}

	sort.Strings(names)

	file := findXLSXFile(archive, names[0])
	if file == nil {
		return xlsxWorksheet{}, importFileError("в XLSX не найден лист")
	}

	reader, err := file.Open()
	if err != nil {
		return xlsxWorksheet{}, err
	}
	defer reader.Close()

	var sheet xlsxWorksheet
	if err := xml.NewDecoder(reader).Decode(&sheet); err != nil {
		return xlsxWorksheet{}, importFileError("не удалось прочитать XLSX: %v", err)
	}

	return sheet, nil
}

func findXLSXFile(archive *zip.Reader, name string) *zip.File {
	for _, file := range archive.File {
		if file.Name == name {
			return file
		}
	}

	return nil
}

func xlsxCellValue(cell xlsxCell, shared []string) string {
	switch cell.Type {
	case "s":
		index, err := strconv.Atoi(strings.TrimSpace(cell.Value))
		if err != nil || index < 0 || index >= len(shared) {
			return ""
		}

		return shared[index]
	case "inlineStr":
		value := cell.Inline.Text
		for _, run := range cell.Inline.Runs {
			value += run.Text
		}

		return value
	case "str":
		return cell.Value
	case "b":
		if cell.Value == "1" {
			return "1"
		}

		return "0"
	default:
		return cell.Value
	}
}

func xlsxColumnIndex(reference string) int {
	column := 0

	for _, r := range reference {
		switch {
		case r >= 'A' && r <= 'Z':
			column = column*26 + int(r-'A'+1)
		case r >= 'a' && r <= 'z':
			column = column*26 + int(r-'a'+1)
		default:
			return column - 1
		}
	}

	if column == 0 {
		return -1
	}

	return column - 1
}

// VacationExportRow is one row of the approved-periods export.
type VacationExportRow struct {
	Employee     string
	Email        string
	Department   string
	Position     string
	PlannedStart string
	PlannedEnd   string
	ActualStart  string
	ActualEnd    string
	Status       string
	Confirmed    string
}

// BuildVacationExport prepares approved periods for a CSV export.
func BuildVacationExport(periods []domain.VacationPeriod) []VacationExportRow {
	var rows []VacationExportRow

	for _, period := range periods {
		if period.Status != domain.VacationStatusApproved {
			continue
		}

		rows = append(rows, VacationExportRow{
			Employee:     period.FullName(),
			Email:        period.Email,
			Department:   period.DepartmentName,
			Position:     period.Position,
			PlannedStart: period.PlannedStart,
			PlannedEnd:   period.PlannedEnd,
			ActualStart:  period.ActualStart,
			ActualEnd:    period.ActualEnd,
			Status:       domain.VacationStatusLabel(period.Status),
			Confirmed:    period.ConfirmedAt,
		})
	}

	return rows
}

// VacationImportSummary is a compact one-line import description.
func VacationImportSummary(report VacationImportReport) string {
	return fmt.Sprintf(
		"добавлено: %d, пропущено: %d, ошибок: %d",
		report.Created, report.Skipped, report.Failed,
	)
}
