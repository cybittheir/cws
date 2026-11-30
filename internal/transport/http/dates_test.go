package http

import (
	"testing"
	"time"
)

func TestParseBirthday(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)

	tests := []struct {
		raw     string
		want    string
		wantErr bool
	}{
		{"05.12.1990", "1990-12-05", false},
		{" 05.12.1990 ", "1990-12-05", false},
		{"", "", false},
		{"29.02.2000", "2000-02-29", false},
		{"29.02.2001", "", true},
		{"31.04.1990", "", true},
		{"1990-12-05", "", true},
		{"5.12.1990", "", true},
		{"05.12.1850", "", true},
		{"01.12.2026", "", true},
	}

	for _, tt := range tests {
		got, err := parseBirthday(tt.raw, now)
		if (err != nil) != tt.wantErr || got != tt.want {
			t.Errorf("parseBirthday(%q) = %q, %v; want %q, err=%v", tt.raw, got, err, tt.want, tt.wantErr)
		}
	}
}

func TestFormatUIDate(t *testing.T) {
	if got := formatUIDate("1990-12-05"); got != "05.12.1990" {
		t.Errorf("got %q", got)
	}

	if got := formatUIDate(""); got != "" {
		t.Errorf("empty must stay empty, got %q", got)
	}
}
