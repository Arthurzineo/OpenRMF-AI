package governance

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
	DashboardAlert bool
	Type           *string
	Status         *string
	Sort           string
	Order          string
	Page           int
	PageSize       int
}

type UpdatePatch struct {
	Type             *string
	Title            *string
	Description      *string
	Status           *string
	SeverityLimit    *int
	MaturityLevel    *int
	OwnerUserID      *uuid.UUID
	LastReviewAt     *time.Time
	NextReviewAt     *time.Time
	EvidenceRequired *bool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Create(ctx context.Context, orgID uuid.UUID, item *GovernanceItem) (*GovernanceItem, error) {
	const query = `
		INSERT INTO governance_items (
			organization_id, type, title, description, status, maturity_level,
			owner_user_id, last_review_at, next_review_at, evidence_required, severity_limit
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
		RETURNING id, organization_id, type, title, description, status,
			maturity_level, owner_user_id, last_review_at, next_review_at,
			evidence_required, created_at, updated_at, severity_limit`

	created, err := scanGovernanceItem(r.pool.QueryRow(ctx, query,
		orgID,
		item.Type,
		item.Title,
		item.Description,
		item.Status,
		item.MaturityLevel,
		item.OwnerUserID,
		item.LastReviewAt,
		item.NextReviewAt,
		item.EvidenceRequired, item.SeverityLimit,
	))
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return created, nil
}

func (r *Repository) GetByID(ctx context.Context, orgID, id uuid.UUID) (*GovernanceItem, error) {
	const query = `
		SELECT id, organization_id, type, title, description, status,
			maturity_level, owner_user_id, last_review_at, next_review_at,
			evidence_required, created_at, updated_at, severity_limit
		FROM governance_items
		WHERE organization_id = $1 AND id = $2`

	item, err := scanGovernanceItem(r.pool.QueryRow(ctx, query, orgID, id))
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return item, nil
}

func (r *Repository) List(ctx context.Context, orgID uuid.UUID, filters ListFilters) ([]*GovernanceItem, int, error) {
	where := []string{"organization_id = $1"}
	if filters.DashboardAlert {
		where = append(where, `status IN ('active','under_review') AND next_review_at <= now()+interval '30 days'`)
	}
	args := []any{orgID}

	if filters.Type != nil {
		args = append(args, *filters.Type)
		where = append(where, fmt.Sprintf("type = $%d", len(args)))
	}
	if filters.Status != nil {
		args = append(args, *filters.Status)
		where = append(where, fmt.Sprintf("status = $%d", len(args)))
	}

	whereSQL := strings.Join(where, " AND ")
	countQuery := "SELECT count(*) FROM governance_items WHERE " + whereSQL

	var total int
	if err := r.pool.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (filters.Page - 1) * filters.PageSize
	args = append(args, filters.PageSize, offset)
	orderBy := governanceListOrderByClause(filters.Sort, filters.Order)
	query := `
		SELECT id, organization_id, type, title, description, status,
			maturity_level, owner_user_id, last_review_at, next_review_at,
			evidence_required, created_at, updated_at, severity_limit
		FROM governance_items
		WHERE ` + whereSQL + `
		ORDER BY ` + orderBy + `
		LIMIT $` + fmt.Sprint(len(args)-1) + ` OFFSET $` + fmt.Sprint(len(args))

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := []*GovernanceItem{}
	for rows.Next() {
		item, err := scanGovernanceItem(rows)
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

func governanceListOrderByClause(sort, order string) string {
	column, ok := governanceSortColumns[sort]
	if !ok {
		column = governanceSortColumns[defaultGovernanceSort]
	}
	direction, ok := listOrders[order]
	if !ok {
		direction = listOrders[defaultListOrder]
	}
	return column + " " + direction + ", id " + direction
}

func (r *Repository) Update(ctx context.Context, orgID, id uuid.UUID, patch UpdatePatch) (*GovernanceItem, error) {
	set := []string{}
	args := []any{orgID, id}
	add := func(column string, value any) {
		args = append(args, value)
		set = append(set, fmt.Sprintf("%s = $%d", column, len(args)))
	}

	if patch.Type != nil {
		add("type", *patch.Type)
	}
	if patch.Type != nil && *patch.Type != string(TypeRiskAppetite) {
		add("severity_limit", 0)
	} else if patch.SeverityLimit != nil {
		add("severity_limit", *patch.SeverityLimit)
	}
	if patch.Title != nil {
		add("title", *patch.Title)
	}
	if patch.Description != nil {
		add("description", *patch.Description)
	}
	if patch.Status != nil {
		add("status", *patch.Status)
	}
	if patch.MaturityLevel != nil {
		add("maturity_level", *patch.MaturityLevel)
	}
	if patch.OwnerUserID != nil {
		add("owner_user_id", *patch.OwnerUserID)
	}
	if patch.LastReviewAt != nil {
		add("last_review_at", *patch.LastReviewAt)
	}
	if patch.NextReviewAt != nil {
		add("next_review_at", *patch.NextReviewAt)
	}
	if patch.EvidenceRequired != nil {
		add("evidence_required", *patch.EvidenceRequired)
	}

	set = append(set, "updated_at = now()")
	query := `
		UPDATE governance_items
		SET ` + strings.Join(set, ", ") + `
		WHERE organization_id = $1 AND id = $2
		RETURNING id, organization_id, type, title, description, status,
			maturity_level, owner_user_id, last_review_at, next_review_at,
			evidence_required, created_at, updated_at, severity_limit`

	item, err := scanGovernanceItem(r.pool.QueryRow(ctx, query, args...))
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return item, nil
}

func (r *Repository) Delete(ctx context.Context, orgID, id uuid.UUID) error {
	const query = `DELETE FROM governance_items WHERE organization_id = $1 AND id = $2`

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

func scanGovernanceItem(row rowScanner) (*GovernanceItem, error) {
	var item GovernanceItem
	var typ string
	var status string

	err := row.Scan(
		&item.ID,
		&item.OrganizationID,
		&typ,
		&item.Title,
		&item.Description,
		&status,
		&item.MaturityLevel,
		&item.OwnerUserID,
		&item.LastReviewAt,
		&item.NextReviewAt,
		&item.EvidenceRequired,
		&item.CreatedAt,
		&item.UpdatedAt, &item.SeverityLimit,
	)
	if err != nil {
		return nil, err
	}

	item.Type = Type(typ)
	item.Status = Status(status)

	return &item, nil
}

func translateRepositoryError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
