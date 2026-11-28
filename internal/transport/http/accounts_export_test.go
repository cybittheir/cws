package http

import "testing"

func TestExportCell(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"", ""},
		{"Иван", "Иван"},
		{"=1+1", "'=1+1"},
		{"@SUM(A1)", "'@SUM(A1)"},
		{"-5", "'-5"},
		{"+cmd|' /C calc'!A0", "'+cmd|' /C calc'!A0"},
		{"+7 900 000-00-01", "+7 900 000-00-01"},
		{"+7 (900) 000-00-01", "+7 (900) 000-00-01"},
	}

	for _, tt := range tests {
		if got := exportCell(tt.in); got != tt.want {
			t.Errorf("exportCell(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}
