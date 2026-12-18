package map_assessments

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Repository struct {
	pool *pgxpool.Pool
}

type UpdatePatch struct {
	Purpose                 *string
	ContextOfUse            *string
	ExpectedBenefits        *string
	NonAIAlternatives       *string
	DirectUsers             *string
	IndirectlyAffectedUsers *string
	InternalStakeholders    *string
	ExternalStakeholders    *string
	InputDataDescription    *string
	OutputDataDescription   *string
	PersonalData            *bool
	SensitiveData           *bool
	ExternalDependencies    *string
	Vendors                 *string
	Integrations            *string
	KnownLimitations        *string
	MisuseScenarios         *string
	PotentialImpacts        *string
	HumanOversight          *string
	DocumentationStatus     *string
	Status                  *string
}

func NewRepository(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Create(ctx context.Context, orgID, projectID uuid.UUID, item *MapAssessment) (*MapAssessment, error) {
	created, err := insertMapAssessment(ctx, r.pool, orgID, projectID, item)
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return created, nil
}

func (r *Repository) CreateReplacingActive(ctx context.Context, orgID, projectID uuid.UUID, item *MapAssessment) (*MapAssessment, error) {
	tx, err := r.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)

	const replaceQuery = `
		UPDATE map_assessments
		SET status = 'replaced', updated_at = now()
		WHERE organization_id = $1 AND project_id = $2 AND status != 'replaced'`
	if _, err := tx.Exec(ctx, replaceQuery, orgID, projectID); err != nil {
		return nil, err
	}

	created, err := insertMapAssessment(ctx, tx, orgID, projectID, item)
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return created, nil
}

type queryRower interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

func insertMapAssessment(ctx context.Context, db queryRower, orgID, projectID uuid.UUID, item *MapAssessment) (*MapAssessment, error) {
	const query = `
		INSERT INTO map_assessments (
			organization_id, project_id, purpose, context_of_use, expected_benefits, non_ai_alternatives, direct_users,
			indirectly_affected_users, internal_stakeholders, external_stakeholders,
			input_data_description, output_data_description, personal_data, sensitive_data,
			external_dependencies, vendors, integrations, known_limitations,
			misuse_scenarios, potential_impacts, human_oversight, documentation_status, status
		)
		VALUES (
			$1, $2, $3, $4, $5, $6, $7,
			$8, $9, $10,
			$11, $12, $13, $14,
			$15, $16, $17, $18,
			$19, $20, $21, $22, $23
		)
		RETURNING id, organization_id, project_id, purpose, context_of_use, expected_benefits, non_ai_alternatives, direct_users,
			indirectly_affected_users, internal_stakeholders, external_stakeholders,
			input_data_description, output_data_description, personal_data, sensitive_data,
			external_dependencies, vendors, integrations, known_limitations,
			misuse_scenarios, potential_impacts, human_oversight, documentation_status,
			status, created_at, updated_at`

	return scanMapAssessment(db.QueryRow(ctx, query,
		orgID,
		projectID,
		item.Purpose,
		item.ContextOfUse,
		item.ExpectedBenefits,
		item.NonAIAlternatives,
		item.DirectUsers,
		item.IndirectlyAffectedUsers,
		item.InternalStakeholders,
		item.ExternalStakeholders,
		item.InputDataDescription,
		item.OutputDataDescription,
		item.PersonalData,
		item.SensitiveData,
		item.ExternalDependencies,
		item.Vendors,
		item.Integrations,
		item.KnownLimitations,
		item.MisuseScenarios,
		item.PotentialImpacts,
		item.HumanOversight,
		item.DocumentationStatus,
		item.Status,
	))
}

func (r *Repository) GetByID(ctx context.Context, orgID, id uuid.UUID) (*MapAssessment, error) {
	const query = `
		SELECT id, organization_id, project_id, purpose, context_of_use, expected_benefits, non_ai_alternatives, direct_users,
			indirectly_affected_users, internal_stakeholders, external_stakeholders,
			input_data_description, output_data_description, personal_data, sensitive_data,
			external_dependencies, vendors, integrations, known_limitations,
			misuse_scenarios, potential_impacts, human_oversight, documentation_status,
			status, created_at, updated_at
		FROM map_assessments
		WHERE organization_id = $1 AND id = $2`

	item, err := scanMapAssessment(r.pool.QueryRow(ctx, query, orgID, id))
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return item, nil
}

func (r *Repository) GetActiveByProject(ctx context.Context, orgID, projectID uuid.UUID) (*MapAssessment, error) {
	const query = `
		SELECT id, organization_id, project_id, purpose, context_of_use, expected_benefits, non_ai_alternatives, direct_users,
			indirectly_affected_users, internal_stakeholders, external_stakeholders,
			input_data_description, output_data_description, personal_data, sensitive_data,
			external_dependencies, vendors, integrations, known_limitations,
			misuse_scenarios, potential_impacts, human_oversight, documentation_status,
			status, created_at, updated_at
		FROM map_assessments
		WHERE organization_id = $1 AND project_id = $2 AND status != 'replaced'
		ORDER BY created_at DESC, id DESC
		LIMIT 1`

	item, err := scanMapAssessment(r.pool.QueryRow(ctx, query, orgID, projectID))
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return item, nil
}

func (r *Repository) Update(ctx context.Context, orgID, id uuid.UUID, patch UpdatePatch) (*MapAssessment, error) {
	set := []string{}
	args := []any{orgID, id}
	add := func(column string, value any) {
		args = append(args, value)
		set = append(set, fmt.Sprintf("%s = $%d", column, len(args)))
	}

	if patch.Purpose != nil {
		add("purpose", *patch.Purpose)
	}
	if patch.ContextOfUse != nil {
		add("context_of_use", *patch.ContextOfUse)
	}
	if patch.ExpectedBenefits != nil {
		add("expected_benefits", *patch.ExpectedBenefits)
	}
	if patch.NonAIAlternatives != nil {
		add("non_ai_alternatives", *patch.NonAIAlternatives)
	}
	if patch.DirectUsers != nil {
		add("direct_users", *patch.DirectUsers)
	}
	if patch.IndirectlyAffectedUsers != nil {
		add("indirectly_affected_users", *patch.IndirectlyAffectedUsers)
	}
	if patch.InternalStakeholders != nil {
		add("internal_stakeholders", *patch.InternalStakeholders)
	}
	if patch.ExternalStakeholders != nil {
		add("external_stakeholders", *patch.ExternalStakeholders)
	}
	if patch.InputDataDescription != nil {
		add("input_data_description", *patch.InputDataDescription)
	}
	if patch.OutputDataDescription != nil {
		add("output_data_description", *patch.OutputDataDescription)
	}
	if patch.PersonalData != nil {
		add("personal_data", *patch.PersonalData)
	}
	if patch.SensitiveData != nil {
		add("sensitive_data", *patch.SensitiveData)
	}
	if patch.ExternalDependencies != nil {
		add("external_dependencies", *patch.ExternalDependencies)
	}
	if patch.Vendors != nil {
		add("vendors", *patch.Vendors)
	}
	if patch.Integrations != nil {
		add("integrations", *patch.Integrations)
	}
	if patch.KnownLimitations != nil {
		add("known_limitations", *patch.KnownLimitations)
	}
	if patch.MisuseScenarios != nil {
		add("misuse_scenarios", *patch.MisuseScenarios)
	}
	if patch.PotentialImpacts != nil {
		add("potential_impacts", *patch.PotentialImpacts)
	}
	if patch.HumanOversight != nil {
		add("human_oversight", *patch.HumanOversight)
	}
	if patch.DocumentationStatus != nil {
		add("documentation_status", *patch.DocumentationStatus)
	}
	if patch.Status != nil {
		add("status", *patch.Status)
	}

	set = append(set, "updated_at = now()")
	query := `
		UPDATE map_assessments
		SET ` + strings.Join(set, ", ") + `
		WHERE organization_id = $1 AND id = $2
		RETURNING id, organization_id, project_id, purpose, context_of_use, expected_benefits, non_ai_alternatives, direct_users,
			indirectly_affected_users, internal_stakeholders, external_stakeholders,
			input_data_description, output_data_description, personal_data, sensitive_data,
			external_dependencies, vendors, integrations, known_limitations,
			misuse_scenarios, potential_impacts, human_oversight, documentation_status,
			status, created_at, updated_at`

	item, err := scanMapAssessment(r.pool.QueryRow(ctx, query, args...))
	if err != nil {
		return nil, translateRepositoryError(err)
	}
	return item, nil
}

func (r *Repository) Delete(ctx context.Context, orgID, id uuid.UUID) error {
	const query = `DELETE FROM map_assessments WHERE organization_id = $1 AND id = $2`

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

func scanMapAssessment(row rowScanner) (*MapAssessment, error) {
	var item MapAssessment
	var status string

	err := row.Scan(
		&item.ID,
		&item.OrganizationID,
		&item.ProjectID,
		&item.Purpose,
		&item.ContextOfUse,
		&item.ExpectedBenefits,
		&item.NonAIAlternatives,
		&item.DirectUsers,
		&item.IndirectlyAffectedUsers,
		&item.InternalStakeholders,
		&item.ExternalStakeholders,
		&item.InputDataDescription,
		&item.OutputDataDescription,
		&item.PersonalData,
		&item.SensitiveData,
		&item.ExternalDependencies,
		&item.Vendors,
		&item.Integrations,
		&item.KnownLimitations,
		&item.MisuseScenarios,
		&item.PotentialImpacts,
		&item.HumanOversight,
		&item.DocumentationStatus,
		&status,
		&item.CreatedAt,
		&item.UpdatedAt,
	)
	if err != nil {
		return nil, err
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
