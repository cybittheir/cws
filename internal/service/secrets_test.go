package service

import (
	"errors"
	"strings"
	"testing"
)

const testSecretKey = "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff"

func TestSecretBox(t *testing.T) {
	box, err := NewSecretBox(testSecretKey)
	if err != nil {
		t.Fatal(err)
	}

	first, err := box.Encrypt("пароль-smtp")
	if err != nil {
		t.Fatal(err)
	}

	second, err := box.Encrypt("пароль-smtp")
	if err != nil {
		t.Fatal(err)
	}

	if first == second || strings.Contains(first, "пароль") || !strings.HasPrefix(first, "v1:") {
		t.Fatalf("ciphertext must be random and opaque: %q %q", first, second)
	}

	plain, err := box.Decrypt(first)
	if err != nil || plain != "пароль-smtp" {
		t.Fatalf("Decrypt() = %q, %v", plain, err)
	}

	other, err := NewSecretBox(strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}

	if _, err = other.Decrypt(first); err == nil {
		t.Error("a different key must not decrypt the secret")
	}

	if _, err = box.Decrypt(first[:len(first)-4]); err == nil {
		t.Error("a damaged secret must not decrypt")
	}
}

func TestSecretBoxRejectsBadKeys(t *testing.T) {
	if _, err := NewSecretBox(""); !errors.Is(err, ErrSecretKeyMissing) {
		t.Errorf("empty key: got %v", err)
	}

	for _, key := range []string{"zz", "abcd", strings.Repeat("0", 63)} {
		if _, err := NewSecretBox(key); err == nil {
			t.Errorf("key %q must be rejected", key)
		}
	}

	var box *SecretBox

	if _, err := box.Encrypt("x"); !errors.Is(err, ErrSecretKeyMissing) {
		t.Errorf("nil box: got %v", err)
	}
}
