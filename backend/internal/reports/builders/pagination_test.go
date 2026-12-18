package builders

import (
	"context"
	"errors"
	"github.com/google/uuid"
	"testing"
)

func TestCollectPages(t *testing.T) {
	ids := make([]*uuid.UUID, reportPageSize+1)
	for i := range ids {
		id := uuid.New()
		ids[i] = &id
	}
	get := func(page int) ([]*uuid.UUID, int, error) {
		if page == 1 {
			return ids[:reportPageSize], len(ids), nil
		}
		return ids[reportPageSize:], len(ids), nil
	}
	key := func(id *uuid.UUID) uuid.UUID { return *id }
	rows, err := collectRows(context.Background(), "test", get, key)
	if err != nil || len(rows) != len(ids) {
		t.Fatalf("rows=%d err=%v", len(rows), err)
	}
	ids[reportPageSize] = ids[0]
	if _, err = collectRows(context.Background(), "test", get, key); !errors.Is(err, ErrIncompleteReport) {
		t.Fatal("duplicate accepted")
	}
}
