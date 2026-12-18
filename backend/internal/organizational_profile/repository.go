package organizational_profile

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

type ListFilters struct {
	Function *string
	Status   *string
	Priority *string
	Sort     string
	Order    string
	Page     int
	PageSize int
}

type UpdatePatch struct {
	Title            *string
	Category         *string
	Code             *string
	Description      *string
	CurrentLevel     *int
	TargetLevel      *int
	Priority         *string
	PlanNotes        *string
	OwnerUserID      *uuid.UUID
	DueDate          *time.Time
	Status           *string
	EvidenceRequired *bool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Create(ctx context.Context, orgID uuid.UUID, item *ProfileItem) (*ProfileItem, error) {
	const query = `
		INSERT INTO profile_items (
			organization_id, function, category, code, title, description,
			current_level, target_level, priority, owner_user_id, due_date,
			status, evidence_required, plan_notes
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		RETURNING id, organization_id, function, category, code, title, description,
			current_level, target_level, priority, owner_user_id, due_date, status,
			evidence_required, plan_notes, created_at, updated_at`

	created, err := scanProfileItem(r.pool.QueryRow(ctx, query,
		orgID,
		item.Function,
		item.Category,
		item.Code,
		item.Title,
		item.Description,
		item.CurrentLevel,
		item.TargetLevel,
		item.Priority,
		item.OwnerUserID,
		item.DueDate,
		item.Status,
		item.EvidenceRequired,
		item.PlanNotes,
	))
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return created, nil
}

func (r *Repository) SeedDefaultsInTx(ctx context.Context, tx pgx.Tx, orgID uuid.UUID) error {
	const query = `
		INSERT INTO profile_items (
			organization_id, function, category, code, title, description,
			current_level, target_level, priority, owner_user_id, due_date,
			status, evidence_required
		)
		VALUES ($1, $2, $3, $4, $5, $6, 0, 0, NULL, NULL, NULL, 'not_started', false)`

	for _, item := range DefaultProfileItems {
		description := fmt.Sprintf("NIST AI RMF 1.0 subcategory %s.", item.Code)
		if _, err := tx.Exec(ctx, query,
			orgID,
			item.Function,
			item.Category,
			item.Code,
			item.Title,
			description,
		); err != nil {
			return err
		}
	}

	return nil
}

func (r *Repository) GetByID(ctx context.Context, orgID, id uuid.UUID) (*ProfileItem, error) {
	const query = `
		SELECT id, organization_id, function, category, code, title, description,
			current_level, target_level, priority, owner_user_id, due_date, status,
			evidence_required, plan_notes, created_at, updated_at
		FROM profile_items
		WHERE organization_id = $1 AND id = $2`

	item, err := scanProfileItem(r.pool.QueryRow(ctx, query, orgID, id))
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return item, nil
}

func (r *Repository) List(ctx context.Context, orgID uuid.UUID, filters ListFilters) ([]*ProfileItem, int, error) {
	where := []string{"organization_id = $1"}
	args := []any{orgID}

	if filters.Function != nil {
		args = append(args, *filters.Function)
		where = append(where, fmt.Sprintf("function = $%d", len(args)))
	}
	if filters.Status != nil {
		args = append(args, *filters.Status)
		where = append(where, fmt.Sprintf("status = $%d", len(args)))
	}
	if filters.Priority != nil {
		args = append(args, *filters.Priority)
		where = append(where, fmt.Sprintf("priority = $%d", len(args)))
	}

	whereSQL := strings.Join(where, " AND ")
	countQuery := "SELECT count(*) FROM profile_items WHERE " + whereSQL

	var total int
	if err := r.pool.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (filters.Page - 1) * filters.PageSize
	args = append(args, filters.PageSize, offset)
	orderBy := profileListOrderByClause(filters.Sort, filters.Order)
	query := `
		SELECT id, organization_id, function, category, code, title, description,
			current_level, target_level, priority, owner_user_id, due_date, status,
			evidence_required, plan_notes, created_at, updated_at
		FROM profile_items
		WHERE ` + whereSQL + `
		ORDER BY ` + orderBy + `
		LIMIT $` + fmt.Sprint(len(args)-1) + ` OFFSET $` + fmt.Sprint(len(args))

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := []*ProfileItem{}
	for rows.Next() {
		item, err := scanProfileItem(rows)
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

func profileListOrderByClause(sort, order string) string {
	column, ok := profileSortColumns[sort]
	if !ok {
		column = profileSortColumns[defaultProfileSort]
	}
	direction, ok := listOrders[order]
	if !ok {
		direction = listOrders[defaultListOrder]
	}
	return column + " " + direction + ", id " + direction
}

func (r *Repository) ListGroupedByFunction(ctx context.Context, orgID uuid.UUID) (map[Function][]*ProfileItem, error) {
	grouped := emptyProfileItemGroups()

	const query = `
		SELECT id, organization_id, function, category, code, title, description,
			current_level, target_level, priority, owner_user_id, due_date, status,
			evidence_required, plan_notes, created_at, updated_at
		FROM profile_items
		WHERE organization_id = $1
		ORDER BY function, title`

	rows, err := r.pool.Query(ctx, query, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		item, err := scanProfileItem(rows)
		if err != nil {
			return nil, err
		}
		grouped[item.Function] = append(grouped[item.Function], item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return grouped, nil
}

func (r *Repository) ListEligibleForSummary(ctx context.Context, orgID uuid.UUID) ([]*ProfileItem, error) {
	const query = `
		SELECT id, organization_id, function, category, code, title, description,
			current_level, target_level, priority, owner_user_id, due_date, status,
			evidence_required, plan_notes, created_at, updated_at
		FROM profile_items
		WHERE organization_id = $1 AND status IS DISTINCT FROM 'not_applicable'`

	rows, err := r.pool.Query(ctx, query, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []*ProfileItem{}
	for rows.Next() {
		item, err := scanProfileItem(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return items, nil
}

func (r *Repository) Summary(ctx context.Context, orgID uuid.UUID) (SummaryResult, error) {
	const query = `
		WITH eligible AS (
			SELECT function, current_level, target_level, target_level - current_level AS gap
			FROM profile_items
			WHERE organization_id = $1
				AND status IS DISTINCT FROM 'not_applicable'
				AND current_level IS NOT NULL
				AND target_level IS NOT NULL
		)
		SELECT function,
			COUNT(*)::int,
			AVG(current_level)::float8,
			AVG(target_level)::float8,
			COUNT(*) FILTER (WHERE gap <= 0)::int,
			COUNT(*) FILTER (WHERE gap = 1)::int,
			COUNT(*) FILTER (WHERE gap = 2)::int,
			COUNT(*) FILTER (WHERE gap >= 3)::int
		FROM eligible
		GROUP BY function`

	result := SummaryResult{ScoresByFunction: emptyFunctionScores()}
	rows, err := r.pool.Query(ctx, query, orgID)
	if err != nil {
		return SummaryResult{}, err
	}
	defer rows.Close()

	var currentTotal, targetTotal float64
	var eligibleCount int
	for rows.Next() {
		var function string
		var count int
		var currentAvg, targetAvg float64
		var none, low, medium, high int
		if err := rows.Scan(&function, &count, &currentAvg, &targetAvg, &none, &low, &medium, &high); err != nil {
			return SummaryResult{}, err
		}
		if count == 0 {
			continue
		}

		result.ScoresByFunction[function] = round1(currentAvg)
		currentTotal += currentAvg * float64(count)
		targetTotal += targetAvg * float64(count)
		eligibleCount += count
		result.Gaps.None += none
		result.Gaps.Low += low
		result.Gaps.Medium += medium
		result.Gaps.High += high
	}
	if err := rows.Err(); err != nil {
		return SummaryResult{}, err
	}
	if eligibleCount == 0 {
		return result, nil
	}

	result.CurrentScore = round1(currentTotal / float64(eligibleCount))
	result.TargetScore = round1(targetTotal / float64(eligibleCount))
	if result.TargetScore != 0 {
		result.ProgressPercentage = round1(result.CurrentScore / result.TargetScore * 100)
	}
	return result, nil
}

func (r *Repository) Update(ctx context.Context, orgID, id uuid.UUID, patch UpdatePatch) (*ProfileItem, error) {
	set := []string{}
	args := []any{orgID, id}
	add := func(column string, value any) {
		args = append(args, value)
		set = append(set, fmt.Sprintf("%s = $%d", column, len(args)))
	}

	if patch.Title != nil {
		add("title", *patch.Title)
	}
	if patch.Category != nil {
		add("category", *patch.Category)
	}
	if patch.Code != nil {
		add("code", *patch.Code)
	}
	if patch.Description != nil {
		add("description", *patch.Description)
	}
	if patch.CurrentLevel != nil {
		add("current_level", *patch.CurrentLevel)
	}
	if patch.TargetLevel != nil {
		add("target_level", *patch.TargetLevel)
	}
	if patch.Priority != nil {
		add("priority", *patch.Priority)
	}
	if patch.PlanNotes != nil {
		add("plan_notes", *patch.PlanNotes)
	}
	if patch.OwnerUserID != nil {
		add("owner_user_id", *patch.OwnerUserID)
	}
	if patch.DueDate != nil {
		add("due_date", *patch.DueDate)
	}
	if patch.Status != nil {
		add("status", *patch.Status)
	}
	if patch.EvidenceRequired != nil {
		add("evidence_required", *patch.EvidenceRequired)
	}

	set = append(set, "updated_at = now()")
	query := `
		UPDATE profile_items
		SET ` + strings.Join(set, ", ") + `
		WHERE organization_id = $1 AND id = $2
		RETURNING id, organization_id, function, category, code, title, description,
			current_level, target_level, priority, owner_user_id, due_date, status,
			evidence_required, plan_notes, created_at, updated_at`

	item, err := scanProfileItem(r.pool.QueryRow(ctx, query, args...))
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return item, nil
}

func (r *Repository) ClearPlan(ctx context.Context, orgID, id uuid.UUID) (*ProfileItem, error) {
	item, err := clearPlan(ctx, r.pool, orgID, id)
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return item, nil
}

func (r *Repository) ClearPlanInTx(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) (*ProfileItem, error) {
	item, err := clearPlan(ctx, tx, orgID, id)
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return item, nil
}

type clearPlanExecutor interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func clearPlan(ctx context.Context, db clearPlanExecutor, orgID, id uuid.UUID) (*ProfileItem, error) {
	const query = `
		UPDATE profile_items
		SET priority = NULL,
			due_date = NULL,
			owner_user_id = NULL,
			plan_notes = NULL,
			status = 'not_started',
			updated_at = now()
		WHERE organization_id = $1 AND id = $2
		RETURNING id, organization_id, function, category, code, title, description,
			current_level, target_level, priority, owner_user_id, due_date, status,
			evidence_required, plan_notes, created_at, updated_at`

	return scanProfileItem(db.QueryRow(ctx, query, orgID, id))
}

func (r *Repository) Delete(ctx context.Context, orgID, id uuid.UUID) error {
	const query = `DELETE FROM profile_items WHERE organization_id = $1 AND id = $2`

	tag, err := r.pool.Exec(ctx, query, orgID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanProfileItem(row rowScanner) (*ProfileItem, error) {
	var item ProfileItem
	var function string
	var priority *string
	var status *string

	err := row.Scan(
		&item.ID,
		&item.OrganizationID,
		&function,
		&item.Category,
		&item.Code,
		&item.Title,
		&item.Description,
		&item.CurrentLevel,
		&item.TargetLevel,
		&priority,
		&item.OwnerUserID,
		&item.DueDate,
		&status,
		&item.EvidenceRequired,
		&item.PlanNotes,
		&item.CreatedAt,
		&item.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	item.Function = Function(function)
	if priority != nil {
		value := Priority(*priority)
		item.Priority = &value
	}
	if status != nil {
		value := Status(*status)
		item.Status = &value
	}

	return &item, nil
}

func translateRepositoryError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func emptyProfileItemGroups() map[Function][]*ProfileItem {
	return map[Function][]*ProfileItem{
		FunctionGovern:  {},
		FunctionMap:     {},
		FunctionMeasure: {},
		FunctionManage:  {},
	}
}
