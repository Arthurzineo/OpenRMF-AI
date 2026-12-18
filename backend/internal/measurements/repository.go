package measurements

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
)

type Repository struct {
	pool *pgxpool.Pool
}

type ListFilters struct {
	Sort     string
	Order    string
	Page     int
	PageSize int
}

type UpdatePatch struct {
	InherentImpact      *int
	InherentProbability *int
	InherentScore       *int
	InherentScoreSet    bool
	ResidualImpact      *int
	ResidualProbability *int
	ResidualScore       *int
	ResidualScoreSet    bool
	ConfidenceLevel     *string
	Detectability       *string
	ExistingControls    *string
	Notes               *string
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Create(ctx context.Context, item *Measurement) (*Measurement, error) {
	created, err := create(ctx, r.pool, item)
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return created, nil
}

func (r *Repository) CreateInTx(ctx context.Context, tx pgx.Tx, item *Measurement) (*Measurement, error) {
	created, err := create(ctx, tx, item)
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return created, nil
}

func create(ctx context.Context, q queryRower, item *Measurement) (*Measurement, error) {
	const query = `
		INSERT INTO risk_measurements (
			organization_id, risk_id, inherent_impact, inherent_probability, inherent_score,
			residual_impact, residual_probability, residual_score, confidence_level,
			detectability, existing_controls, notes, measured_by
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		RETURNING id, organization_id, risk_id, inherent_impact, inherent_probability,
			inherent_score, residual_impact, residual_probability, residual_score,
			confidence_level, detectability, existing_controls, notes, measured_by,
			created_at, updated_at`

	return scanMeasurement(q.QueryRow(ctx, query,
		item.OrganizationID,
		item.RiskID,
		item.InherentImpact,
		item.InherentProbability,
		item.InherentScore,
		item.ResidualImpact,
		item.ResidualProbability,
		item.ResidualScore,
		confidenceLevelString(item.ConfidenceLevel),
		detectabilityString(item.Detectability),
		item.ExistingControls,
		item.Notes,
		item.MeasuredBy,
	))
}

func (r *Repository) ListByRisk(ctx context.Context, orgID, riskID uuid.UUID, filters ListFilters) ([]*Measurement, int, error) {
	const countQuery = `SELECT count(*) FROM risk_measurements WHERE organization_id = $1 AND risk_id = $2`

	var total int
	if err := r.pool.QueryRow(ctx, countQuery, orgID, riskID).Scan(&total); err != nil {
		return nil, 0, err
	}

	offset := (filters.Page - 1) * filters.PageSize
	orderBy := measurementListOrderByClause(filters.Sort, filters.Order)
	query := `
		SELECT id, organization_id, risk_id, inherent_impact, inherent_probability,
			inherent_score, residual_impact, residual_probability, residual_score,
			confidence_level, detectability, existing_controls, notes, measured_by,
			created_at, updated_at
		FROM risk_measurements
		WHERE organization_id = $1 AND risk_id = $2
		ORDER BY ` + orderBy + `
		LIMIT $3 OFFSET $4`

	rows, err := r.pool.Query(ctx, query, orgID, riskID, filters.PageSize, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	items := []*Measurement{}
	for rows.Next() {
		item, err := scanMeasurement(rows)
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

// LatestByRiskIDs returns at most one measurement per requested risk in one
// tenant-scoped query. It is used by the risk-register report to avoid N+1 reads.
func (r *Repository) LatestByRiskIDs(ctx context.Context, orgID uuid.UUID, riskIDs []uuid.UUID) (map[uuid.UUID]*Measurement, error) {
	result := make(map[uuid.UUID]*Measurement)
	if len(riskIDs) == 0 {
		return result, nil
	}
	const query = `
		SELECT DISTINCT ON (risk_id)
			id, organization_id, risk_id, inherent_impact, inherent_probability,
			inherent_score, residual_impact, residual_probability, residual_score,
			confidence_level, detectability, existing_controls, notes, measured_by,
			created_at, updated_at
		FROM risk_measurements
		WHERE organization_id = $1 AND risk_id = ANY($2)
		ORDER BY risk_id, created_at DESC, id DESC`
	rows, err := r.pool.Query(ctx, query, orgID, riskIDs)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		item, err := scanMeasurement(rows)
		if err != nil {
			return nil, err
		}
		result[item.RiskID] = item
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func measurementListOrderByClause(sort, order string) string {
	column, ok := measurementSortColumns[sort]
	if !ok {
		column = measurementSortColumns[defaultMeasurementSort]
	}
	direction, ok := listOrders[order]
	if !ok {
		direction = listOrders[defaultListOrder]
	}
	return column + " " + direction + ", id " + direction
}

func (r *Repository) GetByID(ctx context.Context, orgID, id uuid.UUID) (*Measurement, error) {
	return getByID(ctx, r.pool, orgID, id)
}

func (r *Repository) GetByIDInTx(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) (*Measurement, error) {
	return getByID(ctx, tx, orgID, id)
}

func getByID(ctx context.Context, q queryRower, orgID, id uuid.UUID) (*Measurement, error) {
	const query = `
		SELECT id, organization_id, risk_id, inherent_impact, inherent_probability,
			inherent_score, residual_impact, residual_probability, residual_score,
			confidence_level, detectability, existing_controls, notes, measured_by,
			created_at, updated_at
		FROM risk_measurements
		WHERE organization_id = $1 AND id = $2`

	item, err := scanMeasurement(q.QueryRow(ctx, query, orgID, id))
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return item, nil
}

// LatestScoredByRiskInTx ignores observational measurements without a score.
// Created-at order is the authoritative measurement chronology; editing an
// older record must not silently make it the current risk score.
func (r *Repository) LatestScoredByRiskInTx(ctx context.Context, tx pgx.Tx, orgID, riskID uuid.UUID) (*Measurement, error) {
	const query = `
		SELECT id, organization_id, risk_id, inherent_impact, inherent_probability,
			inherent_score, residual_impact, residual_probability, residual_score,
			confidence_level, detectability, existing_controls, notes, measured_by,
			created_at, updated_at
		FROM risk_measurements
		WHERE organization_id = $1 AND risk_id = $2
			AND (residual_score IS NOT NULL OR inherent_score IS NOT NULL)
		ORDER BY created_at DESC, id DESC
		LIMIT 1`
	item, err := scanMeasurement(tx.QueryRow(ctx, query, orgID, riskID))
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return item, nil
}

func (r *Repository) Update(ctx context.Context, orgID, id uuid.UUID, patch UpdatePatch) (*Measurement, error) {
	item, err := update(ctx, r.pool, orgID, id, patch)
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return item, nil
}

func (r *Repository) UpdateInTx(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID, patch UpdatePatch) (*Measurement, error) {
	item, err := update(ctx, tx, orgID, id, patch)
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return item, nil
}

func update(ctx context.Context, q queryRower, orgID, id uuid.UUID, patch UpdatePatch) (*Measurement, error) {
	set := []string{}
	args := []any{orgID, id}
	add := func(column string, value any) {
		args = append(args, value)
		set = append(set, fmt.Sprintf("%s = $%d", column, len(args)))
	}

	if patch.InherentImpact != nil {
		add("inherent_impact", *patch.InherentImpact)
	}
	if patch.InherentProbability != nil {
		add("inherent_probability", *patch.InherentProbability)
	}
	if patch.InherentScoreSet {
		add("inherent_score", patch.InherentScore)
	}
	if patch.ResidualImpact != nil {
		add("residual_impact", *patch.ResidualImpact)
	}
	if patch.ResidualProbability != nil {
		add("residual_probability", *patch.ResidualProbability)
	}
	if patch.ResidualScoreSet {
		add("residual_score", patch.ResidualScore)
	}
	if patch.ConfidenceLevel != nil {
		add("confidence_level", *patch.ConfidenceLevel)
	}
	if patch.Detectability != nil {
		add("detectability", *patch.Detectability)
	}
	if patch.ExistingControls != nil {
		add("existing_controls", *patch.ExistingControls)
	}
	if patch.Notes != nil {
		add("notes", *patch.Notes)
	}

	set = append(set, "updated_at = now()")
	query := `
		UPDATE risk_measurements
		SET ` + strings.Join(set, ", ") + `
		WHERE organization_id = $1 AND id = $2
		RETURNING id, organization_id, risk_id, inherent_impact, inherent_probability,
			inherent_score, residual_impact, residual_probability, residual_score,
			confidence_level, detectability, existing_controls, notes, measured_by,
			created_at, updated_at`

	return scanMeasurement(q.QueryRow(ctx, query, args...))
}

func (r *Repository) Delete(ctx context.Context, orgID, id uuid.UUID) error {
	return deleteMeasurement(ctx, r.pool, orgID, id)
}

func (r *Repository) DeleteInTx(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) error {
	return deleteMeasurement(ctx, tx, orgID, id)
}

type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func deleteMeasurement(ctx context.Context, q execer, orgID, id uuid.UUID) error {
	const query = `DELETE FROM risk_measurements WHERE organization_id = $1 AND id = $2`

	tag, err := q.Exec(ctx, query, orgID, id)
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

type queryRower interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func scanMeasurement(row rowScanner) (*Measurement, error) {
	var item Measurement
	var confidenceLevel sql.NullString
	var detectability sql.NullString

	err := row.Scan(
		&item.ID,
		&item.OrganizationID,
		&item.RiskID,
		&item.InherentImpact,
		&item.InherentProbability,
		&item.InherentScore,
		&item.ResidualImpact,
		&item.ResidualProbability,
		&item.ResidualScore,
		&confidenceLevel,
		&detectability,
		&item.ExistingControls,
		&item.Notes,
		&item.MeasuredBy,
		&item.CreatedAt,
		&item.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	if confidenceLevel.Valid {
		value := ConfidenceLevel(confidenceLevel.String)
		item.ConfidenceLevel = &value
	}
	if detectability.Valid {
		value := Detectability(detectability.String)
		item.Detectability = &value
	}

	return &item, nil
}

func translateRepositoryError(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}
