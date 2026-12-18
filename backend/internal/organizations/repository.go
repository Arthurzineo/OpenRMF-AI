package organizations

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Create(ctx context.Context, name, slug *string, description *string) (*Organization, error) {
	const query = `
		INSERT INTO organizations (name, slug, description)
		VALUES ($1, $2, $3)
		RETURNING id, name, slug, description, created_at, updated_at`

	org, err := scanOrganization(r.pool.QueryRow(ctx, query, name, slug, description))
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return org, nil
}

func (r *Repository) CreateInTx(ctx context.Context, tx pgx.Tx, name, slug *string, description *string) (*Organization, error) {
	const query = `
		INSERT INTO organizations (name, slug, description)
		VALUES ($1, $2, $3)
		RETURNING id, name, slug, description, created_at, updated_at`

	org, err := scanOrganization(tx.QueryRow(ctx, query, name, slug, description))
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return org, nil
}

func (r *Repository) GetByID(ctx context.Context, id uuid.UUID) (*Organization, error) {
	const query = `
		SELECT id, name, slug, description, created_at, updated_at
		FROM organizations
		WHERE id = $1`

	org, err := scanOrganization(r.pool.QueryRow(ctx, query, id))
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return org, nil
}

func (r *Repository) GetByUser(ctx context.Context, userID uuid.UUID) ([]OrgWithRole, error) {
	const query = `
		SELECT o.id, o.name, o.slug, o.description, o.created_at, o.updated_at, m.role
		FROM organizations o
		INNER JOIN organization_members m ON m.organization_id = o.id
		WHERE m.user_id = $1
		ORDER BY o.name`

	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var orgs []OrgWithRole
	for rows.Next() {
		var org OrgWithRole
		err := rows.Scan(
			&org.ID,
			&org.Name,
			&org.Slug,
			&org.Description,
			&org.CreatedAt,
			&org.UpdatedAt,
			&org.Role,
		)
		if err != nil {
			return nil, err
		}
		orgs = append(orgs, org)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return orgs, nil
}

func (r *Repository) SlugExists(ctx context.Context, slug string) (bool, error) {
	const query = `SELECT EXISTS (SELECT 1 FROM organizations WHERE slug = $1)`

	var exists bool
	if err := r.pool.QueryRow(ctx, query, slug).Scan(&exists); err != nil {
		return false, err
	}
	return exists, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanOrganization(row rowScanner) (*Organization, error) {
	var org Organization
	err := row.Scan(
		&org.ID,
		&org.Name,
		&org.Slug,
		&org.Description,
		&org.CreatedAt,
		&org.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}
	return &org, nil
}

func translateRepositoryError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
