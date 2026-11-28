package repository

import "errors"

var (
	ErrNotCompanyAdmin  = errors.New("user is not a company admin")
	ErrLastCompanyAdmin = errors.New("cannot remove the last company admin")
	ErrInvalidNewRole   = errors.New("invalid new role")
	ErrEmailTaken       = errors.New("email is already taken")
)
