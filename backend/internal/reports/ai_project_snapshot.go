package reports

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AIProjectSnapshotRepository builds the whole project report from one
// repeatable-read snapshot. Query count stays constant as the project grows.
type AIProjectSnapshotRepository struct{ pool *pgxpool.Pool }

func NewAIProjectSnapshotRepository(pool *pgxpool.Pool) *AIProjectSnapshotRepository {
	return &AIProjectSnapshotRepository{pool: pool}
}

func (r *AIProjectSnapshotRepository) Read(ctx context.Context, orgID, projectID uuid.UUID) (map[string]any, error) {
	if r == nil || r.pool == nil {
		return nil, errors.New("AI project snapshot repository unavailable")
	}
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	bytesRead := 0
	project, err := snapshotOne(ctx, tx, &bytesRead,
		`SELECT `+projectJSONProjection+` FROM ai_projects p WHERE p.organization_id=$1 AND p.id=$2`, orgID, projectID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	assessment, err := snapshotOne(ctx, tx, &bytesRead,
		`SELECT `+mapAssessmentJSONProjection+` FROM map_assessments m WHERE m.organization_id=$1 AND m.project_id=$2 AND m.status!='replaced'
		 ORDER BY m.created_at DESC,m.id DESC LIMIT 1`, orgID, projectID)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	var assessmentID uuid.UUID
	if assessment != nil {
		assessmentID, err = uuid.Parse(assessment["id"].(string))
		if err != nil {
			return nil, err
		}
	}

	risks, err := snapshotMany(ctx, tx, &bytesRead,
		`SELECT `+riskJSONProjection+` FROM risks r WHERE r.organization_id=$1 AND r.project_id=$2
		 ORDER BY r.created_at DESC,r.id DESC LIMIT $3`, orgID, projectID, maxReportSnapshotRows+1)
	if err != nil {
		return nil, err
	}
	actions, err := snapshotMany(ctx, tx, &bytesRead,
		`SELECT `+managementActionJSONProjection+`
		 FROM management_actions a JOIN risks r ON r.id=a.risk_id AND r.organization_id=a.organization_id
		 WHERE a.organization_id=$1 AND r.project_id=$2 ORDER BY a.risk_id,a.created_at DESC,a.id DESC LIMIT $3`,
		orgID, projectID, maxReportSnapshotRows+1)
	if err != nil {
		return nil, err
	}

	riskByID := make(map[string]map[string]any, len(risks))
	riskIDs := make([]uuid.UUID, 0, len(risks))
	actionIDs := make([]uuid.UUID, 0, len(actions))
	actionsByRisk := make(map[string][]map[string]any, len(risks))
	for _, risk := range risks {
		id, err := uuid.Parse(risk["id"].(string))
		if err != nil {
			return nil, err
		}
		riskIDs = append(riskIDs, id)
		riskByID[id.String()] = risk
		actionsByRisk[id.String()] = []map[string]any{}
	}
	for _, action := range actions {
		id, err := uuid.Parse(action["id"].(string))
		if err != nil {
			return nil, err
		}
		actionIDs = append(actionIDs, id)
		riskID := action["risk_id"].(string)
		if _, ok := riskByID[riskID]; !ok {
			return nil, fmt.Errorf("%w: action without project risk", ErrIncompleteReport)
		}
		actionsByRisk[riskID] = append(actionsByRisk[riskID], action)
	}

	evidence, err := snapshotMany(ctx, tx, &bytesRead,
		`SELECT `+evidenceJSONProjection+` FROM evidences e WHERE e.organization_id=$1 AND (
		 (e.related_entity_type='project' AND e.related_entity_id=$2)
		 OR (e.related_entity_type='map_assessment' AND e.related_entity_id=$3)
		 OR (e.related_entity_type='risk' AND e.related_entity_id=ANY($4::uuid[]))
		 OR (e.related_entity_type='management_action' AND e.related_entity_id=ANY($5::uuid[])))
		 ORDER BY e.related_entity_type,e.related_entity_id,e.created_at DESC,e.id DESC LIMIT $6`,
		orgID, projectID, assessmentID, riskIDs, actionIDs, maxReportSnapshotRows+1)
	if err != nil {
		return nil, err
	}

	evidenceGroups := make([]map[string]any, 0, 2+len(risks)+len(actions))
	groupByKey := make(map[string]map[string]any, 2+len(risks)+len(actions))
	addGroup := func(kind string, id uuid.UUID) {
		group := map[string]any{"related_entity_type": kind, "related_entity_id": id, "items": []map[string]any{}}
		evidenceGroups = append(evidenceGroups, group)
		groupByKey[kind+":"+id.String()] = group
	}
	addGroup("project", projectID)
	if assessment != nil {
		addGroup("map_assessment", assessmentID)
	}
	for _, risk := range risks {
		id, _ := uuid.Parse(risk["id"].(string))
		risk["management_actions"] = actionsByRisk[id.String()]
		addGroup("risk", id)
		for _, action := range actionsByRisk[id.String()] {
			actionID, _ := uuid.Parse(action["id"].(string))
			addGroup("management_action", actionID)
		}
	}
	for _, item := range evidence {
		key := item["related_entity_type"].(string) + ":" + item["related_entity_id"].(string)
		group, ok := groupByKey[key]
		if !ok {
			return nil, fmt.Errorf("%w: evidence outside project scope", ErrIncompleteReport)
		}
		group["items"] = append(group["items"].([]map[string]any), item)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return map[string]any{"type": string(ReportTypeAIProject), "project": project,
		"map_assessment": assessment, "risks": risks, "evidences": evidenceGroups}, nil
}

func snapshotOne(ctx context.Context, tx pgx.Tx, bytesRead *int, query string, args ...any) (map[string]any, error) {
	var payload []byte
	if err := tx.QueryRow(ctx, query, args...).Scan(&payload); err != nil {
		return nil, err
	}
	return decodeSnapshotObject(payload, bytesRead)
}

func snapshotMany(ctx context.Context, tx pgx.Tx, bytesRead *int, query string, args ...any) ([]map[string]any, error) {
	rows, err := tx.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]map[string]any, 0)
	for rows.Next() {
		if len(result) >= maxReportSnapshotRows {
			return nil, fmt.Errorf("%w: AI project report exceeds %d source rows", ErrIncompleteReport, maxReportSnapshotRows)
		}
		var payload []byte
		if err := rows.Scan(&payload); err != nil {
			return nil, err
		}
		item, err := decodeSnapshotObject(payload, bytesRead)
		if err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func decodeSnapshotObject(payload []byte, bytesRead *int) (map[string]any, error) {
	*bytesRead += len(payload)
	if *bytesRead > maxReportSnapshotBytes {
		return nil, fmt.Errorf("%w: AI project report exceeds %d source bytes", ErrIncompleteReport, maxReportSnapshotBytes)
	}
	var item map[string]any
	if err := json.Unmarshal(payload, &item); err != nil {
		return nil, err
	}
	return item, nil
}
