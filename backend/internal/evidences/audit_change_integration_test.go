//go:build integration

package evidences

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/database"
)

func TestEvidenceCreateAndReviewAuditIsAtomicAndMinimal(t *testing.T) {
	ctx := context.Background()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://openrmf:openrmf@localhost:5433/openrmf_ai?sslmode=disable"
	}
	if err := database.Up(ctx, url, filepath.Join("..", "..", "migrations")); err != nil {
		t.Fatal(err)
	}
	pool, err := database.New(ctx, url, database.WithMaxConns(4))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	orgID, actorID, evidenceID, relatedID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	if _, err := pool.Exec(ctx, `INSERT INTO organizations (id, name) VALUES ($1, 'evidence change audit test')`, orgID); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = pool.Exec(ctx, `DELETE FROM organizations WHERE id = $1`, orgID) }()
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, name, email, password_hash)
		VALUES ($1, 'Evidence reviewer', $2, 'test-hash')`, actorID, actorID.String()+"@example.invalid"); err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, actorID) }()

	if _, err := pool.Exec(ctx, `INSERT INTO evidences
		(id, organization_id, related_entity_type, related_entity_id, evidence_type,
		 url, description, review_status, uploaded_by)
		VALUES ($1, $2, 'project', $3, 'link',
		 'https://example.invalid/private?token=secret', 'private description', 'pending', $4)`,
		evidenceID, orgID, relatedID, actorID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE evidences SET review_status = 'approved', reviewed_by = $3,
		reviewed_at = now() WHERE organization_id = $1 AND id = $2`, orgID, evidenceID, actorID); err != nil {
		t.Fatal(err)
	}
	for _, item := range []struct {
		action string
		old    string
		new    string
	}{
		{"uploaded", "", "pending"},
		{"review_status_changed", "pending", "approved"},
	} {
		var count int
		var actor string
		var oldStatus, newStatus, source string
		var leaked bool
		if err := pool.QueryRow(ctx, `SELECT count(*), coalesce(max(user_id::text), ''),
			coalesce(max(old_value->>'review_status'), ''),
			coalesce(max(new_value->>'review_status'), ''),
			coalesce(max(metadata->>'source'), ''),
			coalesce(bool_or((coalesce(old_value::text, '') || coalesce(new_value::text, '') ||
			 coalesce(metadata::text, '')) LIKE '%private%'), false)
			FROM audit_logs WHERE organization_id = $1 AND entity_type = 'evidence'
			AND entity_id = $2 AND action = $3`, orgID, evidenceID, item.action).
			Scan(&count, &actor, &oldStatus, &newStatus, &source, &leaked); err != nil {
			t.Fatal(err)
		}
		if count != 1 || actor != actorID.String() || oldStatus != item.old || newStatus != item.new || source != "evidence_change_trigger" || leaked {
			t.Fatalf("%s audit = count:%d actor:%s old:%q new:%q source:%q leaked:%v",
				item.action, count, actor, oldStatus, newStatus, source, leaked)
		}
	}
	// Expiry is a system transition. The prior reviewer must not be presented
	// as the actor merely because reviewed_by remains on the evidence row.
	if _, err := pool.Exec(ctx, `UPDATE evidences SET review_status = 'expired'
		WHERE organization_id = $1 AND id = $2`, orgID, evidenceID); err != nil {
		t.Fatal(err)
	}
	var expiryActorIsNull bool
	if err := pool.QueryRow(ctx, `SELECT user_id IS NULL FROM audit_logs
		WHERE organization_id = $1 AND entity_type = 'evidence' AND entity_id = $2
		AND action = 'review_status_changed' AND new_value->>'review_status' = 'expired'`,
		orgID, evidenceID).Scan(&expiryActorIsNull); err != nil || !expiryActorIsNull {
		t.Fatalf("expiry attributed to prior reviewer: actor_null=%v, err=%v", expiryActorIsNull, err)
	}
}
