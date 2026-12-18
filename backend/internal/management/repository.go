package management

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
)

type Repository struct {
	pool repositoryDB
}

type repositoryDB interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

type ListFilters struct {
	Status        *string
	OwnerUserID   *uuid.UUID
	Priority      *string
	RiskID        *uuid.UUID
	ProfileItemID *uuid.UUID
	Sort          string
	Order         string
	Page          int
	PageSize      int
}

type KanbanFilters struct {
	OwnerUserID *uuid.UUID
	RiskID      *uuid.UUID
	Priority    *string
}

type UpdatePatch struct {
	RiskID            *uuid.UUID
	ProfileItemID     *uuid.UUID
	TargetSet         bool
	Title             *string
	Description       *string
	TreatmentDecision *string
	OwnerUserID       *uuid.UUID
	DueDate           *string
	Priority          *string
	Status            *string
	ExpectedEvidence  *string
	ResidualRiskNotes *string
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Create(ctx context.Context, item *ManagementAction) (*ManagementAction, error) {
	const query = `
		INSERT INTO management_actions (
			organization_id, risk_id, profile_item_id, title, description,
			treatment_decision, owner_user_id, due_date, priority, status,
			expected_evidence, residual_risk_notes
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8::date, $9, $10, $11, $12)
		RETURNING id, organization_id, risk_id, profile_item_id, title, description,
			treatment_decision, owner_user_id, due_date, priority, status,
			expected_evidence, residual_risk_notes, created_at, updated_at`

	created, err := r.mutateWithActor(ctx, query,
		item.OrganizationID,
		item.RiskID,
		item.ProfileItemID,
		item.Title,
		item.Description,
		treatmentDecisionString(item.TreatmentDecision),
		item.OwnerUserID,
		item.DueDate,
		priorityString(item.Priority),
		item.Status,
		item.ExpectedEvidence,
		item.ResidualRiskNotes,
	)
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return created, nil
}

func (r *Repository) List(ctx context.Context, orgID uuid.UUID, filters ListFilters) ([]*ManagementAction, int, error) {
	where := []string{"organization_id = $1"}
	args := []any{orgID}

	if filters.Status != nil {
		args = append(args, *filters.Status)
		where = append(where, fmt.Sprintf("status = $%d", len(args)))
	}
	if filters.OwnerUserID != nil {
		args = append(args, *filters.OwnerUserID)
		where = append(where, fmt.Sprintf("owner_user_id = $%d", len(args)))
	}
	if filters.Priority != nil {
		args = append(args, *filters.Priority)
		where = append(where, fmt.Sprintf("priority = $%d", len(args)))
	}
	if filters.RiskID != nil {
		args = append(args, *filters.RiskID)
		where = append(where, fmt.Sprintf("risk_id = $%d", len(args)))
	}
	if filters.ProfileItemID != nil {
		args = append(args, *filters.ProfileItemID)
		where = append(where, fmt.Sprintf("profile_item_id = $%d", len(args)))
	}

	whereSQL := strings.Join(where, " AND ")
	countQuery := "SELECT count(*) FROM management_actions WHERE " + whereSQL

	var total int
	if err := r.pool.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (filters.Page - 1) * filters.PageSize
	args = append(args, filters.PageSize, offset)
	orderBy := managementListOrderByClause(filters.Sort, filters.Order)
	query := `
		SELECT id, organization_id, risk_id, profile_item_id, title, description,
			treatment_decision, owner_user_id, due_date, priority, status,
			expected_evidence, residual_risk_notes, created_at, updated_at
		FROM management_actions
		WHERE ` + whereSQL + `
		ORDER BY ` + orderBy + `
		LIMIT $` + fmt.Sprint(len(args)-1) + ` OFFSET $` + fmt.Sprint(len(args))

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := []*ManagementAction{}
	for rows.Next() {
		item, err := scanManagementAction(rows)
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

func managementListOrderByClause(sort, order string) string {
	column, ok := managementSortColumns[sort]
	if !ok {
		column = managementSortColumns[defaultManagementSort]
	}
	direction, ok := listOrders[order]
	if !ok {
		direction = listOrders[defaultListOrder]
	}
	return column + " " + direction + ", id " + direction
}

func (r *Repository) Kanban(ctx context.Context, orgID uuid.UUID, filters KanbanFilters) ([]*ManagementAction, error) {
	where := []string{"organization_id = $1"}
	args := []any{orgID}

	if filters.OwnerUserID != nil {
		args = append(args, *filters.OwnerUserID)
		where = append(where, fmt.Sprintf("owner_user_id = $%d", len(args)))
	}
	if filters.RiskID != nil {
		args = append(args, *filters.RiskID)
		where = append(where, fmt.Sprintf("risk_id = $%d", len(args)))
	}
	if filters.Priority != nil {
		args = append(args, *filters.Priority)
		where = append(where, fmt.Sprintf("priority = $%d", len(args)))
	}

	query := `
		SELECT id, organization_id, risk_id, profile_item_id, title, description,
			treatment_decision, owner_user_id, due_date, priority, status,
			expected_evidence, residual_risk_notes, created_at, updated_at
		FROM management_actions
		WHERE ` + strings.Join(where, " AND ") + `
		ORDER BY created_at DESC, id DESC`

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []*ManagementAction{}
	for rows.Next() {
		item, err := scanManagementAction(rows)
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

func (r *Repository) GetByID(ctx context.Context, orgID, id uuid.UUID) (*ManagementAction, error) {
	const query = `
		SELECT id, organization_id, risk_id, profile_item_id, title, description,
			treatment_decision, owner_user_id, due_date, priority, status,
			expected_evidence, residual_risk_notes, created_at, updated_at
		FROM management_actions
		WHERE organization_id = $1 AND id = $2`

	item, err := scanManagementAction(r.pool.QueryRow(ctx, query, orgID, id))
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return item, nil
}

func (r *Repository) Update(ctx context.Context, orgID, id uuid.UUID, patch UpdatePatch) (*ManagementAction, error) {
	set := []string{}
	args := []any{orgID, id}
	add := func(column string, value any) {
		args = append(args, value)
		set = append(set, fmt.Sprintf("%s = $%d", column, len(args)))
	}

	if patch.TargetSet {
		add("risk_id", patch.RiskID)
		add("profile_item_id", patch.ProfileItemID)
	}
	if patch.Title != nil {
		add("title", *patch.Title)
	}
	if patch.Description != nil {
		add("description", *patch.Description)
	}
	if patch.TreatmentDecision != nil {
		add("treatment_decision", *patch.TreatmentDecision)
	}
	if patch.OwnerUserID != nil {
		add("owner_user_id", *patch.OwnerUserID)
	}
	if patch.DueDate != nil {
		add("due_date", *patch.DueDate)
	}
	if patch.Priority != nil {
		add("priority", *patch.Priority)
	}
	if patch.Status != nil {
		add("status", *patch.Status)
	}
	if patch.ExpectedEvidence != nil {
		add("expected_evidence", *patch.ExpectedEvidence)
	}
	if patch.ResidualRiskNotes != nil {
		add("residual_risk_notes", *patch.ResidualRiskNotes)
	}

	set = append(set, "updated_at = now()")
	query := `
		UPDATE management_actions
		SET ` + strings.Join(set, ", ") + `
		WHERE organization_id = $1 AND id = $2
		RETURNING id, organization_id, risk_id, profile_item_id, title, description,
			treatment_decision, owner_user_id, due_date, priority, status,
			expected_evidence, residual_risk_notes, created_at, updated_at`

	item, err := r.mutateWithActor(ctx, query, args...)
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return item, nil
}

// The actor is transaction-local: pooled connections never retain it across
// requests. The database trigger owns the mandatory, atomic audit write.
func (r *Repository) mutateWithActor(ctx context.Context, query string, args ...any) (*ManagementAction, error) {
	actorID, hasActor := auth.UserIDFrom(ctx)
	if !hasActor || actorID == uuid.Nil {
		return scanManagementAction(r.pool.QueryRow(ctx, query, args...))
	}
	beginner, ok := r.pool.(interface {
		Begin(context.Context) (pgx.Tx, error)
	})
	if !ok {
		return nil, errors.New("management mutation requires transactional repository")
	}
	tx, err := beginner.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var setting string
	if err := tx.QueryRow(ctx, `SELECT set_config('openrmf.actor_user_id', $1, true)`, actorID.String()).Scan(&setting); err != nil {
		return nil, err
	}
	item, err := scanManagementAction(tx.QueryRow(ctx, query, args...))
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return item, nil
}

func (r *Repository) Delete(ctx context.Context, orgID, id uuid.UUID) error {
	return r.delete(ctx, r.pool, orgID, id)
}

func (r *Repository) DeleteInTx(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) error {
	return r.delete(ctx, tx, orgID, id)
}

func (r *Repository) delete(ctx context.Context, db repositoryDB, orgID, id uuid.UUID) error {
	const query = `DELETE FROM management_actions WHERE organization_id = $1 AND id = $2`

	tag, err := db.Exec(ctx, query, orgID, id)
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

func scanManagementAction(row rowScanner) (*ManagementAction, error) {
	var item ManagementAction
	var treatmentDecision sql.NullString
	var priority sql.NullString
	var status string

	err := row.Scan(
		&item.ID,
		&item.OrganizationID,
		&item.RiskID,
		&item.ProfileItemID,
		&item.Title,
		&item.Description,
		&treatmentDecision,
		&item.OwnerUserID,
		&item.DueDate,
		&priority,
		&status,
		&item.ExpectedEvidence,
		&item.ResidualRiskNotes,
		&item.CreatedAt,
		&item.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	if treatmentDecision.Valid {
		value := TreatmentDecision(treatmentDecision.String)
		item.TreatmentDecision = &value
	}
	if priority.Valid {
		value := Priority(priority.String)
		item.Priority = &value
	}
	item.Status = Status(status)

	return &item, nil
}

func translateRepositoryError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
