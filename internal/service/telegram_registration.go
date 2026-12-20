package service

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
)

const (
	telegramRegistrationCodeLength = 12
	// telegramRegistrationAlphabet omits characters that are easy to confuse
	// when a user types the code manually (0/O, 1/I).
	telegramRegistrationAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
)

// GenerateTelegramRegistrationCode returns a random one-time Telegram
// registration code. The code is safe to use in a t.me start link.
func GenerateTelegramRegistrationCode() (string, error) {
	buf := make([]byte, telegramRegistrationCodeLength)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}

	code := make([]byte, telegramRegistrationCodeLength)
	for i, value := range buf {
		code[i] = telegramRegistrationAlphabet[int(value)%len(telegramRegistrationAlphabet)]
	}

	return string(code), nil
}

// NormalizeTelegramRegistrationCode prepares a user-entered code for lookup.
func NormalizeTelegramRegistrationCode(raw string) string {
	return strings.ToUpper(strings.TrimSpace(raw))
}

// ValidTelegramRegistrationCodeFormat reports whether a normalized value looks
// like a generated registration code.
func ValidTelegramRegistrationCodeFormat(code string) bool {
	if len(code) != telegramRegistrationCodeLength {
		return false
	}
	for _, r := range code {
		if (r < 'A' || r > 'Z') && (r < '0' || r > '9') {
			return false
		}
	}

	return true
}

// HashTelegramRegistrationCode hashes a registration code for storage.
func HashTelegramRegistrationCode(code string) string {
	sum := sha256.Sum256([]byte(NormalizeTelegramRegistrationCode(code)))

	return hex.EncodeToString(sum[:])
}

// NormalizeTelegramBotName trims whitespace and removes a leading @ from a bot
// username.
func NormalizeTelegramBotName(raw string) string {
	name := strings.TrimSpace(raw)
	name = strings.TrimPrefix(name, "@")

	return strings.TrimSpace(name)
}

// ValidateTelegramBotName checks a normalized bot username.
func ValidateTelegramBotName(name string) error {
	if name == "" {
		return nil
	}
	if len(name) < 3 || len(name) > 64 {
		return errors.New("telegram bot name length must be between 3 and 64 characters")
	}
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z':
		case r >= 'A' && r <= 'Z':
		case r >= '0' && r <= '9':
		case r == '_':
		default:
			return errors.New("telegram bot name contains unsupported character")
		}
	}

	return nil
}
