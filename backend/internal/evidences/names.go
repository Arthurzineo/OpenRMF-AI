package evidences

import (
	"context"
	"strings"

	"github.com/google/uuid"
)

// Resolve one page in a single round trip. Neither the evidence IDs nor the
// polymorphic references alone establish ownership.
type pageNameResolver interface {
	PageNames(context.Context, uuid.UUID, []uuid.UUID) (map[uuid.UUID]string, error)
}

func (r *Repository) PageNames(ctx context.Context, orgID uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]string, error) {
	const q = `
 SELECT e.id, COALESCE(CASE e.related_entity_type
   WHEN 'profile_item' THEN (SELECT title FROM profile_items WHERE organization_id=$1 AND id=e.related_entity_id)
   WHEN 'governance_item' THEN (SELECT title FROM governance_items WHERE organization_id=$1 AND id=e.related_entity_id)
   WHEN 'project' THEN (SELECT name FROM ai_projects WHERE organization_id=$1 AND id=e.related_entity_id)
   WHEN 'map_assessment' THEN (SELECT p.name FROM map_assessments m JOIN ai_projects p
       ON p.id=m.project_id AND p.organization_id=m.organization_id WHERE m.organization_id=$1 AND m.id=e.related_entity_id)
   WHEN 'risk' THEN (SELECT title FROM risks WHERE organization_id=$1 AND id=e.related_entity_id)
   WHEN 'risk_measurement' THEN (SELECT r.title FROM risk_measurements m JOIN risks r
       ON r.id=m.risk_id AND r.organization_id=m.organization_id WHERE m.organization_id=$1 AND m.id=e.related_entity_id)
   WHEN 'management_action' THEN (SELECT title FROM management_actions WHERE organization_id=$1 AND id=e.related_entity_id)
 END,'')
 FROM evidences e WHERE e.organization_id=$1 AND e.id=ANY($2::uuid[])`
	rows, err := r.pool.Query(ctx, q, orgID, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := make(map[uuid.UUID]string, len(ids))
	for rows.Next() {
		var id uuid.UUID
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		names[id] = strings.TrimSpace(name)
	}
	return names, rows.Err()
}
