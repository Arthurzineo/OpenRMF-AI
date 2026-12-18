package evidences

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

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
	Begin(ctx context.Context) (pgx.Tx, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

type ListFilters struct {
	DashboardAlert    bool
	EvidenceType      *string
	ReviewStatus      *string
	RelatedEntityType *string
	Sort              string
	Order             string
	Page              int
	PageSize          int
}

func (r *Repository) Create(ctx context.Context, item *Evidence) (*Evidence, error) {
	const query = `
		INSERT INTO evidences (
			id, organization_id, related_entity_type, related_entity_id, evidence_type,
			file_path, file_name, mime_type, file_size_bytes, url, description,
			valid_until, review_status, uploaded_by
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14)
		RETURNING id, organization_id, related_entity_type, related_entity_id,
			evidence_type, file_path, file_name, mime_type, file_size_bytes, url,
			description, valid_until, review_status, uploaded_by, reviewed_by, reviewed_at,
			created_at, updated_at`

	created, err := scanEvidence(r.pool.QueryRow(ctx, query,
		item.ID,
		item.OrganizationID,
		item.RelatedEntityType,
		item.RelatedEntityID,
		item.EvidenceType,
		item.FilePath,
		item.FileName,
		item.MimeType,
		item.FileSizeBytes,
		item.URL,
		item.Description,
		item.ValidUntil,
		item.ReviewStatus,
		item.UploadedBy,
	))
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return created, nil
}

func (r *Repository) List(ctx context.Context, orgID uuid.UUID, filters ListFilters) ([]*Evidence, int, error) {
	where := []string{"organization_id = $1"}
	if filters.DashboardAlert {
		where = append(where, `review_status='approved' AND valid_until BETWEEN now() AND now()+interval '30 days'`)
	}
	args := []any{orgID}

	if filters.EvidenceType != nil {
		args = append(args, *filters.EvidenceType)
		where = append(where, fmt.Sprintf("evidence_type = $%d", len(args)))
	}
	if filters.ReviewStatus != nil {
		args = append(args, *filters.ReviewStatus)
		where = append(where, fmt.Sprintf("review_status = $%d", len(args)))
	}
	if filters.RelatedEntityType != nil {
		args = append(args, *filters.RelatedEntityType)
		where = append(where, fmt.Sprintf("related_entity_type = $%d", len(args)))
	}

	whereSQL := strings.Join(where, " AND ")
	countQuery := "SELECT count(*) FROM evidences WHERE " + whereSQL

	var total int
	if err := r.pool.QueryRow(ctx, countQuery, args...).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (filters.Page - 1) * filters.PageSize
	args = append(args, filters.PageSize, offset)
	orderBy := evidenceListOrderByClause(filters.Sort, filters.Order)
	query := `
		SELECT id, organization_id, related_entity_type, related_entity_id,
			evidence_type, file_path, file_name, mime_type, file_size_bytes, url,
			description, valid_until, review_status, uploaded_by, reviewed_by, reviewed_at,
			created_at, updated_at
		FROM evidences
		WHERE ` + whereSQL + `
		ORDER BY ` + orderBy + `
		LIMIT $` + fmt.Sprint(len(args)-1) + ` OFFSET $` + fmt.Sprint(len(args))

	rows, err := r.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := []*Evidence{}
	for rows.Next() {
		item, err := scanEvidence(rows)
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

func evidenceListOrderByClause(sort, order string) string {
	column, ok := evidenceSortColumns[sort]
	if !ok {
		column = evidenceSortColumns[defaultEvidenceSort]
	}
	direction, ok := listOrders[order]
	if !ok {
		direction = listOrders[defaultListOrder]
	}
	return column + " " + direction + ", id " + direction
}

func (r *Repository) ListByRelated(ctx context.Context, orgID uuid.UUID, entityType RelatedEntityType, entityID uuid.UUID) ([]*Evidence, error) {
	const query = `
		SELECT id, organization_id, related_entity_type, related_entity_id,
			evidence_type, file_path, file_name, mime_type, file_size_bytes, url,
			description, valid_until, review_status, uploaded_by, reviewed_by, reviewed_at,
			created_at, updated_at
		FROM evidences
		WHERE organization_id = $1 AND related_entity_type = $2 AND related_entity_id = $3
		ORDER BY created_at DESC, id DESC`

	rows, err := r.pool.Query(ctx, query, orgID, string(entityType), entityID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := []*Evidence{}
	for rows.Next() {
		item, err := scanEvidence(rows)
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

func (r *Repository) GetByID(ctx context.Context, orgID, id uuid.UUID) (*Evidence, error) {
	const query = `
		SELECT id, organization_id, related_entity_type, related_entity_id,
			evidence_type, file_path, file_name, mime_type, file_size_bytes, url,
			description, valid_until, review_status, uploaded_by, reviewed_by, reviewed_at,
			created_at, updated_at
		FROM evidences
		WHERE organization_id = $1 AND id = $2`

	item, err := scanEvidence(r.pool.QueryRow(ctx, query, orgID, id))
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return item, nil
}

func (r *Repository) UpdateReviewStatus(ctx context.Context, orgID, id uuid.UUID, reviewStatus ReviewStatus, reviewedBy *uuid.UUID) (*Evidence, error) {
	set := []string{"review_status = $3", "updated_at = now()"}
	args := []any{orgID, id, string(reviewStatus)}
	if reviewedBy != nil {
		args = append(args, *reviewedBy)
		set = append(set, fmt.Sprintf("reviewed_by = $%d", len(args)), "reviewed_at = now()")
	}

	query := `
		UPDATE evidences
		SET ` + strings.Join(set, ", ") + `
		WHERE organization_id = $1 AND id = $2
		RETURNING id, organization_id, related_entity_type, related_entity_id,
			evidence_type, file_path, file_name, mime_type, file_size_bytes, url,
			description, valid_until, review_status, uploaded_by, reviewed_by, reviewed_at,
			created_at, updated_at`

	item, err := scanEvidence(r.pool.QueryRow(ctx, query, args...))
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return item, nil
}

func (r *Repository) MarkExpired(ctx context.Context) (int64, error) {
	const query = `
		UPDATE evidences
		SET review_status = 'expired', updated_at = now()
		WHERE valid_until IS NOT NULL
			AND valid_until < now()
			AND review_status = 'approved'`

	tag, err := r.pool.Exec(ctx, query)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (r *Repository) MarkExpiredForOrg(ctx context.Context, orgID uuid.UUID) (int64, error) {
	const query = `
		UPDATE evidences
		SET review_status = 'expired', updated_at = now()
		WHERE valid_until IS NOT NULL
			AND valid_until < now()
			AND review_status = 'approved'
			AND organization_id = $1`

	tag, err := r.pool.Exec(ctx, query, orgID)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (r *Repository) Delete(ctx context.Context, orgID, id uuid.UUID) error {
	const query = `DELETE FROM evidences WHERE organization_id = $1 AND id = $2`

	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if actorID, ok := auth.UserIDFrom(ctx); ok && actorID != uuid.Nil {
		var setting string
		if err := tx.QueryRow(ctx, `SELECT set_config('openrmf.actor_user_id', $1, true)`, actorID.String()).Scan(&setting); err != nil {
			return err
		}
	}
	tag, err := tx.Exec(ctx, query, orgID, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return tx.Commit(ctx)
}

func (r *Repository) DeleteByRelatedEntity(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, relatedType RelatedEntityType, relatedID uuid.UUID) (int64, error) {
	const query = `
		DELETE FROM evidences
		WHERE organization_id = $1
			AND related_entity_type = $2
			AND related_entity_id = $3`

	tag, err := tx.Exec(ctx, query, orgID, string(relatedType), relatedID)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}

func (r *Repository) Stats(ctx context.Context, orgID uuid.UUID) (StatsResult, error) {
	const query = `
		SELECT
			COUNT(*),
			COUNT(*) FILTER (WHERE review_status = $2),
			COUNT(*) FILTER (WHERE review_status = $3)
		FROM evidences
		WHERE organization_id = $1`

	var stats StatsResult
	if err := r.pool.QueryRow(ctx, query,
		orgID,
		string(ReviewStatusPending),
		string(ReviewStatusExpired),
	).Scan(&stats.Total, &stats.Pending, &stats.Expired); err != nil {
		return StatsResult{}, err
	}
	return stats, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanEvidence(row rowScanner) (*Evidence, error) {
	var item Evidence
	var relatedEntityType string
	var evidenceType string
	var reviewStatus string
	var filePath sql.NullString
	var fileName sql.NullString
	var mimeType sql.NullString
	var fileSizeBytes sql.NullInt64
	var url sql.NullString
	var description sql.NullString
	var validUntil *time.Time

	err := row.Scan(
		&item.ID,
		&item.OrganizationID,
		&relatedEntityType,
		&item.RelatedEntityID,
		&evidenceType,
		&filePath,
		&fileName,
		&mimeType,
		&fileSizeBytes,
		&url,
		&description,
		&validUntil,
		&reviewStatus,
		&item.UploadedBy,
		&item.ReviewedBy,
		&item.ReviewedAt,
		&item.CreatedAt,
		&item.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	item.RelatedEntityType = RelatedEntityType(relatedEntityType)
	item.EvidenceType = EvidenceType(evidenceType)
	item.ReviewStatus = ReviewStatus(reviewStatus)
	if filePath.Valid {
		item.FilePath = &filePath.String
	}
	if fileName.Valid {
		item.FileName = &fileName.String
	}
	if mimeType.Valid {
		item.MimeType = &mimeType.String
	}
	if fileSizeBytes.Valid {
		item.FileSizeBytes = &fileSizeBytes.Int64
	}
	if url.Valid {
		item.URL = &url.String
	}
	if description.Valid {
		item.Description = &description.String
	}
	item.ValidUntil = validUntil

	return &item, nil
}

func translateRepositoryError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
