package server

import (
	"net/url"
	"strconv"
	"strings"
)

const (
	DefaultPage     = 1
	DefaultPageSize = 20
	MaxPageSize     = 100
	DefaultOrder    = "desc"
)

type PaginationOptions struct {
	AllowedSorts []string
	DefaultSort  string
	DefaultOrder string
}

type Pagination struct {
	Page     int
	PageSize int
	Sort     string
	Order    string
}

type PaginationMeta struct {
	Page       int `json:"page"`
	PageSize   int `json:"page_size"`
	Total      int `json:"total"`
	TotalPages int `json:"total_pages"`
}

func ParsePagination(query url.Values, options PaginationOptions) (Pagination, map[string][]string) {
	errs := make(map[string][]string)
	page := parsePositiveInt(errs, "page", query.Get("page"), DefaultPage)
	pageSize := parsePositiveInt(errs, "page_size", query.Get("page_size"), DefaultPageSize)
	if pageSize > MaxPageSize {
		pageSize = MaxPageSize
	}

	order := strings.ToLower(strings.TrimSpace(query.Get("order")))
	if order == "" {
		order = options.DefaultOrder
	}
	if order == "" {
		order = DefaultOrder
	}
	if order != "asc" && order != "desc" {
		addPaginationError(errs, "order", "order must be one of asc, desc")
	}

	sort := strings.TrimSpace(query.Get("sort"))
	if sort == "" {
		sort = options.DefaultSort
	}
	if sort != "" && !contains(options.AllowedSorts, sort) {
		addPaginationError(errs, "sort", "sort must be one of "+strings.Join(options.AllowedSorts, ", "))
	}

	if len(errs) > 0 {
		return Pagination{Page: page, PageSize: pageSize, Sort: sort, Order: order}, errs
	}
	return Pagination{Page: page, PageSize: pageSize, Sort: sort, Order: order}, nil
}

func NewPaginationMeta(page, pageSize, total int) PaginationMeta {
	if page < 1 {
		page = DefaultPage
	}
	if pageSize < 1 {
		pageSize = DefaultPageSize
	}
	if pageSize > MaxPageSize {
		pageSize = MaxPageSize
	}
	return PaginationMeta{
		Page:       page,
		PageSize:   pageSize,
		Total:      total,
		TotalPages: TotalPages(total, pageSize),
	}
}

func TotalPages(total, pageSize int) int {
	if total == 0 || pageSize == 0 {
		return 0
	}
	return (total + pageSize - 1) / pageSize
}

func parsePositiveInt(errs map[string][]string, field, value string, fallback int) int {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return fallback
	}
	parsed, err := strconv.Atoi(trimmed)
	if err != nil || parsed < 1 {
		addPaginationError(errs, field, field+" must be an integer greater than or equal to 1")
		return fallback
	}
	return parsed
}

func contains(values []string, expected string) bool {
	for _, value := range values {
		if value == expected {
			return true
		}
	}
	return false
}

func addPaginationError(errs map[string][]string, field, message string) {
	errs[field] = append(errs[field], message)
}
