//go:build integration

package users

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/database"
)

func TestRepositoryPersistsUserAndNormalizesEmail(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL is required for PostgreSQL integration tests")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := database.Up(ctx, url, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatalf("migrate test database: %v", err)
	}
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatalf("connect test database: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Fatalf("ping test database: %v", err)
	}
	repo := NewRepository(pool)
	email := "P048-" + uuid.NewString() + "@example.test"
	user, err := repo.Create(ctx, "Test User", "  "+email+"  ", "synthetic-hash")
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cleanupCancel()
		if _, cleanupErr := pool.Exec(cleanupCtx, `DELETE FROM users WHERE id = $1`, user.ID); cleanupErr != nil {
			t.Errorf("remove owned test user: %v", cleanupErr)
		}
	})
	if user.Email != normalizeEmail(email) || !user.IsActive {
		t.Fatalf("created user has unexpected email/active state: %q, %t", user.Email, user.IsActive)
	}
	byID, err := repo.GetByID(ctx, user.ID)
	if err != nil || byID.Email != normalizeEmail(email) {
		t.Fatalf("get by ID: user=%+v err=%v", byID, err)
	}
	byEmail, err := repo.GetByEmail(ctx, "  "+email+"  ")
	if err != nil || byEmail.ID != user.ID {
		t.Fatalf("get by normalized email: user=%+v err=%v", byEmail, err)
	}
	if _, err := repo.Create(ctx, "Duplicate", email, "synthetic-hash"); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("duplicate email error = %v, want ErrEmailTaken", err)
	}
	updated, err := repo.Update(ctx, user.ID, "Updated User")
	if err != nil || updated.Name != "Updated User" {
		t.Fatalf("update user: user=%+v err=%v", updated, err)
	}
	if err := repo.Deactivate(ctx, user.ID); err != nil {
		t.Fatalf("deactivate user: %v", err)
	}
	deactivated, err := repo.GetByID(ctx, user.ID)
	if err != nil || deactivated.IsActive {
		t.Fatalf("get deactivated user: user=%+v err=%v", deactivated, err)
	}
	if _, err := repo.GetByID(ctx, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing ID error = %v, want ErrNotFound", err)
	}
	if err := repo.Deactivate(ctx, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing deactivate error = %v, want ErrNotFound", err)
	}
}
