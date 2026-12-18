package projects

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestReviewRetriesOnlyKnownRollbacks(t *testing.T) {
	for _, tc := range []struct {
		name     string
		failure  error
		attempts int
		recover  bool
	}{
		{"commit serialization", fmt.Errorf("commit: %w", &pgconn.PgError{Code: "40001"}), 2, true},
		{"deadlock limit", &pgconn.PgError{Code: "40P01"}, 3, false},
		{"ambiguous delivery", errors.New("connection lost"), 1, false},
		{"invalid input", &pgconn.PgError{Code: "23514"}, 1, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			err := retryReview(context.Background(), func() error {
				calls++
				if tc.recover && calls == 2 {
					return nil
				}
				return tc.failure
			})
			if calls != tc.attempts || (err == nil) != tc.recover || (!tc.recover && !errors.Is(err, tc.failure)) {
				t.Fatalf("attempts=%d error=%v", calls, err)
			}
		})
	}
}

func TestCancelledReviewDoesNotRetry(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	calls := 0
	err := retryReview(ctx, func() error { calls++; cancel(); return &pgconn.PgError{Code: "40001"} })
	if calls != 1 || !errors.Is(err, context.Canceled) {
		t.Fatal("canceled review ran again")
	}
}
