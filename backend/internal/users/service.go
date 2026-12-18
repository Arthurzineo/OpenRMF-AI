package users

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/validate"
	"golang.org/x/crypto/bcrypt"
)

type userRepository interface {
	Create(ctx context.Context, name, email, hash string) (*User, error)
	CreateInTx(ctx context.Context, tx pgx.Tx, name, email, hash string) (*User, error)
	GetByID(ctx context.Context, id uuid.UUID) (*User, error)
	GetByEmail(ctx context.Context, email string) (*User, error)
}

type Service struct {
	repo                   userRepository
	bcryptCost             int
	dummyHash              []byte
	compareHashAndPassword func([]byte, []byte) error
}

func NewService(repo *Repository, bcryptCost int) *Service {
	return newService(repo, bcryptCost)
}

func newService(repo userRepository, bcryptCost int) *Service {
	dummyHash, err := bcrypt.GenerateFromPassword([]byte("invalid-password-1"), bcryptCost)
	if err != nil {
		dummyHash = []byte("$2a$10$KbQiHK8SZ2a70qJwQGVXLehzWmU16vr7fsqAGxx/Ll/1TmbnN1Jq6")
	}

	return &Service{
		repo:                   repo,
		bcryptCost:             bcryptCost,
		dummyHash:              dummyHash,
		compareHashAndPassword: bcrypt.CompareHashAndPassword,
	}
}

func (s *Service) Register(ctx context.Context, name, email, plain string) (*User, error) {
	name, email, err := s.ValidateRegistrationInput(name, email, plain)
	if err != nil {
		return nil, err
	}

	hash, err := s.HashPassword(plain)
	if err != nil {
		return nil, err
	}

	return s.repo.Create(ctx, name, email, string(hash))
}

func (s *Service) RegisterInTx(ctx context.Context, tx pgx.Tx, name, email, plain string) (*User, error) {
	name, email, err := s.ValidateRegistrationInput(name, email, plain)
	if err != nil {
		return nil, err
	}

	hash, err := s.HashPassword(plain)
	if err != nil {
		return nil, err
	}

	return s.repo.CreateInTx(ctx, tx, name, email, hash)
}

func (s *Service) Authenticate(ctx context.Context, email, plain string) (*User, error) {
	email = normalizeEmail(email)

	user, err := s.repo.GetByEmail(ctx, email)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			_ = s.compareHashAndPassword(s.dummyHash, []byte(plain))
			return nil, ErrInvalidCredentials
		}
		return nil, err
	}

	if !CheckPassword(plain, user.PasswordHash) {
		return nil, ErrInvalidCredentials
	}

	if !user.IsActive {
		return nil, ErrInactive
	}

	return user, nil
}

func (s *Service) GetByID(ctx context.Context, id uuid.UUID) (*User, error) {
	return s.repo.GetByID(ctx, id)
}

func (s *Service) GetByEmail(ctx context.Context, email string) (*User, error) {
	return s.repo.GetByEmail(ctx, email)
}

func CheckPassword(plain, hash string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}

func (s *Service) ValidateRegistrationInput(name, email, plain string) (string, string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", "", ErrEmptyName
	}

	email, err := validateAndNormalizeEmail(email)
	if err != nil {
		return "", "", err
	}

	if err := validate.Password(plain); err != nil {
		return "", "", ErrInvalidPassword
	}

	return name, email, nil
}

func (s *Service) HashPassword(plain string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(plain), s.bcryptCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

func validateAndNormalizeEmail(email string) (string, error) {
	email = strings.TrimSpace(email)
	if err := validate.Email(email); err != nil {
		return "", ErrInvalidEmail
	}

	return normalizeEmail(email), nil
}
