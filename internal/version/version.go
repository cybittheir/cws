// Package version хранит сведения о версии и сборке приложения.
// Значения можно переопределить при сборке через -ldflags -X.
package version

import (
	"fmt"
	"strings"
)

var (
	Version   = "0.11.6"
	Build     = "296"
	BuildDate = "2026-12-28"
	Commit    = "local"
)

// Info — сведения о версии для API, подвала и --version.
type Info struct {
	Name      string `json:"name"`
	Version   string `json:"version"`
	Build     string `json:"build"`
	BuildDate string `json:"build_date"`
	Commit    string `json:"commit"`
	Full      string `json:"full"`
}

// Current возвращает текущие сведения о версии.
func Current() Info {
	return Info{
		Name:      "Corporate Workspace",
		Version:   Version,
		Build:     Build,
		BuildDate: BuildDate,
		Commit:    Commit,
		Full:      Short(),
	}
}

// Short возвращает строку вида «0.2.2 (build 1, 2026-12-20)».
func Short() string {
	parts := []string{}
	if strings.TrimSpace(Build) != "" {
		parts = append(parts, "build "+Build)
	}
	if strings.TrimSpace(BuildDate) != "" {
		parts = append(parts, BuildDate)
	}
	if commit := strings.TrimSpace(Commit); commit != "" && commit != "local" {
		parts = append(parts, commit)
	}
	if len(parts) == 0 {
		return Version
	}

	return fmt.Sprintf("%s (%s)", Version, strings.Join(parts, ", "))
}

// String возвращает многострочную информацию для --version и логов.
func String() string {
	info := Current()

	return fmt.Sprintf("%s\nВерсия: %s\nСборка: %s от %s\nКоммит: %s",
		info.Name, info.Version, info.Build, info.BuildDate, info.Commit)
}
