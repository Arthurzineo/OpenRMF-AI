package reports

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// RiskTreatmentSnapshotRepository reads selected risks and their actions in
// one PostgreSQL statement so each report observes a consistent MVCC snapshot.
type RiskTreatmentSnapshotRepository struct {
	pool *pgxpool.Pool
}

func NewRiskTreatmentSnapshotRepository(pool *pgxpool.Pool) *RiskTreatmentSnapshotRepository {
	return &RiskTreatmentSnapshotRepository{pool: pool}
}

func (r *RiskTreatmentSnapshotRepository) Read(ctx context.Context, orgID uuid.UUID, statuses []string) ([]map[string]any, error) {
	if r == nil || r.pool == nil {
		return nil, errors.New("risk treatment snapshot repository unavailable")
	}
	// Both source scans are tenant-scoped. The indexed LATERAL action lookup
	// avoids a quadratic join when PostgreSQL has not analyzed a newly populated
	// organization. The extra row in each LIMIT detects overflow.
	const query = `WITH risk_scope AS MATERIALIZED (
		SELECT * FROM risks r
		WHERE r.organization_id = $1 AND r.status = ANY($2::text[])
		ORDER BY r.created_at DESC, r.id DESC
		LIMIT $3
	)
	SELECT ` + riskJSONProjection + `,
		COALESCE(aa.actions, '[]'::jsonb),
		SUM(aa.action_count::integer) OVER ()
	FROM risk_scope r
	LEFT JOIN LATERAL (
		SELECT count(*) AS action_count, jsonb_agg(jsonb_build_object(
			'id', a.id, 'organization_id', a.organization_id,
			'risk_id', a.risk_id, 'profile_item_id', a.profile_item_id,
			'title', a.title, 'description', a.description,
			'treatment_decision', a.treatment_decision,
			'owner_user_id', a.owner_user_id, 'due_date', CASE WHEN a.due_date IS NULL THEN NULL
			 ELSE to_char(a.due_date,'YYYY-MM-DD') || 'T00:00:00Z' END,
			'priority', a.priority, 'status', a.status,
			'expected_evidence', a.expected_evidence,
			'residual_risk_notes', a.residual_risk_notes,
			'created_at', a.created_at, 'updated_at', a.updated_at
		) ORDER BY a.created_at DESC, a.id DESC) AS actions
		FROM (
			SELECT * FROM management_actions a
			WHERE a.organization_id = r.organization_id AND a.risk_id = r.id
			ORDER BY a.created_at DESC, a.id DESC
			LIMIT $3
		) a
	) aa ON TRUE
	ORDER BY r.created_at DESC, r.id DESC`
	rows, err := r.pool.Query(ctx, query, orgID, statuses, maxReportSnapshotRows+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]map[string]any, 0)
	bytesRead := 0
	for rows.Next() {
		var riskJSON, actionsJSON []byte
		var actionCount int64
		if err := rows.Scan(&riskJSON, &actionsJSON, &actionCount); err != nil {
			return nil, err
		}
		if len(result) >= maxReportSnapshotRows || actionCount > maxReportSnapshotRows {
			return nil, fmt.Errorf("%w: treatment plan exceeds %d risks or actions", ErrIncompleteReport, maxReportSnapshotRows)
		}
		bytesRead += len(riskJSON) + len(actionsJSON)
		if bytesRead > maxReportSnapshotBytes {
			return nil, fmt.Errorf("%w: treatment plan exceeds %d bytes", ErrIncompleteReport, maxReportSnapshotBytes)
		}
		var risk map[string]any
		if err := json.Unmarshal(riskJSON, &risk); err != nil {
			return nil, fmt.Errorf("decode treatment risk: %w", err)
		}
		var actions []map[string]any
		if err := json.Unmarshal(actionsJSON, &actions); err != nil {
			return nil, fmt.Errorf("decode treatment actions: %w", err)
		}
		risk["management_actions"] = actions
		result = append(result, risk)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}
