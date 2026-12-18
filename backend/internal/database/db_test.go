package database

import (
	"context"
	"testing"
	"time"
)

func TestNew_InvalidURL(t *testing.T) {
	_, err := New(context.Background(), "not-a-url")
	if err == nil {
		t.Fatal("expected error for invalid database URL")
	}
}

func TestNew_BadHost(t *testing.T) {
	start := time.Now()

	_, err := New(
		context.Background(),
		"postgres://x:x@127.0.0.1:1/x?sslmode=disable&connect_timeout=1",
		WithMaxConns(1),
	)
	if err == nil {
		t.Fatal("expected ping error for unreachable database")
	}

	if elapsed := time.Since(start); elapsed > 15*time.Second {
		t.Fatalf("expected ping failure within 15s, took %s", elapsed)
	}
}
