package projects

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
	AIType      *string
	Status      *string
	Criticality *string
	OwnerUserID *string
	Environment *string
	Provider    *string
	Sort        string
	Order       string
	Page        int
	PageSize    int
}

type UpdatePatch struct {
	Name                        *string
	Description                 *string
	OwnerUserID                 *uuid.UUID
	Department                  *string
	AIType                      *string
	ModelName                   *string
	Provider                    *string
	Purpose                     *string
	InputData                   *string
	OutputData                  *string
	AffectedUsers               *string
	Environment                 *string
	Status                      *string
	Criticality                 *string
	RetirementCommunicationPlan *string
	RetirementRollbackPlan      *string
	RetirementRetentionPlan     *string
}

type SummaryRow struct {
	RisksCount       int
	RisksBySeverity  map[string]int
	OpenActions      int
	HasMapAssessment bool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Create(ctx context.Context, orgID uuid.UUID, item *AIProject) (*AIProject, error) {
	const query = `
		INSERT INTO ai_projects (
			organization_id, name, description, owner_user_id, department, ai_type,
			model_name, provider, purpose, input_data, output_data, affected_users,
			environment, status, criticality,
			retirement_communication_plan, retirement_rollback_plan, retirement_retention_plan
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18)
		RETURNING id, organization_id, name, description, owner_user_id, department,
			ai_type, model_name, provider, purpose, input_data, output_data,
			affected_users, environment, status, criticality,
			retirement_communication_plan, retirement_rollback_plan, retirement_retention_plan,
			retirement_approved_by, retirement_approved_at, retirement_executed_by, retirement_executed_at,
			created_at, updated_at`

	created, err := scanAIProject(r.pool.QueryRow(ctx, query,
		orgID,
		item.Name,
		item.Description,
		item.OwnerUserID,
		item.Department,
		item.AIType,
		item.ModelName,
		item.Provider,
		item.Purpose,
		item.InputData,
		item.OutputData,
		item.AffectedUsers,
		item.Environment,
		item.Status,
		item.Criticality,
		item.RetirementCommunicationPlan,
		item.RetirementRollbackPlan,
		item.RetirementRetentionPlan,
	))
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return created, nil
}

func (r *Repository) GetByID(ctx context.Context, orgID, id uuid.UUID) (*AIProject, error) {
	const query = `
		SELECT id, organization_id, name, description, owner_user_id, department,
			ai_type, model_name, provider, purpose, input_data, output_data,
			affected_users, environment, status, criticality,
			retirement_communication_plan, retirement_rollback_plan, retirement_retention_plan,
			retirement_approved_by, retirement_approved_at, retirement_executed_by, retirement_executed_at,
			created_at, updated_at
		FROM ai_projects
		WHERE organization_id = $1 AND id = $2`

	item, err := scanAIProject(r.pool.QueryRow(ctx, query, orgID, id))
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return item, nil
}

func (r *Repository) List(ctx context.Context, orgID uuid.UUID, filters ListFilters) ([]*AIProject, int, error) {
	where := []string{"organization_id = $1"}
	args := []any{orgID}

	if filters.AIType != nil {
		args = append(args, *filters.AIType)
		where = append(where, fmt.Sprintf("ai_type = $%d", len(args)))
	}
	if filters.Status != nil {
		args = append(args, *filters.Status)
		where = append(where, fmt.Sprintf("status = $%d", len(args)))
	}
	if filters.Criticality != nil {
		args = append(args, *filters.Criticality)
		where = append(where, fmt.Sprintf("criticality = $%d", len(args)))
	}
	if filters.OwnerUserID != nil {
		args = append(args, *filters.OwnerUserID)
		where = append(where, fmt.Sprintf("owner_user_id = $%d::uuid", len(args)))
	}
	if filters.Environment != nil {
		args = append(args, *filters.Environment)
		where = append(where, fmt.Sprintf("environment = $%d", len(args)))
	}
	if filters.Provider != nil {
		args = append(args, strings.TrimSpace(*filters.Provider))
		where = append(where, fmt.Sprintf("strpos(lower(provider), lower($%d)) > 0", len(args)))
	}

	whereSQL := strings.Join(where, " AND ")
	countQuery := "SELECT count(*) FROM ai_projects WHERE " + whereSQL

	var total int
	if err := r.pool.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (filters.Page - 1) * filters.PageSize
	args = append(args, filters.PageSize, offset)
	orderBy := listOrderByClause(filters.Sort, filters.Order)
	query := `
		SELECT id, organization_id, name, description, owner_user_id, department,
			ai_type, model_name, provider, purpose, input_data, output_data,
			affected_users, environment, status, criticality,
			retirement_communication_plan, retirement_rollback_plan, retirement_retention_plan,
			retirement_approved_by, retirement_approved_at, retirement_executed_by, retirement_executed_at,
			created_at, updated_at
		FROM ai_projects
		WHERE ` + whereSQL + `
		ORDER BY ` + orderBy + `
		LIMIT $` + fmt.Sprint(len(args)-1) + ` OFFSET $` + fmt.Sprint(len(args))

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := []*AIProject{}
	for rows.Next() {
		item, err := scanAIProject(rows)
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
	column, ok := acceptedProjectSortColumns[sort]
	if !ok {
		column = acceptedProjectSortColumns[defaultProjectSort]
	}
	direction, ok := acceptedProjectOrders[order]
	if !ok {
		direction = acceptedProjectOrders[defaultProjectOrder]
	}
	return column + " " + direction + ", id " + direction
}

func (r *Repository) Update(ctx context.Context, orgID, id uuid.UUID, patch UpdatePatch) (*AIProject, error) {
	if patch.Status == nil {
		return updateProjectWithDB(ctx, r.pool, orgID, id, patch)
	}

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var currentStatus Status
	if err := tx.QueryRow(ctx, `SELECT status FROM ai_projects WHERE organization_id = $1 AND id = $2 FOR UPDATE`, orgID, id).Scan(&currentStatus); err != nil {
		return nil, translateRepositoryError(err)
	}
	if currentStatus != Status(*patch.Status) {
		contextOrgID, orgOK := auth.OrgIDFrom(ctx)
		actorID, actorOK := auth.UserIDFrom(ctx)
		if !orgOK || contextOrgID != orgID || !actorOK || actorID == uuid.Nil {
			return nil, errors.New("project status change requires authenticated organization and actor")
		}
		if currentStatus == StatusRetired || Status(*patch.Status) == StatusRetired {
			role, _ := auth.RoleFrom(ctx)
			if !canManageProjectOwnership(auth.Role(role)) {
				return nil, forbiddenOwnershipError{message: "only admin or ai_governance_manager can change retirement status"}
			}
		}
		var setting string
		if err := tx.QueryRow(ctx, `SELECT set_config('openrmf.actor_user_id', $1, true)`, actorID.String()).Scan(&setting); err != nil {
			return nil, err
		}
	}

	item, err := updateProjectWithDB(ctx, tx, orgID, id, patch)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return item, nil
}

type projectRowQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func updateProjectWithDB(ctx context.Context, db projectRowQuerier, orgID, id uuid.UUID, patch UpdatePatch) (*AIProject, error) {
	set := []string{}
	args := []any{orgID, id}
	add := func(column string, value any) {
		args = append(args, value)
		set = append(set, fmt.Sprintf("%s = $%d", column, len(args)))
	}

	if patch.Name != nil {
		add("name", *patch.Name)
	}
	if patch.Description != nil {
		add("description", *patch.Description)
	}
	if patch.OwnerUserID != nil {
		add("owner_user_id", *patch.OwnerUserID)
	}
	if patch.Department != nil {
		add("department", *patch.Department)
	}
	if patch.AIType != nil {
		add("ai_type", *patch.AIType)
	}
	if patch.ModelName != nil {
		add("model_name", *patch.ModelName)
	}
	if patch.Provider != nil {
		add("provider", *patch.Provider)
	}
	if patch.Purpose != nil {
		add("purpose", *patch.Purpose)
	}
	if patch.InputData != nil {
		add("input_data", *patch.InputData)
	}
	if patch.OutputData != nil {
		add("output_data", *patch.OutputData)
	}
	if patch.AffectedUsers != nil {
		add("affected_users", *patch.AffectedUsers)
	}
	if patch.Environment != nil {
		add("environment", *patch.Environment)
	}
	if patch.Status != nil {
		add("status", *patch.Status)
	}
	if patch.Criticality != nil {
		add("criticality", *patch.Criticality)
	}
	if patch.RetirementCommunicationPlan != nil {
		add("retirement_communication_plan", *patch.RetirementCommunicationPlan)
	}
	if patch.RetirementRollbackPlan != nil {
		add("retirement_rollback_plan", *patch.RetirementRollbackPlan)
	}
	if patch.RetirementRetentionPlan != nil {
		add("retirement_retention_plan", *patch.RetirementRetentionPlan)
	}

	set = append(set, "updated_at = now()")
	query := `
		UPDATE ai_projects
		SET ` + strings.Join(set, ", ") + `
		WHERE organization_id = $1 AND id = $2
		RETURNING id, organization_id, name, description, owner_user_id, department,
			ai_type, model_name, provider, purpose, input_data, output_data,
			affected_users, environment, status, criticality,
			retirement_communication_plan, retirement_rollback_plan, retirement_retention_plan,
			retirement_approved_by, retirement_approved_at, retirement_executed_by, retirement_executed_at,
			created_at, updated_at`

	item, err := scanAIProject(db.QueryRow(ctx, query, args...))
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return item, nil
}

const retirementMutationReturning = `
	RETURNING id, organization_id, name, description, owner_user_id, department,
		ai_type, model_name, provider, purpose, input_data, output_data,
		affected_users, environment, status, criticality,
		retirement_communication_plan, retirement_rollback_plan, retirement_retention_plan,
		retirement_approved_by, retirement_approved_at, retirement_executed_by, retirement_executed_at,
		created_at, updated_at`

func (r *Repository) ApproveRetirement(ctx context.Context, orgID, id, actorID uuid.UUID) (*AIProject, error) {
	const query = `UPDATE ai_projects SET retirement_approved_by = $3,
		retirement_approved_at = clock_timestamp(), updated_at = now()
		WHERE organization_id = $1 AND id = $2 AND status IN ('in_production', 'suspended')
		AND retirement_approved_at IS NULL
		AND NULLIF(BTRIM(retirement_communication_plan), '') IS NOT NULL
		AND NULLIF(BTRIM(retirement_rollback_plan), '') IS NOT NULL
		AND NULLIF(BTRIM(retirement_retention_plan), '') IS NOT NULL` + retirementMutationReturning
	item, err := scanAIProject(r.pool.QueryRow(ctx, query, orgID, id, actorID))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrRetirementNotReady
	}
	return item, err
}

func (r *Repository) ExecuteRetirement(ctx context.Context, orgID, id, actorID uuid.UUID) (*AIProject, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var setting string
	if err := tx.QueryRow(ctx, `SELECT set_config('openrmf.actor_user_id', $1, true)`, actorID.String()).Scan(&setting); err != nil {
		return nil, err
	}
	const query = `UPDATE ai_projects SET status = 'retired',
		retirement_executed_by = $3, retirement_executed_at = clock_timestamp(), updated_at = now()
		WHERE organization_id = $1 AND id = $2 AND status IN ('in_production', 'suspended')
		AND retirement_approved_at IS NOT NULL AND retirement_executed_at IS NULL
 AND NOT EXISTS (SELECT 1 FROM project_reviews i WHERE i.organization_id=$1 AND i.project_id=$2 AND i.kind='incident'
 AND NOT EXISTS (SELECT 1 FROM project_reviews r WHERE r.organization_id=$1 AND r.project_id=$2 AND r.kind='resolve' AND r.details->>'reference'=i.id::text))
 AND NOT EXISTS (SELECT 1 FROM project_suppliers s
			WHERE s.organization_id = ai_projects.organization_id AND s.project_id = ai_projects.id AND s.status = 'active')` + retirementMutationReturning
	item, err := scanAIProject(tx.QueryRow(ctx, query, orgID, id, actorID))
	if errors.Is(err, pgx.ErrNoRows) {
		var hasActiveSuppliers bool
		if queryErr := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM project_suppliers
			WHERE organization_id=$1 AND project_id=$2 AND status='active')`, orgID, id).Scan(&hasActiveSuppliers); queryErr != nil {
			return nil, queryErr
		}
		if hasActiveSuppliers {
			return nil, ErrActiveSuppliers
		}
		return nil, ErrRetirementNotReady
	}
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return item, nil
}

func (r *Repository) Delete(ctx context.Context, orgID, id uuid.UUID) error {
	const query = `DELETE FROM ai_projects WHERE organization_id = $1 AND id = $2 AND status NOT IN ('in_production', 'suspended', 'retired')`

	tag, err := r.pool.Exec(ctx, query, orgID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return projectDeleteMiss(ctx, r.pool, orgID, id)
	}
	return nil
}

func (r *Repository) DeleteInTx(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) error {
	const query = `DELETE FROM ai_projects WHERE organization_id = $1 AND id = $2 AND status NOT IN ('in_production', 'suspended', 'retired')`

	tag, err := tx.Exec(ctx, query, orgID, id)
	if err != nil {
		var foreignKey interface{ SQLState() string }
		if errors.As(err, &foreignKey) && foreignKey.SQLState() == "23503" {
			return ErrProjectDeletionBlocked
		}
		return err
	}
	if tag.RowsAffected() == 0 {
		return projectDeleteMiss(ctx, tx, orgID, id)
	}
	return nil
}

func projectDeleteMiss(ctx context.Context, db projectRowQuerier, orgID, id uuid.UUID) error {
	var status Status
	if err := db.QueryRow(ctx, `SELECT status FROM ai_projects WHERE organization_id = $1 AND id = $2`, orgID, id).Scan(&status); err != nil {
		return translateRepositoryError(err)
	}
	if deletionBlockedStatus(status) {
		return ErrProjectDeletionBlocked
	}
	return ErrNotFound
}

func (r *Repository) ProjectSummary(ctx context.Context, orgID, projectID uuid.UUID) (SummaryRow, error) {
	row := SummaryRow{RisksBySeverity: emptySeverityCounts()}

	risksExists, err := r.tableExists(ctx, "public.risks")
	if err != nil {
		return row, err
	}
	if risksExists {
		const risksQuery = `
			SELECT
				COUNT(*),
				COUNT(*) FILTER (WHERE severity BETWEEN 17 AND 25),
				COUNT(*) FILTER (WHERE severity BETWEEN 10 AND 16),
				COUNT(*) FILTER (WHERE severity BETWEEN 5 AND 9),
				COUNT(*) FILTER (WHERE severity BETWEEN 1 AND 4)
			FROM risks
			WHERE organization_id = $1 AND project_id = $2`
		var critical, high, medium, low int
		if err := r.pool.QueryRow(ctx, risksQuery, orgID, projectID).Scan(
			&row.RisksCount,
			&critical,
			&high,
			&medium,
			&low,
		); err != nil {
			return row, err
		}
		row.RisksBySeverity["critical"] = critical
		row.RisksBySeverity["high"] = high
		row.RisksBySeverity["medium"] = medium
		row.RisksBySeverity["low"] = low
	}

	mapAssessmentsExists, err := r.tableExists(ctx, "public.map_assessments")
	if err != nil {
		return row, err
	}
	if mapAssessmentsExists {
		const mapQuery = `
			SELECT EXISTS (
				SELECT 1
				FROM map_assessments
				WHERE organization_id = $1 AND project_id = $2
			)`
		if err := r.pool.QueryRow(ctx, mapQuery, orgID, projectID).Scan(&row.HasMapAssessment); err != nil {
			return row, err
		}
	}

	managementActionsExists, err := r.tableExists(ctx, "public.management_actions")
	if err != nil {
		return row, err
	}
	if managementActionsExists && risksExists {
		const actionsQuery = `
			SELECT COUNT(*)
			FROM management_actions ma
			INNER JOIN risks r ON r.id = ma.risk_id
			WHERE ma.organization_id = $1
				AND r.organization_id = $1
				AND r.project_id = $2
				AND ma.status <> 'closed'`
		if err := r.pool.QueryRow(ctx, actionsQuery, orgID, projectID).Scan(&row.OpenActions); err != nil {
			return row, err
		}
	}

	return row, nil
}

func (r *Repository) Stats(ctx context.Context, orgID uuid.UUID) (StatsResult, error) {
	const query = `
		SELECT
			COUNT(*),
			COUNT(*) FILTER (WHERE status = $2),
			COUNT(*) FILTER (WHERE status = $3),
			COUNT(*) FILTER (WHERE criticality = $4)
		FROM ai_projects
		WHERE organization_id = $1`

	var stats StatsResult
	if err := r.pool.QueryRow(ctx, query,
		orgID,
		string(StatusInProduction),
		string(StatusUnderAssessment),
		string(CriticalityHigh),
	).Scan(
		&stats.Total,
		&stats.InProduction,
		&stats.UnderAssessment,
		&stats.HighCriticality,
	); err != nil {
		return StatsResult{}, err
	}
	return stats, nil
}

func (r *Repository) tableExists(ctx context.Context, regclass string) (bool, error) {
	var exists bool
	if err := r.pool.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", regclass).Scan(&exists); err != nil {
		return false, err
	}
	return exists, nil
}

func emptySeverityCounts() map[string]int {
	return map[string]int{
		"critical": 0,
		"high":     0,
		"medium":   0,
		"low":      0,
	}
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanAIProject(row rowScanner) (*AIProject, error) {
	var item AIProject
	var aiType string
	var status string
	var environment sql.NullString
	var criticality sql.NullString

	err := row.Scan(
		&item.ID,
		&item.OrganizationID,
		&item.Name,
		&item.Description,
		&item.OwnerUserID,
		&item.Department,
		&aiType,
		&item.ModelName,
		&item.Provider,
		&item.Purpose,
		&item.InputData,
		&item.OutputData,
		&item.AffectedUsers,
		&environment,
		&status,
		&criticality,
		&item.RetirementCommunicationPlan,
		&item.RetirementRollbackPlan,
		&item.RetirementRetentionPlan,
		&item.RetirementApprovedBy,
		&item.RetirementApprovedAt,
		&item.RetirementExecutedBy,
		&item.RetirementExecutedAt,
		&item.CreatedAt,
		&item.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	item.AIType = AIType(aiType)
	item.Status = Status(status)
	if environment.Valid {
		value := Environment(environment.String)
		item.Environment = &value
	}
	if criticality.Valid {
		value := Criticality(criticality.String)
		item.Criticality = &value
	}

	return &item, nil
}

func translateRepositoryError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
