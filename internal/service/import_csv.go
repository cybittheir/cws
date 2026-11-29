package service

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"
)

const MaxImportRows = 2000

// ImportFileError carries a message that is safe to show to the user.
type ImportFileError struct {
	Message string
}

func (e *ImportFileError) Error() string { return e.Message }

func importFileError(format string, args ...any) error {
	return &ImportFileError{Message: fmt.Sprintf(format, args...)}
}

type ImportRecord struct {
	Line          int
	LastName      string
	FirstName     string
	MiddleName    string
	Position      string
	Department    string
	WorkEmail     string
	InternalPhone string
	MobilePhone   string
	City          string
}

type ImportFile struct {
	Records []ImportRecord
	Ignored []string
}

var importHeaders = map[string]string{
	"фамилия":            "last_name",
	"имя":                "first_name",
	"отчество":           "middle_name",
	"должность":          "position",
	"подразделение":      "department",
	"рабочий email":      "work_email",
	"внутренний телефон": "internal_phone",
	"мобильный телефон":  "mobile_phone",
	"город":              "city",
}

func ParseImportCSV(r io.Reader) (ImportFile, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return ImportFile{}, err
	}

	data = bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))

	if len(bytes.TrimSpace(data)) == 0 {
		return ImportFile{}, importFileError("файл пуст")
	}

	if !utf8.Valid(data) {
		return ImportFile{}, importFileError("файл должен быть в кодировке UTF-8 (в Excel: «CSV UTF-8»)")
	}

	reader := csv.NewReader(bytes.NewReader(data))
	reader.Comma = detectImportDelimiter(data)
	reader.FieldsPerRecord = -1

	header, err := reader.Read()
	if err != nil {
		return ImportFile{}, importFileError("не удалось прочитать заголовок: %v", err)
	}

	columns := make(map[string]int)

	var ignored []string

	for i, name := range header {
		name = strings.TrimSpace(name)

		if field, ok := importHeaders[normalizeImportKey(name)]; ok {
			if _, dup := columns[field]; dup {
				return ImportFile{}, importFileError("колонка «%s» повторяется", name)
			}

			columns[field] = i

			continue
		}

		if name != "" {
			ignored = append(ignored, name)
		}
	}

	if _, ok := columns["work_email"]; !ok {
		return ImportFile{}, importFileError("нет обязательной колонки «Рабочий email»")
	}

	var records []ImportRecord

	for {
		row, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return ImportFile{}, importFileError("ошибка разбора CSV: %v", err)
		}

		if importRowEmpty(row) {
			continue
		}

		if len(records) >= MaxImportRows {
			return ImportFile{}, importFileError("в файле больше %d строк", MaxImportRows)
		}

		line, _ := reader.FieldPos(0)

		get := func(field string) string {
			i, ok := columns[field]
			if !ok || i >= len(row) {
				return ""
			}

			return cleanImportCell(row[i])
		}

		records = append(records, ImportRecord{
			Line:          line,
			LastName:      get("last_name"),
			FirstName:     get("first_name"),
			MiddleName:    get("middle_name"),
			Position:      get("position"),
			Department:    get("department"),
			WorkEmail:     get("work_email"),
			InternalPhone: get("internal_phone"),
			MobilePhone:   get("mobile_phone"),
			City:          get("city"),
		})
	}

	if len(records) == 0 {
		return ImportFile{}, importFileError("в файле нет строк с данными")
	}

	return ImportFile{Records: records, Ignored: ignored}, nil
}

func detectImportDelimiter(data []byte) rune {
	firstLine := data
	if i := bytes.IndexByte(data, '\n'); i >= 0 {
		firstLine = data[:i]
	}

	best, bestCount := ';', bytes.Count(firstLine, []byte(";"))

	for _, candidate := range []rune{',', '\t'} {
		if count := bytes.Count(firstLine, []byte(string(candidate))); count > bestCount {
			best, bestCount = candidate, count
		}
	}

	return best
}

func importRowEmpty(row []string) bool {
	for _, cell := range row {
		if strings.TrimSpace(cell) != "" {
			return false
		}
	}

	return true
}

func normalizeImportKey(value string) string {
	return strings.ToLower(strings.Join(strings.Fields(value), " "))
}

func normalizeImportPath(value string) string {
	return normalizeImportKey(strings.ReplaceAll(value, "→", " → "))
}

// cleanImportCell collapses whitespace and removes the apostrophe that the
// export adds in front of formula-like values.
func cleanImportCell(value string) string {
	value = strings.Join(strings.Fields(value), " ")

	if len(value) > 1 && value[0] == '\'' && strings.ContainsRune("=+-@", rune(value[1])) {
		value = value[1:]
	}

	return value
}
