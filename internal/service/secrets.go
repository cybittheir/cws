package service

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

var ErrSecretKeyMissing = errors.New("secret key is not configured")

const secretPrefix = "v1:"

// SecretBox encrypts small secrets (such as the SMTP password) with AES-256-GCM.
type SecretBox struct {
	aead cipher.AEAD
}

func NewSecretBox(keyHex string) (*SecretBox, error) {
	keyHex = strings.TrimSpace(keyHex)
	if keyHex == "" {
		return nil, ErrSecretKeyMissing
	}

	key, err := hex.DecodeString(keyHex)
	if err != nil || len(key) != 32 {
		return nil, errors.New("secret key must be 64 hex characters (32 bytes)")
	}

	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}

	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, err
	}

	return &SecretBox{aead: aead}, nil
}

func (b *SecretBox) Encrypt(plain string) (string, error) {
	if b == nil {
		return "", ErrSecretKeyMissing
	}

	nonce := make([]byte, b.aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}

	sealed := b.aead.Seal(nonce, nonce, []byte(plain), nil)

	return secretPrefix + base64.StdEncoding.EncodeToString(sealed), nil
}

func (b *SecretBox) Decrypt(encrypted string) (string, error) {
	if b == nil {
		return "", ErrSecretKeyMissing
	}

	if !strings.HasPrefix(encrypted, secretPrefix) {
		return "", errors.New("unknown secret format")
	}

	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(encrypted, secretPrefix))
	if err != nil {
		return "", err
	}

	size := b.aead.NonceSize()
	if len(raw) < size {
		return "", errors.New("secret is too short")
	}

	plain, err := b.aead.Open(nil, raw[:size], raw[size:], nil)
	if err != nil {
		return "", fmt.Errorf("decrypt secret: %w", err)
	}

	return string(plain), nil
}
