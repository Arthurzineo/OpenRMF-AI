package reports

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	maxReportSnapshotRows  = 50000
	maxReportSnapshotBytes = 16 << 20
	riskJSONProjection     = `jsonb_build_object(
			'id', r.id, 'organization_id', r.organization_id,
			'project_id', r.project_id, 'map_assessment_id', r.map_assessment_id,
			'title', r.title, 'description', r.description,
			'source', r.source, 'category', r.category,
			'cause', r.cause, 'consequence', r.consequence,
			'impact', r.impact, 'probability', r.probability,
			'severity', r.severity,
			'severity_label', CASE
				WHEN r.severity BETWEEN 1 AND 4 THEN 'low'
				WHEN r.severity BETWEEN 5 AND 9 THEN 'medium'
				WHEN r.severity BETWEEN 10 AND 16 THEN 'high'
				WHEN r.severity BETWEEN 17 AND 25 THEN 'critical'
				ELSE NULL END,
			'owner_user_id', r.owner_user_id, 'status', r.status,
			'treatment_decision', r.treatment_decision,
			'created_at', r.created_at, 'updated_at', r.updated_at
		)`
)

// RiskRegisterSnapshotRepository reads risk-register rows and their latest
// measurements from one PostgreSQL statement snapshot.
type RiskRegisterSnapshotRepository struct {
	pool *pgxpool.Pool
}

func NewRiskRegisterSnapshotRepository(pool *pgxpool.Pool) *RiskRegisterSnapshotRepository {
	return &RiskRegisterSnapshotRepository{pool: pool}
}

func (r *RiskRegisterSnapshotRepository) Read(ctx context.Context, orgID uuid.UUID) ([]map[string]any, error) {
	if r == nil || r.pool == nil {
		return nil, errors.New("risk register snapshot repository unavailable")
	}
	// One SQL statement gives risks and their latest measurements the same
	// PostgreSQL MVCC snapshot. The tenant predicate is applied to both tables;
	// a cross-tenant risk_id reference cannot surface another tenant's data.
	const query = `
		SELECT ` + riskJSONProjection + `,
		CASE WHEN m.id IS NULL THEN NULL ELSE jsonb_build_object(
			'id', m.id, 'organization_id', m.organization_id,
			'risk_id', m.risk_id,
			'inherent_impact', m.inherent_impact,
			'inherent_probability', m.inherent_probability,
			'inherent_score', m.inherent_score,
			'residual_impact', m.residual_impact,
			'residual_probability', m.residual_probability,
			'residual_score', m.residual_score,
			'confidence_level', m.confidence_level,
			'detectability', m.detectability,
			'existing_controls', m.existing_controls,
			'notes', m.notes, 'measured_by', m.measured_by,
			'created_at', m.created_at, 'updated_at', m.updated_at
		) END
		FROM risks r
		LEFT JOIN LATERAL (
			SELECT * FROM risk_measurements rm
			WHERE rm.organization_id = r.organization_id AND rm.risk_id = r.id
			ORDER BY rm.created_at DESC, rm.id DESC LIMIT 1
		) m ON true
		WHERE r.organization_id = $1
		ORDER BY r.created_at DESC, r.id DESC
		LIMIT $2`
	rows, err := r.pool.Query(ctx, query, orgID, maxReportSnapshotRows+1)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := make([]map[string]any, 0)
	bytesRead := 0
	for rows.Next() {
		var riskJSON, measurementJSON []byte
		if err := rows.Scan(&riskJSON, &measurementJSON); err != nil {
			return nil, err
		}
		if len(result) >= maxReportSnapshotRows {
			return nil, fmt.Errorf("%w: risk register exceeds %d rows", ErrIncompleteReport, maxReportSnapshotRows)
		}
		bytesRead += len(riskJSON) + len(measurementJSON)
		if bytesRead > maxReportSnapshotBytes {
			return nil, fmt.Errorf("%w: risk register exceeds %d bytes", ErrIncompleteReport, maxReportSnapshotBytes)
		}
		var risk map[string]any
		if err := json.Unmarshal(riskJSON, &risk); err != nil {
			return nil, fmt.Errorf("decode risk register row: %w", err)
		}
		if len(measurementJSON) > 0 {
			var measurement map[string]any
			if err := json.Unmarshal(measurementJSON, &measurement); err != nil {
				return nil, fmt.Errorf("decode risk register measurement: %w", err)
			}
			risk["latest_measurement"] = measurement
		} else {
			risk["latest_measurement"] = nil
		}
		result = append(result, risk)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}
