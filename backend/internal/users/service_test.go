package users

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/validate"
	"golang.org/x/crypto/bcrypt"
)

func TestValidPasswordRules(t *testing.T) {
	tests := []struct {
		name     string
		password string
		want     bool
	}{
		{name: "too short", password: "a1short", want: false},
		{name: "no letter", password: "12345678", want: false},
		{name: "no digit", password: "password", want: false},
		{name: "valid", password: "password1", want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := validate.Password(tt.password) == nil
			if got != tt.want {
				t.Fatalf("validate.Password() valid = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRegisterLowercasesEmailBeforeCreate(t *testing.T) {
	repo := &fakeRepository{}
	service := newService(repo, bcrypt.MinCost)

	_, err := service.Register(context.Background(), "Ada Lovelace", "ADA@EXAMPLE.COM", "password1")
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	if repo.createdEmail != "ada@example.com" {
		t.Fatalf("created email = %q, want %q", repo.createdEmail, "ada@example.com")
	}
}

func TestRegisterStoresBcryptHash(t *testing.T) {
	repo := &fakeRepository{}
	service := newService(repo, bcrypt.MinCost)

	_, err := service.Register(context.Background(), "Ada Lovelace", "ada@example.com", "password1")
	if err != nil {
		t.Fatalf("Register() error = %v", err)
	}

	if err := bcrypt.CompareHashAndPassword([]byte(repo.createdHash), []byte("password1")); err != nil {
		t.Fatalf("stored hash did not verify password: %v", err)
	}
}

func TestRegisterConflictStillComputesBcryptHash(t *testing.T) {
	repo := &fakeRepository{createErr: ErrEmailTaken}
	service := newService(repo, bcrypt.MinCost)

	_, err := service.Register(context.Background(), "Ada Lovelace", "ada@example.com", "password1")
	if !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("Register() error = %v, want %v", err, ErrEmailTaken)
	}
	if repo.createdHash == "" {
		t.Fatal("created hash is empty, want bcrypt hash passed to repository before conflict")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(repo.createdHash), []byte("password1")); err != nil {
		t.Fatalf("conflict path hash did not verify password: %v", err)
	}
}

func TestAuthenticateNotFoundUsesDummyBcryptCompare(t *testing.T) {
	repo := &fakeRepository{getByEmailErr: ErrNotFound}
	service := newService(repo, bcrypt.MinCost)
	compareCalls := 0
	service.compareHashAndPassword = func(hash, plain []byte) error {
		compareCalls++
		if string(hash) != string(service.dummyHash) || string(plain) != "password1" {
			t.Fatalf("dummy compare received unexpected hash or password")
		}
		return bcrypt.CompareHashAndPassword(hash, plain)
	}

	_, err := service.Authenticate(context.Background(), "missing@example.com", "password1")

	if !errors.Is(err, ErrInvalidCredentials) {
		t.Fatalf("Authenticate() error = %v, want %v", err, ErrInvalidCredentials)
	}
	if compareCalls != 1 {
		t.Fatalf("dummy bcrypt compare calls = %d, want 1", compareCalls)
	}
}

type fakeRepository struct {
	createdName  string
	createdEmail string
	createdHash  string
	createErr    error

	getByEmailUser *User
	getByEmailErr  error
}

func (f *fakeRepository) Create(_ context.Context, name, email, hash string) (*User, error) {
	f.createdName = name
	f.createdEmail = email
	f.createdHash = hash

	if f.createErr != nil {
		return nil, f.createErr
	}
	return &User{
		ID:           uuid.New(),
		Name:         name,
		Email:        email,
		PasswordHash: hash,
		IsActive:     true,
	}, nil
}

func (f *fakeRepository) CreateInTx(ctx context.Context, _ pgx.Tx, name, email, hash string) (*User, error) {
	return f.Create(ctx, name, email, hash)
}

func (f *fakeRepository) GetByID(_ context.Context, id uuid.UUID) (*User, error) {
	return &User{ID: id, IsActive: true}, nil
}

func (f *fakeRepository) GetByEmail(_ context.Context, email string) (*User, error) {
	if f.getByEmailErr != nil {
		return nil, f.getByEmailErr
	}
	if f.getByEmailUser != nil {
		return f.getByEmailUser, nil
	}
	return nil, ErrNotFound
}
