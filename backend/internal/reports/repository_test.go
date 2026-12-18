package reports

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type reportsRepositoryDBFake struct {
	queryRows []pgx.Row
	rows      []pgx.Rows
	queries   []string
	args      [][]any
}

func (f *reportsRepositoryDBFake) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	f.queries = append(f.queries, sql)
	f.args = append(f.args, args)
	if len(f.queryRows) == 0 {
		return reportsFakeRow{err: pgx.ErrNoRows}
	}
	row := f.queryRows[0]
	f.queryRows = f.queryRows[1:]
	return row
}

func (f *reportsRepositoryDBFake) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	f.queries = append(f.queries, sql)
	f.args = append(f.args, args)
	if len(f.rows) == 0 {
		return &reportsFakeRows{}, nil
	}
	rows := f.rows[0]
	f.rows = f.rows[1:]
	return rows, nil
}

func (f *reportsRepositoryDBFake) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	f.queries = append(f.queries, sql)
	f.args = append(f.args, args)
	return pgconn.NewCommandTag("UPDATE 0"), nil
}

type reportsFakeRow struct {
	values []any
	err    error
}

func (r reportsFakeRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	return reportsAssignScanValues(dest, r.values)
}

type reportsFakeRows struct {
	rows  [][]any
	index int
	err   error
}

func (r *reportsFakeRows) Close() {}

func (r *reportsFakeRows) Err() error { return r.err }

func (r *reportsFakeRows) CommandTag() pgconn.CommandTag { return pgconn.NewCommandTag("SELECT 0") }

func (r *reportsFakeRows) FieldDescriptions() []pgconn.FieldDescription { return nil }

func (r *reportsFakeRows) Next() bool {
	if r.index >= len(r.rows) {
		return false
	}
	r.index++
	return true
}

func (r *reportsFakeRows) Scan(dest ...any) error {
	if r.index == 0 || r.index > len(r.rows) {
		return errors.New("scan without current row")
	}
	return reportsAssignScanValues(dest, r.rows[r.index-1])
}

func (r *reportsFakeRows) Values() ([]any, error) {
	if r.index == 0 || r.index > len(r.rows) {
		return nil, errors.New("values without current row")
	}
	return r.rows[r.index-1], nil
}

func (r *reportsFakeRows) RawValues() [][]byte { return nil }

func (r *reportsFakeRows) Conn() *pgx.Conn { return nil }

func reportsAssignScanValues(dest []any, values []any) error {
	if len(dest) != len(values) {
		return errors.New("scan destination count mismatch")
	}
	for i, value := range values {
		target := reflect.ValueOf(dest[i])
		if target.Kind() != reflect.Pointer || target.IsNil() {
			return errors.New("scan destination must be non-nil pointer")
		}
		elem := target.Elem()
		if value == nil {
			elem.Set(reflect.Zero(elem.Type()))
			continue
		}
		source := reflect.ValueOf(value)
		if source.Type().AssignableTo(elem.Type()) {
			elem.Set(source)
			continue
		}
		if source.Type().ConvertibleTo(elem.Type()) {
			elem.Set(source.Convert(elem.Type()))
			continue
		}
		return errors.New("scan value is not assignable")
	}
	return nil
}

func TestRepositoryCreateListAndGet(t *testing.T) {
	orgID := uuid.New()
	reportID := uuid.New()
	userID := uuid.New()
	description := "seed report"
	now := time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)
	report := &Report{
		ID:             reportID,
		OrganizationID: orgID,
		Type:           ReportTypeRiskRegister,
		Name:           "Risk register",
		Description:    &description,
		Parameters:     json.RawMessage(`{"status":"open"}`),
		Content:        json.RawMessage(`{"risks":[]}`),
		GeneratedBy:    &userID,
		GeneratedAt:    now,
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	db := &reportsRepositoryDBFake{
		queryRows: []pgx.Row{
			reportsFakeRow{values: reportRow(report)},
			reportsFakeRow{values: []any{1}},
			reportsFakeRow{values: reportRow(report)},
		},
		rows: []pgx.Rows{&reportsFakeRows{rows: [][]any{reportRow(report)}}},
	}
	repo := &Repository{pool: db}

	created, err := repo.Create(context.Background(), report)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if created.ID != reportID || created.Description == nil || *created.Description != description {
		t.Fatalf("Create() = %#v", created)
	}
	if !strings.Contains(db.queries[0], "INSERT INTO reports") {
		t.Fatalf("Create query = %q", db.queries[0])
	}

	typeFilter := string(ReportTypeRiskRegister)
	listed, total, err := repo.List(context.Background(), orgID, ListFilters{Type: &typeFilter, Page: 2, PageSize: 10})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if total != 1 || len(listed) != 1 || listed[0].ID != reportID {
		t.Fatalf("List() = %#v total=%d", listed, total)
	}
	if !strings.Contains(db.queries[1], "count(*)") || !strings.Contains(db.queries[2], "LIMIT $3 OFFSET $4") {
		t.Fatalf("List queries = %#v", db.queries)
	}

	got, err := repo.GetByID(context.Background(), orgID, reportID)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}
	if got.ID != reportID || got.Type != ReportTypeRiskRegister {
		t.Fatalf("GetByID() = %#v", got)
	}
}

func TestRepositoryErrorsAndScanDefaults(t *testing.T) {
	repo := &Repository{pool: &reportsRepositoryDBFake{queryRows: []pgx.Row{reportsFakeRow{err: pgx.ErrNoRows}}}}
	if _, err := repo.GetByID(context.Background(), uuid.New(), uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetByID() error = %v, want ErrNotFound", err)
	}
	boom := errors.New("boom")
	if translateRepositoryError(boom) != boom {
		t.Fatal("translateRepositoryError(non-pgx) should preserve error")
	}
	if _, err := scanReport(reportsFakeRow{err: boom}); err != boom {
		t.Fatalf("scanReport() error = %v, want boom", err)
	}
	if NewRepository(nil) == nil {
		t.Fatal("NewRepository(nil) should return repository")
	}

	now := time.Now().UTC()
	report, err := scanReport(reportsFakeRow{values: reportRow(&Report{
		ID:             uuid.New(),
		OrganizationID: uuid.New(),
		Type:           ReportTypePendingEvidence,
		Name:           "Empty params",
		Content:        json.RawMessage(`{"items":[]}`),
		GeneratedAt:    now,
		CreatedAt:      now,
		UpdatedAt:      now,
	})})
	if err != nil {
		t.Fatalf("scanReport() error = %v", err)
	}
	if string(report.Parameters) != "{}" {
		t.Fatalf("Parameters = %s, want {}", report.Parameters)
	}
}

func reportRow(report *Report) []any {
	return []any{
		report.ID,
		report.OrganizationID,
		string(report.Type),
		report.Name,
		report.Description,
		[]byte(report.Parameters),
		[]byte(report.Content),
		report.GeneratedBy,
		report.GeneratedAt,
		report.CreatedAt,
		report.UpdatedAt,
	}
}
