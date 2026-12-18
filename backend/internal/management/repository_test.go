package management

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type fakeRepositoryDB struct {
	queryRows []pgx.Row
	rows      []pgx.Rows
	execTag   pgconn.CommandTag
	execErr   error
	queries   []string
	args      [][]any
}

func (f *fakeRepositoryDB) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	f.queries = append(f.queries, sql)
	f.args = append(f.args, args)
	if len(f.queryRows) == 0 {
		return fakeRow{err: pgx.ErrNoRows}
	}
	row := f.queryRows[0]
	f.queryRows = f.queryRows[1:]
	return row
}

func (f *fakeRepositoryDB) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	f.queries = append(f.queries, sql)
	f.args = append(f.args, args)
	if len(f.rows) == 0 {
		return &fakeRows{}, nil
	}
	rows := f.rows[0]
	f.rows = f.rows[1:]
	return rows, nil
}

func (f *fakeRepositoryDB) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	f.queries = append(f.queries, sql)
	f.args = append(f.args, args)
	return f.execTag, f.execErr
}

type fakeRow struct {
	values []any
	err    error
}

func (r fakeRow) Scan(dest ...any) error {
	if r.err != nil {
		return r.err
	}
	return assignScanValues(dest, r.values)
}

type fakeRows struct {
	rows   [][]any
	index  int
	err    error
	closed bool
}

func (r *fakeRows) Close() {
	r.closed = true
}

func (r *fakeRows) Err() error {
	return r.err
}

func (r *fakeRows) CommandTag() pgconn.CommandTag {
	return pgconn.NewCommandTag("SELECT 0")
}

func (r *fakeRows) FieldDescriptions() []pgconn.FieldDescription {
	return nil
}

func (r *fakeRows) Next() bool {
	if r.index >= len(r.rows) {
		r.closed = true
		return false
	}
	r.index++
	return true
}

func (r *fakeRows) Scan(dest ...any) error {
	if r.index == 0 || r.index > len(r.rows) {
		return errors.New("scan without current row")
	}
	return assignScanValues(dest, r.rows[r.index-1])
}

func (r *fakeRows) Values() ([]any, error) {
	if r.index == 0 || r.index > len(r.rows) {
		return nil, errors.New("values without current row")
	}
	return r.rows[r.index-1], nil
}

func (r *fakeRows) RawValues() [][]byte {
	return nil
}

func (r *fakeRows) Conn() *pgx.Conn {
	return nil
}

func assignScanValues(dest []any, values []any) error {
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

func TestRepositoryCRUDQueries(t *testing.T) {
	orgID := uuid.New()
	actionID := uuid.New()
	riskID := uuid.New()
	ownerID := uuid.New()
	now := time.Date(2026, 5, 19, 12, 0, 0, 0, time.UTC)
	decision := TreatmentDecisionMitigate
	priority := PriorityHigh
	item := &ManagementAction{
		ID:                actionID,
		OrganizationID:    orgID,
		RiskID:            &riskID,
		Title:             "repo action",
		TreatmentDecision: &decision,
		OwnerUserID:       &ownerID,
		Priority:          &priority,
		Status:            StatusNew,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	db := &fakeRepositoryDB{
		queryRows: []pgx.Row{
			fakeRow{values: managementRow(item)},
			fakeRow{values: managementRow(item)},
			fakeRow{values: managementRow(item)},
		},
		execTag: pgconn.NewCommandTag("DELETE 1"),
	}
	repo := &Repository{pool: db}

	created, err := repo.Create(context.Background(), item)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if created.ID != actionID || created.RiskID == nil || *created.RiskID != riskID {
		t.Fatalf("Create() = %#v", created)
	}
	if !strings.Contains(db.queries[0], "INSERT INTO management_actions") {
		t.Fatalf("Create query = %q", db.queries[0])
	}

	got, err := repo.GetByID(context.Background(), orgID, actionID)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}
	if got.ID != actionID {
		t.Fatalf("GetByID() id = %s, want %s", got.ID, actionID)
	}

	title := "updated"
	status := string(StatusUnderReview)
	updated, err := repo.Update(context.Background(), orgID, actionID, UpdatePatch{
		Title:     &title,
		Status:    &status,
		TargetSet: true,
		RiskID:    &riskID,
	})
	if err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if updated.ID != actionID {
		t.Fatalf("Update() id = %s, want %s", updated.ID, actionID)
	}
	if !strings.Contains(db.queries[2], "risk_id = $3") || !strings.Contains(db.queries[2], "profile_item_id = $4") || !strings.Contains(db.queries[2], "title = $5") || !strings.Contains(db.queries[2], "status = $6") {
		t.Fatalf("Update query = %q", db.queries[2])
	}

	if err := repo.Delete(context.Background(), orgID, actionID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if !strings.Contains(db.queries[3], "DELETE FROM management_actions") {
		t.Fatalf("Delete query = %q", db.queries[3])
	}
}

func TestRepositoryListAndKanbanQueries(t *testing.T) {
	orgID := uuid.New()
	actionID := uuid.New()
	riskID := uuid.New()
	profileItemID := uuid.New()
	ownerID := uuid.New()
	priority := PriorityCritical
	status := StatusClosed
	item := &ManagementAction{
		ID:             actionID,
		OrganizationID: orgID,
		RiskID:         &riskID,
		ProfileItemID:  nil,
		Title:          "repo list action",
		OwnerUserID:    &ownerID,
		Priority:       &priority,
		Status:         status,
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
	}
	db := &fakeRepositoryDB{
		queryRows: []pgx.Row{fakeRow{values: []any{1}}},
		rows: []pgx.Rows{
			&fakeRows{rows: [][]any{managementRow(item)}},
			&fakeRows{rows: [][]any{managementRow(item)}},
		},
	}
	repo := &Repository{pool: db}
	statusFilter := string(StatusClosed)
	priorityFilter := string(PriorityCritical)

	listed, total, err := repo.List(context.Background(), orgID, ListFilters{
		Status:        &statusFilter,
		OwnerUserID:   &ownerID,
		Priority:      &priorityFilter,
		RiskID:        &riskID,
		ProfileItemID: &profileItemID,
		Page:          2,
		PageSize:      10,
	})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if total != 1 || len(listed) != 1 || listed[0].ID != actionID {
		t.Fatalf("List() = %#v total=%d", listed, total)
	}
	if !strings.Contains(db.queries[0], "count(*)") || !strings.Contains(db.queries[1], "LIMIT $7 OFFSET $8") {
		t.Fatalf("List queries = %#v", db.queries)
	}

	boardItems, err := repo.Kanban(context.Background(), orgID, KanbanFilters{OwnerUserID: &ownerID, RiskID: &riskID, Priority: &priorityFilter})
	if err != nil {
		t.Fatalf("Kanban() error = %v", err)
	}
	if len(boardItems) != 1 || boardItems[0].ID != actionID {
		t.Fatalf("Kanban() = %#v", boardItems)
	}
	if !strings.Contains(db.queries[2], "owner_user_id = $2") || !strings.Contains(db.queries[2], "risk_id = $3") || !strings.Contains(db.queries[2], "priority = $4") {
		t.Fatalf("Kanban query = %q", db.queries[2])
	}
}

func TestRepositoryErrorsAndRowScanning(t *testing.T) {
	repo := &Repository{pool: &fakeRepositoryDB{
		queryRows: []pgx.Row{fakeRow{err: pgx.ErrNoRows}},
		execTag:   pgconn.NewCommandTag("DELETE 0"),
	}}
	if _, err := repo.GetByID(context.Background(), uuid.New(), uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetByID() error = %v, want ErrNotFound", err)
	}
	if err := repo.Delete(context.Background(), uuid.New(), uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Delete() error = %v, want ErrNotFound", err)
	}
	if !errors.Is(translateRepositoryError(pgx.ErrNoRows), ErrNotFound) {
		t.Fatal("translateRepositoryError(pgx.ErrNoRows) should return ErrNotFound")
	}
	boom := errors.New("boom")
	if translateRepositoryError(boom) != boom {
		t.Fatal("translateRepositoryError(non-pgx) should preserve error")
	}

	if NewRepository(nil) == nil {
		t.Fatal("NewRepository(nil) should return repository")
	}
}

func managementRow(item *ManagementAction) []any {
	var treatment sql.NullString
	if item.TreatmentDecision != nil {
		treatment = sql.NullString{String: string(*item.TreatmentDecision), Valid: true}
	}
	var priority sql.NullString
	if item.Priority != nil {
		priority = sql.NullString{String: string(*item.Priority), Valid: true}
	}
	return []any{
		item.ID,
		item.OrganizationID,
		item.RiskID,
		item.ProfileItemID,
		item.Title,
		item.Description,
		treatment,
		item.OwnerUserID,
		item.DueDate,
		priority,
		string(item.Status),
		item.ExpectedEvidence,
		item.ResidualRiskNotes,
		item.CreatedAt,
		item.UpdatedAt,
	}
}
