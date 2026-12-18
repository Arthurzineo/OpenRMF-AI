package reports

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PendingEvidenceSnapshotRepository resolves required profile items and their
// evidence in one PostgreSQL statement instead of one query per profile item.
type PendingEvidenceSnapshotRepository struct{ pool *pgxpool.Pool }

func NewPendingEvidenceSnapshotRepository(pool *pgxpool.Pool) *PendingEvidenceSnapshotRepository {
	return &PendingEvidenceSnapshotRepository{pool: pool}
}

func (r *PendingEvidenceSnapshotRepository) Read(ctx context.Context, orgID uuid.UUID) ([]map[string]any, error) {
	if r == nil || r.pool == nil {
		return nil, errors.New("pending evidence snapshot repository unavailable")
	}
	const query = `SELECT ` + profileItemJSONProjection + `,
		COALESCE(e.items,'[]'::jsonb), COALESCE(e.approved,false), (SUM(e.evidence_count) OVER ())::bigint
		FROM (
		 SELECT * FROM profile_items WHERE organization_id=$1 AND evidence_required=true
		 ORDER BY CASE function WHEN 'govern' THEN 1 WHEN 'map' THEN 2 WHEN 'measure' THEN 3 ELSE 4 END,title,id
		 LIMIT $2
		) p
		LEFT JOIN LATERAL (
		 SELECT jsonb_agg(` + evidenceJSONProjection + ` ORDER BY e.created_at DESC,e.id DESC) AS items,
			bool_or(e.review_status='approved') AS approved, count(*) AS evidence_count
		 FROM (
			SELECT * FROM evidences e WHERE e.organization_id=p.organization_id
			AND e.related_entity_type='profile_item' AND e.related_entity_id=p.id
			ORDER BY e.created_at DESC,e.id DESC LIMIT $2
		 ) e
		) e ON true
		ORDER BY CASE p.function WHEN 'govern' THEN 1 WHEN 'map' THEN 2 WHEN 'measure' THEN 3 ELSE 4 END,p.title,p.id`
	rows, err := r.pool.Query(ctx, query, orgID, maxReportSnapshotRows+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]map[string]any, 0)
	profileCount, bytesRead := 0, 0
	for rows.Next() {
		profileCount++
		var profileJSON, evidenceJSON []byte
		var approved bool
		var evidenceCount int64
		if err := rows.Scan(&profileJSON, &evidenceJSON, &approved, &evidenceCount); err != nil {
			return nil, err
		}
		if profileCount > maxReportSnapshotRows || evidenceCount > maxReportSnapshotRows {
			return nil, fmt.Errorf("%w: pending evidence exceeds %d profile or evidence rows", ErrIncompleteReport, maxReportSnapshotRows)
		}
		bytesRead += len(profileJSON) + len(evidenceJSON)
		if bytesRead > maxReportSnapshotBytes {
			return nil, fmt.Errorf("%w: pending evidence exceeds %d source bytes", ErrIncompleteReport, maxReportSnapshotBytes)
		}
		if approved {
			continue
		}
		var profile map[string]any
		var evidence []map[string]any
		if err := json.Unmarshal(profileJSON, &profile); err != nil {
			return nil, err
		}
		if err := json.Unmarshal(evidenceJSON, &evidence); err != nil {
			return nil, err
		}
		result = append(result, map[string]any{"profile_item": profile, "evidences": evidence})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}
