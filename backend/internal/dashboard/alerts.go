package dashboard

import (
	"context"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Alerts struct {
	ExpiringEvidence int `json:"expiring_evidence"`
	ReviewsDue       int `json:"reviews_due"`
	SeverityLimit    int `json:"severity_limit"`
	AboveLimit       int `json:"above_limit"`
}

type AlertProvider interface {
	Alerts(context.Context, uuid.UUID) (Alerts, error)
}
type AlertRepository struct{ Pool *pgxpool.Pool }

func (r AlertRepository) Alerts(ctx context.Context, orgID uuid.UUID) (Alerts, error) {
	const query = `
 WITH policy AS (
   SELECT COALESCE(min(severity_limit) FILTER (WHERE type='risk_appetite' AND status='active' AND severity_limit>0),0) AS threshold,
          count(*) FILTER (WHERE status IN ('active','under_review') AND next_review_at <= now()+interval '30 days') AS due
   FROM governance_items WHERE organization_id=$1
 )
 SELECT (SELECT count(*) FROM evidences WHERE organization_id=$1 AND review_status='approved'
         AND valid_until BETWEEN now() AND now()+interval '30 days'),
        due, threshold,
        (SELECT count(*) FROM risks WHERE organization_id=$1 AND status <> 'closed' AND threshold>0 AND severity>threshold)
 FROM policy`
	var a Alerts
	err := r.Pool.QueryRow(ctx, query, orgID).Scan(&a.ExpiringEvidence, &a.ReviewsDue, &a.SeverityLimit, &a.AboveLimit)
	return a, err
}
