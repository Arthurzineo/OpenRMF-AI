package validate

import (
	"errors"
	"net/mail"
	"strings"
	"unicode"

	"github.com/google/uuid"
)

var (
	ErrInvalidEmail             = errors.New("email is invalid")
	ErrInvalidPassword          = errors.New("password must be at least 8 characters and contain letters and digits")
	ErrInvalidMaturityLevel     = errors.New("must be between 0 and 5")
	ErrInvalidImpactProbability = errors.New("must be between 1 and 5")
	ErrInvalidUUID              = errors.New("must be a valid UUID")
	ErrInvalidEnum              = errors.New("is invalid")
)

func Email(value string) error {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return ErrInvalidEmail
	}
	address, err := mail.ParseAddress(trimmed)
	if err != nil || address.Address != trimmed {
		return ErrInvalidEmail
	}
	return nil
}

func Password(value string) error {
	if len(value) < 8 || len(value) > 72 {
		return ErrInvalidPassword
	}

	var hasLetter bool
	var hasDigit bool
	for _, r := range value {
		if unicode.IsLetter(r) {
			hasLetter = true
		}
		if unicode.IsDigit(r) {
			hasDigit = true
		}
	}
	if !hasLetter || !hasDigit {
		return ErrInvalidPassword
	}
	return nil
}

func MaturityLevel(value int) error {
	if value < 0 || value > 5 {
		return ErrInvalidMaturityLevel
	}
	return nil
}

func ImpactProbability(value int) error {
	if value < 1 || value > 5 {
		return ErrInvalidImpactProbability
	}
	return nil
}

func UUID(value string) error {
	if _, err := uuid.Parse(strings.TrimSpace(value)); err != nil {
		return ErrInvalidUUID
	}
	return nil
}

func Enum(value string, allowed []string) error {
	trimmed := strings.TrimSpace(value)
	for _, candidate := range allowed {
		if trimmed == candidate {
			return nil
		}
	}
	return ErrInvalidEnum
}
