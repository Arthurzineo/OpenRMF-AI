//go:build integration

package builders

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/database"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/evidences"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizational_profile"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/reports"
)

func TestPendingEvidenceSnapshotIncludesMoreThanTenThousandItemsAndIsolatesTenant(t *testing.T) {
	ctx := context.Background()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://openrmf:openrmf@localhost:5433/openrmf_ai?sslmode=disable"
	}
	if err := database.Up(ctx, url, filepath.Join("..", "..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	pool, err := database.New(ctx, url, database.WithMaxConns(4))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	orgID, foreignOrgID := uuid.New(), uuid.New()
	for _, id := range []uuid.UUID{orgID, foreignOrgID} {
		if _, err := pool.Exec(ctx, `INSERT INTO organizations (id,name) VALUES ($1,'pending evidence snapshot')`, id); err != nil {
			t.Fatal(err)
		}
		defer func(id uuid.UUID) { _, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, id) }(id)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO profile_items (organization_id,function,title,evidence_required)
		SELECT $1,'measure','item-'||n::text,true FROM generate_series(1,10001) n`, orgID); err != nil {
		t.Fatal(err)
	}
	var approvedID, rejectedID uuid.UUID
	if err := pool.QueryRow(ctx, `SELECT id FROM profile_items WHERE organization_id=$1 AND title='item-1'`, orgID).Scan(&approvedID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT id FROM profile_items WHERE organization_id=$1 AND title='item-2'`, orgID).Scan(&rejectedID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO evidences (organization_id,related_entity_type,related_entity_id,evidence_type,url,review_status)
		VALUES ($1,'profile_item',$2,'link','https://example.invalid/approved','approved'),
		($1,'profile_item',$3,'link','https://example.invalid/rejected','rejected'),
		($4,'profile_item',$3,'link','https://example.invalid/foreign','approved')`, orgID, approvedID, rejectedID, foreignOrgID); err != nil {
		t.Fatal(err)
	}
	builder := PendingEvidenceBuilder{Snapshot: reports.NewPendingEvidenceSnapshotRepository(pool)}
	content, err := builder.Build(ctx, orgID, nil)
	if err != nil {
		t.Fatal(err)
	}
	items := content["items"].([]map[string]any)
	if len(items) != 10000 || content["total"] != 10000 {
		t.Fatalf("items=%d total=%v; want 10000", len(items), content["total"])
	}
	for _, row := range items {
		id := row["profile_item"].(map[string]any)["id"]
		if id == approvedID.String() {
			t.Fatal("approved item included")
		}
		if id != rejectedID.String() {
			continue
		}
		evidence := row["evidences"].([]map[string]any)
		if len(evidence) != 1 || evidence[0]["url"] != "https://example.invalid/rejected" {
			t.Fatalf("evidence=%#v", evidence)
		}
	}
}

func TestPendingEvidenceSnapshotRejectsOversizedSourceWithoutPartialContent(t *testing.T) {
	ctx := context.Background()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://openrmf:openrmf@localhost:5433/openrmf_ai?sslmode=disable"
	}
	if err := database.Up(ctx, url, filepath.Join("..", "..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	pool, err := database.New(ctx, url, database.WithMaxConns(4))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	orgID := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO organizations (id,name) VALUES ($1,'oversized pending evidence')`, orgID); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID) }()
	var profileID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO profile_items (organization_id,function,title,evidence_required)
		VALUES ($1,'measure','Large evidence',true) RETURNING id`, orgID).Scan(&profileID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO evidences (organization_id,related_entity_type,related_entity_id,evidence_type,url,description,review_status)
		VALUES ($1,'profile_item',$2,'link','https://example.invalid',repeat('x',17<<20),'rejected')`, orgID, profileID); err != nil {
		t.Fatal(err)
	}
	content, err := (PendingEvidenceBuilder{Snapshot: reports.NewPendingEvidenceSnapshotRepository(pool)}).Build(ctx, orgID, nil)
	if content != nil || !errors.Is(err, reports.ErrIncompleteReport) {
		t.Fatalf("Build()=%#v,%v; want no partial content and ErrIncompleteReport", content, err)
	}
}

func TestPendingEvidenceSnapshotMatchesExistingReportContract(t *testing.T) {
	ctx := context.Background()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://openrmf:openrmf@localhost:5433/openrmf_ai?sslmode=disable"
	}
	if err := database.Up(ctx, url, filepath.Join("..", "..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	pool, err := database.New(ctx, url, database.WithMaxConns(4))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	orgID := uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO organizations (id,name) VALUES ($1,'pending contract')`, orgID); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id=$1`, orgID) }()
	var pendingID, approvedID uuid.UUID
	if err := pool.QueryRow(ctx, `INSERT INTO profile_items (organization_id,function,title,evidence_required,due_date)
		VALUES ($1,'map','A pending',true,'2026-10-31') RETURNING id`, orgID).Scan(&pendingID); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO profile_items (organization_id,function,title,evidence_required)
		VALUES ($1,'map','B approved',true) RETURNING id`, orgID).Scan(&approvedID); err != nil {
		t.Fatal(err)
	}
	for _, target := range []struct {
		id     uuid.UUID
		status string
	}{{pendingID, "rejected"}, {approvedID, "approved"}} {
		if _, err := pool.Exec(ctx, `INSERT INTO evidences (organization_id,related_entity_type,related_entity_id,evidence_type,url,review_status)
			VALUES ($1,'profile_item',$2,'link','https://example.invalid/evidence',$3)`, orgID, target.id, target.status); err != nil {
			t.Fatal(err)
		}
	}
	builder := PendingEvidenceBuilder{Profiles: organizational_profile.NewRepository(pool), Evidences: evidences.NewRepository(pool)}
	legacy, err := builder.Build(ctx, orgID, nil)
	if err != nil {
		t.Fatal(err)
	}
	builder.Snapshot = reports.NewPendingEvidenceSnapshotRepository(pool)
	actual, err := builder.Build(ctx, orgID, nil)
	if err != nil {
		t.Fatal(err)
	}
	oldJSON, err := json.Marshal(legacy)
	if err != nil {
		t.Fatal(err)
	}
	newJSON, err := json.Marshal(actual)
	if err != nil {
		t.Fatal(err)
	}
	var oldValue, newValue any
	if err := json.Unmarshal(oldJSON, &oldValue); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(newJSON, &newValue); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(normalizeReportTimestamps(oldValue), normalizeReportTimestamps(newValue)) {
		t.Fatalf("snapshot content differs from existing contract\nold=%s\nnew=%s", oldJSON, newJSON)
	}
}
