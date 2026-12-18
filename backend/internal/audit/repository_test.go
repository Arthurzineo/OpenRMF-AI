package audit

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

type auditRepositoryDBFake struct {
	queryRows []pgx.Row
	rows      []pgx.Rows
	execTag   pgconn.CommandTag
	execErr   error
	queries   []string
	args      [][]any
}

func (f *auditRepositoryDBFake) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	f.queries = append(f.queries, sql)
	f.args = append(f.args, args)
	return f.execTag, f.execErr
}

func (f *auditRepositoryDBFake) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	f.queries = append(f.queries, sql)
	f.args = append(f.args, args)
	if len(f.queryRows) == 0 {
		return auditFakeRow{err: pgx.ErrNoRows}
	}
	row := f.queryRows[0]
	f.queryRows = f.queryRows[1:]
	return row
}

func (f *auditRepositoryDBFake) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	f.queries = append(f.queries, sql)
	f.args = append(f.args, args)
	if len(f.rows) == 0 {
		return &auditFakeRows{}, nil
	}
	rows := f.rows[0]
	f.rows = f.rows[1:]
	return rows, nil
}

type auditFakeRow struct {
	values []any
	err    error
}

func (r auditFakeRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	return auditAssignScanValues(dest, r.values)
}

type auditFakeRows struct {
	rows  [][]any
	index int
	err   error
}

func (r *auditFakeRows) Close() {}

func (r *auditFakeRows) Err() error { return r.err }

func (r *auditFakeRows) CommandTag() pgconn.CommandTag { return pgconn.NewCommandTag("SELECT 0") }

func (r *auditFakeRows) FieldDescriptions() []pgconn.FieldDescription { return nil }

func (r *auditFakeRows) Next() bool {
	if r.index >= len(r.rows) {
		return false
	}
	r.index++
	return true
}

func (r *auditFakeRows) Scan(dest ...any) error {
	if r.index == 0 || r.index > len(r.rows) {
		return errors.New("scan without current row")
	}
	return auditAssignScanValues(dest, r.rows[r.index-1])
}

func (r *auditFakeRows) Values() ([]any, error) {
	if r.index == 0 || r.index > len(r.rows) {
		return nil, errors.New("values without current row")
	}
	return r.rows[r.index-1], nil
}

func (r *auditFakeRows) RawValues() [][]byte { return nil }

func (r *auditFakeRows) Conn() *pgx.Conn { return nil }

func auditAssignScanValues(dest []any, values []any) error {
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

func TestRepositoryCreateListAndRecentActivity(t *testing.T) {
	orgID := uuid.New()
	userID := uuid.New()
	entityID := uuid.New()
	now := time.Date(2026, 5, 20, 12, 0, 0, 0, time.UTC)
	item := AuditLog{
		ID:             uuid.New(),
		OrganizationID: orgID,
		UserID:         &userID,
		Action:         ActionUpdated,
		EntityType:     EntityRisk,
		EntityID:       &entityID,
		OldValue:       json.RawMessage(`{"status":"new"}`),
		NewValue:       json.RawMessage(`{"status":"measured"}`),
		Metadata:       json.RawMessage(`{"ip_address":"192.0.2.10"}`),
		CreatedAt:      now,
	}
	userName := "Ada Lovelace"
	db := &auditRepositoryDBFake{
		queryRows: []pgx.Row{auditFakeRow{values: []any{1}}},
		rows: []pgx.Rows{
			&auditFakeRows{rows: [][]any{auditLogRow(item)}},
			&auditFakeRows{rows: [][]any{{ActionCreated, EntityRisk, &entityID, &userName, now}}},
		},
	}
	repo := &repository{pool: db}

	if err := repo.Create(context.Background(), item); err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if !strings.Contains(db.queries[0], "INSERT INTO audit_logs") {
		t.Fatalf("Create query = %q", db.queries[0])
	}

	entityType := EntityRisk
	action := ActionUpdated
	listed, total, err := repo.List(context.Background(), orgID, ListFilters{
		EntityType: &entityType,
		EntityID:   &entityID,
		UserID:     &userID,
		Action:     &action,
		From:       &now,
		To:         &now,
		Page:       2,
		PageSize:   10,
	})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if total != 1 || len(listed) != 1 || listed[0].ID != item.ID {
		t.Fatalf("List() = %#v total=%d", listed, total)
	}
	if !strings.Contains(db.queries[1], "count(*)") || !strings.Contains(db.queries[2], "LIMIT $8 OFFSET $9") {
		t.Fatalf("List queries = %#v", db.queries)
	}

	activity, err := repo.RecentActivity(context.Background(), orgID, 99)
	if err != nil {
		t.Fatalf("RecentActivity() error = %v", err)
	}
	if len(activity) != 1 || activity[0].Action != "risk.created" || activity[0].UserName == nil || *activity[0].UserName != userName {
		t.Fatalf("RecentActivity() = %#v", activity)
	}
	if db.args[3][1] != 10 {
		t.Fatalf("RecentActivity limit arg = %v, want capped 10", db.args[3][1])
	}
}

func TestRepositoryHelpersAndScanErrors(t *testing.T) {
	if NewRepository(nil) == nil {
		t.Fatal("NewRepository(nil) should return repository")
	}
	if got := recentActivityAction("", ActionCreated); got != ActionCreated {
		t.Fatalf("recentActivityAction without entity = %q", got)
	}
	if got := recentActivityAction(EntityProject, ""); got != "" {
		t.Fatalf("recentActivityAction without action = %q", got)
	}
	boom := errors.New("boom")
	if _, err := scanAuditLog(auditFakeRow{err: boom}); err != boom {
		t.Fatalf("scanAuditLog() error = %v, want boom", err)
	}
}

func auditLogRow(item AuditLog) []any {
	return []any{
		item.ID,
		item.OrganizationID,
		item.UserID,
		item.Action,
		item.EntityType,
		item.EntityID,
		item.OldValue,
		item.NewValue,
		item.Metadata,
		item.CreatedAt,
	}
}
