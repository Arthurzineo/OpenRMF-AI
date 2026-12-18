//go:build integration

package auth

import (
	"context"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestVerificationLifecycle(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("requires migrated test database")
	}
	ctx := context.Background()
	db, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	id := uuid.NewString()
	_, err = db.Exec(ctx, "INSERT INTO users(id,name,email,password_hash) VALUES($1,'verification',$2,'disabled')", id, id+"@example.test")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Exec(ctx, "DELETE FROM users WHERE id=$1", id)
	var delivered string
	svc := Service{pool: db, mailer: func(_ context.Context, to, code string) error {
		if to != id+"@example.test" {
			t.Fatal("recipient mismatch")
		}
		delivered = code
		return nil
	}}
	if err = svc.sendVerification(ctx, id); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(svc.sendVerification(ctx, id), pgx.ErrNoRows) {
		t.Fatal("resend not throttled")
	}
	check := func(code string, want bool) {
		t.Helper()
		got, err := svc.confirmVerification(ctx, id, code)
		if err != nil || got != want {
			t.Fatalf("confirmed=%v err=%v", got, err)
		}
	}
	check("invalid", false)
	if _, err = db.Exec(ctx, "UPDATE users SET verification_sent_at=now()-interval '16 minutes' WHERE id=$1", id); err != nil {
		t.Fatal(err)
	}
	check(delivered, false)
	if err = svc.sendVerification(ctx, id); err != nil {
		t.Fatal(err)
	}
	check(delivered, true)
	check(delivered, false)
}
