package version

import (
	"strings"
	"testing"
)

func TestShort(t *testing.T) {
	oldVersion, oldBuild, oldDate, oldCommit := Version, Build, BuildDate, Commit
	t.Cleanup(func() {
		Version, Build, BuildDate, Commit = oldVersion, oldBuild, oldDate, oldCommit
	})

	Version, Build, BuildDate, Commit = "0.2.2", "1", "2026-12-20", "local"
	if got := Short(); got != "0.2.2 (build 1, 2026-12-20)" {
		t.Fatalf("Short() = %q", got)
	}

	Commit = "abc1234"
	if got := Short(); !strings.HasSuffix(got, ", abc1234)") {
		t.Fatalf("Short() with commit: %q", got)
	}
}

func TestCurrent(t *testing.T) {
	info := Current()
	if info.Name != "Corporate Workspace" || info.Version == "" || info.Full == "" {
		t.Fatalf("Current() = %+v", info)
	}
	if !strings.Contains(String(), "Версия:") {
		t.Fatalf("String() = %q", String())
	}
}
