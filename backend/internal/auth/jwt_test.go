package auth

import (
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestIssuerRoundTrip(t *testing.T) {
	issuer := NewIssuer([]byte("test-secret"), time.Hour)
	userID := uuid.New()

	token, err := issuer.Sign(userID)
	if err != nil {
		t.Fatalf("Sign() error = %v", err)
	}

	got, err := issuer.Parse(token)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}
	if got != userID {
		t.Fatalf("Parse() = %v, want %v", got, userID)
	}
}

func TestIssuerRejectsBadSecret(t *testing.T) {
	issuer := NewIssuer([]byte("test-secret"), time.Hour)
	token, err := issuer.Sign(uuid.New())
	if err != nil {
		t.Fatalf("Sign() error = %v", err)
	}

	wrongIssuer := NewIssuer([]byte("wrong-secret"), time.Hour)
	if _, err := wrongIssuer.Parse(token); err == nil {
		t.Fatal("Parse() error = nil, want error")
	}
}

func TestIssuerRejectsExpiredToken(t *testing.T) {
	issuer := NewIssuer([]byte("test-secret"), -time.Hour)
	token, err := issuer.Sign(uuid.New())
	if err != nil {
		t.Fatalf("Sign() error = %v", err)
	}

	if _, err := issuer.Parse(token); err == nil {
		t.Fatal("Parse() error = nil, want error")
	}
}
