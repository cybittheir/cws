package service

import (
	"errors"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

var ErrSelfPasswordInvalid = errors.New("пароль должен быть не короче 8 символов и не длиннее 72 байт")

func hashSelfPassword(password string) (string, error) {
	if utf8.RuneCountInString(password) < 8 || len(password) > 72 {
		return "", ErrSelfPasswordInvalid
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}

	return string(hash), nil
}
