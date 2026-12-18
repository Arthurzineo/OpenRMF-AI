package evidences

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

func (f *fakeRepositoryDB) Begin(context.Context) (pgx.Tx, error) {
	return nil, errors.New("test database transaction not configured")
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
	evidenceID := uuid.New()
	relatedID := uuid.New()
	userID := uuid.New()
	reviewerID := uuid.New()
	now := time.Date(2026, 5, 19, 12, 0, 0, 0, time.UTC)
	item := &Evidence{
		ID:                evidenceID,
		OrganizationID:    orgID,
		RelatedEntityType: RelatedEntityTypeProject,
		RelatedEntityID:   relatedID,
		EvidenceType:      EvidenceTypeDocument,
		FilePath:          stringPointer("/tmp/evidence.pdf"),
		FileName:          stringPointer("evidence.pdf"),
		MimeType:          stringPointer("application/pdf"),
		FileSizeBytes:     int64Pointer(128),
		ReviewStatus:      ReviewStatusPending,
		UploadedBy:        &userID,
		CreatedAt:         now,
		UpdatedAt:         now,
	}
	approved := *item
	approved.ReviewStatus = ReviewStatusApproved
	approved.ReviewedBy = &reviewerID
	reviewedAt := now.Add(time.Hour)
	approved.ReviewedAt = &reviewedAt
	db := &fakeRepositoryDB{
		queryRows: []pgx.Row{
			fakeRow{values: evidenceRow(item)},
			fakeRow{values: evidenceRow(item)},
			fakeRow{values: evidenceRow(&approved)},
		},
		execTag: pgconn.NewCommandTag("UPDATE 2"),
	}
	repo := &Repository{pool: db}

	created, err := repo.Create(context.Background(), item)
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if created.ID != evidenceID || created.FileName == nil || *created.FileName != "evidence.pdf" {
		t.Fatalf("Create() = %#v", created)
	}
	if !strings.Contains(db.queries[0], "INSERT INTO evidences") {
		t.Fatalf("Create query = %q", db.queries[0])
	}

	got, err := repo.GetByID(context.Background(), orgID, evidenceID)
	if err != nil {
		t.Fatalf("GetByID() error = %v", err)
	}
	if got.ID != evidenceID {
		t.Fatalf("GetByID() id = %s, want %s", got.ID, evidenceID)
	}
	if !strings.Contains(db.queries[1], "organization_id = $1 AND id = $2") {
		t.Fatalf("GetByID query = %q", db.queries[1])
	}

	updated, err := repo.UpdateReviewStatus(context.Background(), orgID, evidenceID, ReviewStatusApproved, &reviewerID)
	if err != nil {
		t.Fatalf("UpdateReviewStatus() error = %v", err)
	}
	if updated.ReviewStatus != ReviewStatusApproved || updated.ReviewedBy == nil || *updated.ReviewedBy != reviewerID {
		t.Fatalf("UpdateReviewStatus() = %#v", updated)
	}
	if !strings.Contains(db.queries[2], "review_status = $3") || !strings.Contains(db.queries[2], "reviewed_by = $4") || !strings.Contains(db.queries[2], "reviewed_at = now()") {
		t.Fatalf("UpdateReviewStatus query = %q", db.queries[2])
	}

	count, err := repo.MarkExpired(context.Background())
	if err != nil {
		t.Fatalf("MarkExpired() error = %v", err)
	}
	if count != 2 || !strings.Contains(db.queries[3], "review_status = 'approved'") {
		t.Fatalf("MarkExpired() count=%d query=%q", count, db.queries[3])
	}

	count, err = repo.MarkExpiredForOrg(context.Background(), orgID)
	if err != nil {
		t.Fatalf("MarkExpiredForOrg() error = %v", err)
	}
	if count != 2 || !strings.Contains(db.queries[4], "organization_id = $1") {
		t.Fatalf("MarkExpiredForOrg() count=%d query=%q", count, db.queries[4])
	}
	if len(db.args[4]) != 1 || db.args[4][0] != orgID {
		t.Fatalf("MarkExpiredForOrg() args=%v, want organization %s", db.args[4], orgID)
	}
}

func TestRepositoryListQueries(t *testing.T) {
	orgID := uuid.New()
	relatedID := uuid.New()
	item := &Evidence{
		ID:                uuid.New(),
		OrganizationID:    orgID,
		RelatedEntityType: RelatedEntityTypeRisk,
		RelatedEntityID:   relatedID,
		EvidenceType:      EvidenceTypePolicy,
		FileName:          stringPointer("policy.pdf"),
		URL:               stringPointer("https://example.com/policy.pdf"),
		ReviewStatus:      ReviewStatusApproved,
		CreatedAt:         time.Now().UTC(),
		UpdatedAt:         time.Now().UTC(),
	}
	db := &fakeRepositoryDB{
		queryRows: []pgx.Row{fakeRow{values: []any{1}}},
		rows: []pgx.Rows{
			&fakeRows{rows: [][]any{evidenceRow(item)}},
			&fakeRows{rows: [][]any{evidenceRow(item)}},
		},
	}
	repo := &Repository{pool: db}
	evidenceType := string(EvidenceTypePolicy)
	reviewStatus := string(ReviewStatusApproved)
	relatedType := string(RelatedEntityTypeRisk)

	items, total, err := repo.List(context.Background(), orgID, ListFilters{
		EvidenceType:      &evidenceType,
		ReviewStatus:      &reviewStatus,
		RelatedEntityType: &relatedType,
		Page:              2,
		PageSize:          10,
	})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if total != 1 || len(items) != 1 || items[0].ID != item.ID {
		t.Fatalf("List() = %#v total=%d", items, total)
	}
	if !strings.Contains(db.queries[0], "count(*)") || !strings.Contains(db.queries[1], "LIMIT $5 OFFSET $6") {
		t.Fatalf("List queries = %#v", db.queries)
	}

	related, err := repo.ListByRelated(context.Background(), orgID, RelatedEntityTypeRisk, relatedID)
	if err != nil {
		t.Fatalf("ListByRelated() error = %v", err)
	}
	if len(related) != 1 || related[0].ID != item.ID {
		t.Fatalf("ListByRelated() = %#v", related)
	}
	if !strings.Contains(db.queries[2], "related_entity_type = $2 AND related_entity_id = $3") {
		t.Fatalf("ListByRelated query = %q", db.queries[2])
	}
}

func TestRepositoryErrorsAndScanning(t *testing.T) {
	repo := &Repository{pool: &fakeRepositoryDB{queryRows: []pgx.Row{fakeRow{err: pgx.ErrNoRows}}}}
	if _, err := repo.GetByID(context.Background(), uuid.New(), uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("GetByID() error = %v, want ErrNotFound", err)
	}
	if !errors.Is(translateRepositoryError(pgx.ErrNoRows), ErrNotFound) {
		t.Fatal("translateRepositoryError(pgx.ErrNoRows) should return ErrNotFound")
	}
	boom := errors.New("boom")
	if translateRepositoryError(boom) != boom {
		t.Fatal("translateRepositoryError(non-pgx) should preserve error")
	}
	if _, err := scanEvidence(fakeRow{err: boom}); err != boom {
		t.Fatalf("scanEvidence() error = %v, want boom", err)
	}
	if NewRepository(nil) == nil {
		t.Fatal("NewRepository(nil) should return repository")
	}
}

func evidenceRow(item *Evidence) []any {
	var filePath sql.NullString
	if item.FilePath != nil {
		filePath = sql.NullString{String: *item.FilePath, Valid: true}
	}
	var fileName sql.NullString
	if item.FileName != nil {
		fileName = sql.NullString{String: *item.FileName, Valid: true}
	}
	var mimeType sql.NullString
	if item.MimeType != nil {
		mimeType = sql.NullString{String: *item.MimeType, Valid: true}
	}
	var fileSize sql.NullInt64
	if item.FileSizeBytes != nil {
		fileSize = sql.NullInt64{Int64: *item.FileSizeBytes, Valid: true}
	}
	var url sql.NullString
	if item.URL != nil {
		url = sql.NullString{String: *item.URL, Valid: true}
	}
	var description sql.NullString
	if item.Description != nil {
		description = sql.NullString{String: *item.Description, Valid: true}
	}
	return []any{
		item.ID,
		item.OrganizationID,
		string(item.RelatedEntityType),
		item.RelatedEntityID,
		string(item.EvidenceType),
		filePath,
		fileName,
		mimeType,
		fileSize,
		url,
		description,
		item.ValidUntil,
		string(item.ReviewStatus),
		item.UploadedBy,
		item.ReviewedBy,
		item.ReviewedAt,
		item.CreatedAt,
		item.UpdatedAt,
	}
}

func int64Pointer(value int64) *int64 {
	return &value
}
