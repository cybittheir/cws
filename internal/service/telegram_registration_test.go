package service

import (
	"strings"
	"testing"
)

func TestTelegramRegistrationCodeFormatAndHash(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 50; i++ {
		code, err := GenerateTelegramRegistrationCode()
		if err != nil {
			t.Fatalf("GenerateTelegramRegistrationCode() = %v", err)
		}
		if !ValidTelegramRegistrationCodeFormat(code) {
			t.Fatalf("generated code %q has invalid format", code)
		}
		if seen[code] {
			t.Fatalf("duplicate generated code %q", code)
		}
		seen[code] = true
	}

	if HashTelegramRegistrationCode("abcdefghijkl") != HashTelegramRegistrationCode(" ABCDEFGHIJKL ") {
		t.Fatal("hash must normalize case and surrounding spaces")
	}
	if ValidTelegramRegistrationCodeFormat("SHORT") || ValidTelegramRegistrationCodeFormat("ABCDEFGHIJK!") {
		t.Fatal("invalid code formats must be rejected")
	}
}

func TestTelegramBotNameNormalizationAndValidation(t *testing.T) {
	if got := NormalizeTelegramBotName("  @my_company_bot  "); got != "my_company_bot" {
		t.Fatalf("NormalizeTelegramBotName() = %q", got)
	}
	if err := ValidateTelegramBotName("my_company_bot"); err != nil {
		t.Fatalf("valid bot name rejected: %v", err)
	}
	if err := ValidateTelegramBotName(""); err != nil {
		t.Fatalf("empty optional bot name must be allowed: %v", err)
	}
	for _, invalid := range []string{"ab", "bad name", "бот", strings.Repeat("a", 65)} {
		if err := ValidateTelegramBotName(invalid); err == nil {
			t.Errorf("ValidateTelegramBotName(%q) = nil, want error", invalid)
		}
	}
}
