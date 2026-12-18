package reports

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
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
	Type     *string
	Sort     string
	Order    string
	Page     int
	PageSize int
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Create(ctx context.Context, report *Report) (*Report, error) {
	const query = `
		INSERT INTO reports (
			organization_id, type, name, description, parameters, content, generated_by, generated_at
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, now())
		RETURNING id, organization_id, type, name, description, parameters, content,
			generated_by, generated_at, created_at, updated_at`

	created, err := scanReport(r.pool.QueryRow(ctx, query,
		report.OrganizationID,
		report.Type,
		report.Name,
		report.Description,
		report.Parameters,
		report.Content,
		report.GeneratedBy,
	))
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return created, nil
}

func (r *Repository) List(ctx context.Context, orgID uuid.UUID, filters ListFilters) ([]*Report, int, error) {
	where := []string{"organization_id = $1"}
	args := []any{orgID}

	if filters.Type != nil {
		args = append(args, *filters.Type)
		where = append(where, fmt.Sprintf("type = $%d", len(args)))
	}

	whereSQL := strings.Join(where, " AND ")
	countQuery := "SELECT count(*) FROM reports WHERE " + whereSQL

	var total int
	if err := r.pool.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (filters.Page - 1) * filters.PageSize
	args = append(args, filters.PageSize, offset)
	orderBy := reportListOrderByClause(filters.Sort, filters.Order)
	query := `
		SELECT id, organization_id, type, name, description, parameters, content,
			generated_by, generated_at, created_at, updated_at
		FROM reports
		WHERE ` + whereSQL + `
		ORDER BY ` + orderBy + `
		LIMIT $` + fmt.Sprint(len(args)-1) + ` OFFSET $` + fmt.Sprint(len(args))

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := []*Report{}
	for rows.Next() {
		item, err := scanReport(rows)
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

func reportListOrderByClause(sort, order string) string {
	column, ok := reportSortColumns[sort]
	if !ok {
		column = reportSortColumns[defaultReportSort]
	}
	direction, ok := listOrders[order]
	if !ok {
		direction = listOrders[defaultListOrder]
	}
	return column + " " + direction + ", id " + direction
}

func (r *Repository) GetByID(ctx context.Context, orgID, id uuid.UUID) (*Report, error) {
	const query = `
		SELECT id, organization_id, type, name, description, parameters, content,
			generated_by, generated_at, created_at, updated_at
		FROM reports
		WHERE organization_id = $1 AND id = $2`

	report, err := scanReport(r.pool.QueryRow(ctx, query, orgID, id))
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return report, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanReport(row rowScanner) (*Report, error) {
	var report Report
	var reportType string
	var parameters []byte
	var content []byte

	err := row.Scan(
		&report.ID,
		&report.OrganizationID,
		&reportType,
		&report.Name,
		&report.Description,
		&parameters,
		&content,
		&report.GeneratedBy,
		&report.GeneratedAt,
		&report.CreatedAt,
		&report.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	report.Type = ReportType(reportType)
	report.Parameters = json.RawMessage(parameters)
	if len(report.Parameters) == 0 {
		report.Parameters = json.RawMessage("{}")
	}
	report.Content = json.RawMessage(content)
	return &report, nil
}

func translateRepositoryError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// Record authorization of a representation, not proof of receipt or printing.
// Never duplicate report names, filters or contents in the activity stream.
func (r *Repository) RecordExport(ctx context.Context, org, id, actor uuid.UUID, format string) error {
	tag, err := r.pool.Exec(ctx, `INSERT INTO audit_logs(organization_id,user_id,action,entity_type,entity_id,metadata)
 SELECT organization_id,$3,'export_requested','report',id,jsonb_build_object('format',$4::text)
 FROM reports WHERE organization_id=$1 AND id=$2`, org, id, actor, format)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return ErrNotFound
	}
	return nil
}
