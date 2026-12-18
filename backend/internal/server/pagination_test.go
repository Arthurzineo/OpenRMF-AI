package server

import (
	"net/url"
	"testing"
)

func TestParsePaginationDefaultsAndClamp(t *testing.T) {
	query := url.Values{"page_size": {"500"}}

	pagination, fields := ParsePagination(query, PaginationOptions{
		AllowedSorts: []string{"created_at"},
		DefaultSort:  "created_at",
	})

	if fields != nil {
		t.Fatalf("expected no validation fields, got %v", fields)
	}
	if pagination.Page != 1 || pagination.PageSize != 100 {
		t.Fatalf("unexpected pagination: %+v", pagination)
	}
	if pagination.Sort != "created_at" || pagination.Order != "desc" {
		t.Fatalf("unexpected sort/order: %+v", pagination)
	}
}

func TestParsePaginationValidation(t *testing.T) {
	query := url.Values{
		"page":      {"zero"},
		"page_size": {"0"},
		"sort":      {"unknown"},
		"order":     {"sideways"},
	}

	_, fields := ParsePagination(query, PaginationOptions{
		AllowedSorts: []string{"created_at", "name"},
		DefaultSort:  "created_at",
	})

	for _, field := range []string{"page", "page_size", "sort", "order"} {
		if _, ok := fields[field]; !ok {
			t.Fatalf("expected validation field %q in %v", field, fields)
		}
	}
}
