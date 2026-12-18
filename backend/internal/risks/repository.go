package risks

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
)

type Repository struct {
	pool *pgxpool.Pool
}

type ListFilters struct {
	DashboardAlert bool
	Severities     []string
	Status         *string
	Category       *string
	ProjectID      *uuid.UUID
	OwnerUserID    *uuid.UUID
	Sort           string
	Order          string
	Page           int
	PageSize       int
}

type UpdatePatch struct {
	ProjectID         *uuid.UUID
	MapAssessmentID   *uuid.UUID
	Title             *string
	Description       *string
	Source            *string
	Category          *string
	Cause             *string
	Consequence       *string
	Impact            *int
	ImpactSet         bool
	Probability       *int
	ProbabilitySet    bool
	OwnerUserID       *uuid.UUID
	Status            *string
	TreatmentDecision *string
	Severity          *Severity
	SeveritySet       bool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Create(ctx context.Context, item *Risk) (*Risk, error) {
	const query = `
		INSERT INTO risks (
			organization_id, project_id, map_assessment_id, title, description,
			source, category, cause, consequence, impact, probability, severity,
			owner_user_id, status, treatment_decision
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
		RETURNING id, organization_id, project_id, map_assessment_id, title, description,
			source, category, cause, consequence, impact, probability, severity,
			owner_user_id, status, treatment_decision, created_at, updated_at`

	created, err := r.mutateWithActor(ctx, func(q queryRower) (*Risk, error) {
		return scanRisk(q.QueryRow(ctx, query,
			item.OrganizationID,
			item.ProjectID,
			item.MapAssessmentID,
			item.Title,
			item.Description,
			item.Source,
			item.Category,
			item.Cause,
			item.Consequence,
			item.Impact,
			item.Probability,
			item.Severity,
			item.OwnerUserID,
			item.Status,
			item.TreatmentDecision,
		))
	})
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return created, nil
}

func (r *Repository) List(ctx context.Context, orgID uuid.UUID, filters ListFilters) ([]*Risk, int, error) {
	where := []string{"organization_id = $1"}
	if filters.DashboardAlert {
		where = append(where, `status <> 'closed' AND severity > (SELECT min(severity_limit) FROM governance_items WHERE organization_id=$1 AND type='risk_appetite' AND status='active' AND severity_limit>0)`)
	}
	args := []any{orgID}

	if len(filters.Severities) > 0 {
		severityWhere := make([]string, 0, len(filters.Severities))
		for _, label := range filters.Severities {
			min, max := severityRange(label)
			args = append(args, min, max)
			severityWhere = append(severityWhere, fmt.Sprintf("severity BETWEEN $%d AND $%d", len(args)-1, len(args)))
		}
		where = append(where, "("+strings.Join(severityWhere, " OR ")+")")
	}
	if filters.Status != nil {
		args = append(args, *filters.Status)
		where = append(where, fmt.Sprintf("status = $%d", len(args)))
	}
	if filters.Category != nil {
		args = append(args, *filters.Category)
		where = append(where, fmt.Sprintf("category = $%d", len(args)))
	}
	if filters.ProjectID != nil {
		args = append(args, *filters.ProjectID)
		where = append(where, fmt.Sprintf("project_id = $%d", len(args)))
	}
	if filters.OwnerUserID != nil {
		args = append(args, *filters.OwnerUserID)
		where = append(where, fmt.Sprintf("owner_user_id = $%d", len(args)))
	}

	whereSQL := strings.Join(where, " AND ")
	countQuery := "SELECT count(*) FROM risks WHERE " + whereSQL

	var total int
	if err := r.pool.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (filters.Page - 1) * filters.PageSize
	args = append(args, filters.PageSize, offset)
	orderBy := listOrderByClause(filters.Sort, filters.Order)
	query := `
		SELECT id, organization_id, project_id, map_assessment_id, title, description,
			source, category, cause, consequence, impact, probability, severity,
			owner_user_id, status, treatment_decision, created_at, updated_at
		FROM risks
		WHERE ` + whereSQL + `
		ORDER BY ` + orderBy + `
		LIMIT $` + fmt.Sprint(len(args)-1) + ` OFFSET $` + fmt.Sprint(len(args))

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := []*Risk{}
	for rows.Next() {
		item, err := scanRisk(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	return items, total, nil
}

func listOrderByClause(sort, order string) string {
	column, ok := acceptedRiskSortColumns[sort]
	if !ok {
		column = acceptedRiskSortColumns[defaultRiskSort]
	}
	direction, ok := acceptedRiskOrders[order]
	if !ok {
		direction = acceptedRiskOrders[defaultRiskOrder]
	}
	return column + " " + direction + ", id " + direction
}

func severityRange(label string) (int, int) {
	switch label {
	case "low":
		return 1, 4
	case "medium":
		return 5, 9
	case "high":
		return 10, 16
	case "critical":
		return 17, 25
	default:
		return 0, 0
	}
}

func (r *Repository) GetByID(ctx context.Context, orgID, id uuid.UUID) (*Risk, error) {
	const query = `
		SELECT id, organization_id, project_id, map_assessment_id, title, description,
			source, category, cause, consequence, impact, probability, severity,
			owner_user_id, status, treatment_decision, created_at, updated_at
		FROM risks
		WHERE organization_id = $1 AND id = $2`

	item, err := scanRisk(r.pool.QueryRow(ctx, query, orgID, id))
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return item, nil
}

// LockInTx serializes measurement changes for a risk, including concurrent
// creates, edits and deletes, before their derived score is reconciled.
func (r *Repository) LockInTx(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) error {
	var lockedID uuid.UUID
	err := tx.QueryRow(ctx, `SELECT id FROM risks WHERE organization_id = $1 AND id = $2 FOR UPDATE`, orgID, id).Scan(&lockedID)
	return translateRepositoryError(err)
}

func (r *Repository) Update(ctx context.Context, orgID, id uuid.UUID, patch UpdatePatch) (*Risk, error) {
	item, err := r.mutateWithActor(ctx, func(q queryRower) (*Risk, error) { return update(ctx, q, orgID, id, patch) })
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return item, nil
}

// Keep the actor transaction-local so pooled connections cannot leak identity.
// The trigger writes the required audit row in the same transaction.
func (r *Repository) mutateWithActor(ctx context.Context, run func(queryRower) (*Risk, error)) (*Risk, error) {
	actorID, ok := auth.UserIDFrom(ctx)
	if !ok || actorID == uuid.Nil {
		return run(r.pool)
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var setting string
	if err := tx.QueryRow(ctx, `SELECT set_config('openrmf.actor_user_id',$1,true)`, actorID.String()).Scan(&setting); err != nil {
		return nil, err
	}
	item, err := run(tx)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return item, nil
}

func (r *Repository) UpdateInTx(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID, patch UpdatePatch) (*Risk, error) {
	item, err := update(ctx, tx, orgID, id, patch)
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return item, nil
}

func update(ctx context.Context, q queryRower, orgID, id uuid.UUID, patch UpdatePatch) (*Risk, error) {
	set := []string{}
	args := []any{orgID, id}
	add := func(column string, value any) {
		args = append(args, value)
		set = append(set, fmt.Sprintf("%s = $%d", column, len(args)))
	}

	if patch.ProjectID != nil {
		add("project_id", *patch.ProjectID)
	}
	if patch.MapAssessmentID != nil {
		add("map_assessment_id", *patch.MapAssessmentID)
	}
	if patch.Title != nil {
		add("title", *patch.Title)
	}
	if patch.Description != nil {
		add("description", *patch.Description)
	}
	if patch.Source != nil {
		add("source", *patch.Source)
	}
	if patch.Category != nil {
		add("category", *patch.Category)
	}
	if patch.Cause != nil {
		add("cause", *patch.Cause)
	}
	if patch.Consequence != nil {
		add("consequence", *patch.Consequence)
	}
	if patch.ImpactSet || patch.Impact != nil {
		if patch.Impact == nil {
			add("impact", nil)
		} else {
			add("impact", *patch.Impact)
		}
	}
	if patch.ProbabilitySet || patch.Probability != nil {
		if patch.Probability == nil {
			add("probability", nil)
		} else {
			add("probability", *patch.Probability)
		}
	}
	if patch.OwnerUserID != nil {
		add("owner_user_id", *patch.OwnerUserID)
	}
	if patch.Status != nil {
		add("status", *patch.Status)
	}
	if patch.TreatmentDecision != nil {
		add("treatment_decision", *patch.TreatmentDecision)
	}
	if patch.SeveritySet {
		add("severity", patch.Severity)
	}

	set = append(set, "updated_at = now()")
	query := `
		UPDATE risks
		SET ` + strings.Join(set, ", ") + `
		WHERE organization_id = $1 AND id = $2
		RETURNING id, organization_id, project_id, map_assessment_id, title, description,
			source, category, cause, consequence, impact, probability, severity,
			owner_user_id, status, treatment_decision, created_at, updated_at`

	return scanRisk(q.QueryRow(ctx, query, args...))
}

func (r *Repository) Delete(ctx context.Context, orgID, id uuid.UUID) error {
	const query = `DELETE FROM risks WHERE organization_id = $1 AND id = $2`

	tag, err := r.pool.Exec(ctx, query, orgID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) DeleteInTx(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) error {
	const query = `DELETE FROM risks WHERE organization_id = $1 AND id = $2`

	tag, err := tx.Exec(ctx, query, orgID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *Repository) Stats(ctx context.Context, orgID uuid.UUID) (StatsResult, error) {
	const query = `
		WITH risk_stats AS (
			SELECT
				COUNT(*) AS total,
				COUNT(*) FILTER (WHERE severity BETWEEN 17 AND 25) AS critical,
				COUNT(*) FILTER (WHERE severity BETWEEN 10 AND 16) AS high,
				COUNT(*) FILTER (WHERE severity BETWEEN 5 AND 9) AS medium,
				COUNT(*) FILTER (WHERE severity BETWEEN 1 AND 4) AS low,
				COUNT(*) FILTER (WHERE owner_user_id IS NULL) AS without_owner
			FROM risks
			WHERE organization_id = $1
		),
		action_stats AS (
			SELECT
				COUNT(*) FILTER (WHERE due_date < now() AND status <> $2) AS overdue_actions
			FROM management_actions
			WHERE organization_id = $1
		)
		SELECT total, critical, high, medium, low, without_owner, overdue_actions
		FROM risk_stats
		CROSS JOIN action_stats`

	var stats StatsResult
	if err := r.pool.QueryRow(ctx, query, orgID, "closed").Scan(
		&stats.Total,
		&stats.Critical,
		&stats.High,
		&stats.Medium,
		&stats.Low,
		&stats.WithoutOwner,
		&stats.OverdueActions,
	); err != nil {
		return StatsResult{}, err
	}
	return stats, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

type queryRower interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func scanRisk(row rowScanner) (*Risk, error) {
	var item Risk
	var source string
	var category string
	var status string
	var severity sql.NullInt64
	var treatmentDecision sql.NullString

	err := row.Scan(
		&item.ID,
		&item.OrganizationID,
		&item.ProjectID,
		&item.MapAssessmentID,
		&item.Title,
		&item.Description,
		&source,
		&category,
		&item.Cause,
		&item.Consequence,
		&item.Impact,
		&item.Probability,
		&severity,
		&item.OwnerUserID,
		&status,
		&treatmentDecision,
		&item.CreatedAt,
		&item.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	item.Source = Source(source)
	item.Category = Category(category)
	item.Status = Status(status)
	if severity.Valid {
		value := Severity(severity.Int64)
		item.Severity = &value
	}
	if treatmentDecision.Valid {
		value := TreatmentDecision(treatmentDecision.String)
		item.TreatmentDecision = &value
	}

	return &item, nil
}

func translateRepositoryError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
