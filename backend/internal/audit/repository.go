package audit

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository interface {
	Create(ctx context.Context, item AuditLog) error
	List(ctx context.Context, orgID uuid.UUID, filters ListFilters) ([]AuditLog, int, error)
	RecentActivity(ctx context.Context, orgID uuid.UUID, limit int) ([]RecentActivityItem, error)
}

type repository struct {
	pool repositoryDB
}

type repositoryDB interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
}

type ListFilters struct {
	EntityType *string
	EntityID   *uuid.UUID
	UserID     *uuid.UUID
	Action     *string
	From       *time.Time
	To         *time.Time
	Sort       string
	Order      string
	Page       int
	PageSize   int
}

func NewRepository(pool *pgxpool.Pool) Repository {
	return &repository{pool: pool}
}

func (r *repository) Create(ctx context.Context, item AuditLog) error {
	const query = `
		INSERT INTO audit_logs (
			organization_id, user_id, action, entity_type, entity_id,
			old_value, new_value, metadata
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`

	_, err := r.pool.Exec(ctx, query,
		item.OrganizationID,
		item.UserID,
		item.Action,
		item.EntityType,
		item.EntityID,
		item.OldValue,
		item.NewValue,
		item.Metadata,
	)
	return err
}

func (r *repository) List(ctx context.Context, orgID uuid.UUID, filters ListFilters) ([]AuditLog, int, error) {
	where := []string{"organization_id = $1"}
	args := []any{orgID}

	if filters.EntityType != nil {
		args = append(args, *filters.EntityType)
		where = append(where, fmt.Sprintf("entity_type = $%d", len(args)))
	}
	if filters.EntityID != nil {
		args = append(args, *filters.EntityID)
		where = append(where, fmt.Sprintf("entity_id = $%d", len(args)))
	}
	if filters.UserID != nil {
		args = append(args, *filters.UserID)
		where = append(where, fmt.Sprintf("user_id = $%d", len(args)))
	}
	if filters.Action != nil {
		args = append(args, *filters.Action)
		where = append(where, fmt.Sprintf("action = $%d", len(args)))
	}
	if filters.From != nil {
		args = append(args, *filters.From)
		where = append(where, fmt.Sprintf("created_at >= $%d", len(args)))
	}
	if filters.To != nil {
		args = append(args, *filters.To)
		where = append(where, fmt.Sprintf("created_at <= $%d", len(args)))
	}

	whereSQL := strings.Join(where, " AND ")
	countQuery := "SELECT count(*) FROM audit_logs WHERE " + whereSQL

	var total int
	if err := r.pool.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (filters.Page - 1) * filters.PageSize
	args = append(args, filters.PageSize, offset)
	orderBy := auditListOrderByClause(filters.Sort, filters.Order)
	query := `
		SELECT id, organization_id, user_id, action, entity_type, entity_id,
			old_value, new_value, metadata, created_at
		FROM audit_logs
		WHERE ` + whereSQL + `
		ORDER BY ` + orderBy + `
		LIMIT $` + fmt.Sprint(len(args)-1) + ` OFFSET $` + fmt.Sprint(len(args))

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := []AuditLog{}
	for rows.Next() {
		item, err := scanAuditLog(rows)
		if err != nil {
			return nil, 0, err
		}
		items = append(items, *item)
	}
	if err := rows.Err(); err != nil {
		return nil, 0, err
	}

	return items, total, nil
}

func auditListOrderByClause(sort, order string) string {
	column, ok := auditSortColumns[sort]
	if !ok {
		column = auditSortColumns[defaultAuditSort]
	}
	direction, ok := listOrders[order]
	if !ok {
		direction = listOrders[defaultListOrder]
	}
	return column + " " + direction + ", id " + direction
}

func (r *repository) RecentActivity(ctx context.Context, orgID uuid.UUID, limit int) ([]RecentActivityItem, error) {
	if limit <= 0 || limit > 10 {
		limit = 10
	}

	const query = `
		SELECT a.action, a.entity_type, a.entity_id, u.name, a.created_at
		FROM audit_logs a
		LEFT JOIN users u ON u.id = a.user_id
		WHERE a.organization_id = $1
		ORDER BY a.created_at DESC
		LIMIT $2`

	rows, err := r.pool.Query(ctx, query, orgID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []RecentActivityItem{}
	for rows.Next() {
		var item RecentActivityItem
		var action string
		if err := rows.Scan(&action, &item.EntityType, &item.EntityID, &item.UserName, &item.At); err != nil {
			return nil, err
		}
		item.Action = recentActivityAction(item.EntityType, action)
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	return items, nil
}

func recentActivityAction(entityType, action string) string {
	if entityType == "" || action == "" {
		return action
	}
	return entityType + "." + action
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanAuditLog(row rowScanner) (*AuditLog, error) {
	var item AuditLog
	err := row.Scan(
		&item.ID,
		&item.OrganizationID,
		&item.UserID,
		&item.Action,
		&item.EntityType,
		&item.EntityID,
		&item.OldValue,
		&item.NewValue,
		&item.Metadata,
		&item.CreatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &item, nil
}
