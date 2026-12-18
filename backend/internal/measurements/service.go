package measurements

import (
	"context"
	"errors"
	"strings"

	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/audit"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/risks"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/validate"
)

const (
	defaultPage            = 1
	defaultPageSize        = 20
	maxPageSize            = 100
	defaultMeasurementSort = "created_at"
	defaultListOrder       = "desc"
)

var measurementSortColumns = map[string]string{
	"created_at":       "created_at",
	"updated_at":       "updated_at",
	"inherent_score":   "inherent_score",
	"residual_score":   "residual_score",
	"confidence_level": "confidence_level",
}

var listOrders = map[string]string{
	"asc":  "ASC",
	"desc": "DESC",
}

type Service struct {
	repo      measurementRepository
	risksRepo riskRepository
	pool      txBeginner
}

type measurementRepository interface {
	Create(ctx context.Context, item *Measurement) (*Measurement, error)
	CreateInTx(ctx context.Context, tx pgx.Tx, item *Measurement) (*Measurement, error)
	ListByRisk(ctx context.Context, orgID, riskID uuid.UUID, filters ListFilters) ([]*Measurement, int, error)
	GetByID(ctx context.Context, orgID, id uuid.UUID) (*Measurement, error)
	GetByIDInTx(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) (*Measurement, error)
	LatestScoredByRiskInTx(ctx context.Context, tx pgx.Tx, orgID, riskID uuid.UUID) (*Measurement, error)
	Update(ctx context.Context, orgID, id uuid.UUID, patch UpdatePatch) (*Measurement, error)
	UpdateInTx(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID, patch UpdatePatch) (*Measurement, error)
	Delete(ctx context.Context, orgID, id uuid.UUID) error
	DeleteInTx(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) error
}

type riskRepository interface {
	GetByID(ctx context.Context, orgID, id uuid.UUID) (*risks.Risk, error)
	LockInTx(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) error
	UpdateInTx(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID, patch risks.UpdatePatch) (*risks.Risk, error)
}

type txBeginner interface {
	BeginTx(ctx context.Context, txOptions pgx.TxOptions) (pgx.Tx, error)
}

func NewService(repo *Repository, risksRepo *risks.Repository, pool *pgxpool.Pool) *Service {
	return &Service{repo: repo, risksRepo: risksRepo, pool: pool}
}

func (s *Service) CreateForRisk(ctx context.Context, orgID, riskID, callerUserID uuid.UUID, req CreateRequest) (*Measurement, map[string][]string, error) {
	if fields, err := req.Validate(); err != nil {
		return nil, fields, err
	}

	item := &Measurement{
		OrganizationID:      orgID,
		RiskID:              riskID,
		InherentImpact:      req.InherentImpact,
		InherentProbability: req.InherentProbability,
		InherentScore:       computeScorePointer(req.InherentImpact, req.InherentProbability),
		ResidualImpact:      req.ResidualImpact,
		ResidualProbability: req.ResidualProbability,
		ResidualScore:       computeScorePointer(req.ResidualImpact, req.ResidualProbability),
		ConfidenceLevel:     confidenceLevelPointer(req.ConfidenceLevel),
		Detectability:       detectabilityPointer(req.Detectability),
		ExistingControls:    req.ExistingControls,
		Notes:               req.Notes,
		MeasuredBy:          &callerUserID,
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback(ctx)
	if err := s.risksRepo.LockInTx(ctx, tx, orgID, riskID); err != nil {
		return nil, nil, translateRiskError(err)
	}

	created, err := s.repo.CreateInTx(ctx, tx, item)
	if err != nil {
		return nil, nil, err
	}
	if err := s.updateRiskFromMeasurement(ctx, tx, created); err != nil {
		return nil, nil, err
	}
	if err := recordMeasurementMutationTx(ctx, tx, orgID, riskID, created.ID, audit.ActionCreated, callerUserID,
		append([]string{"risk_id", "measured_by"}, measurementTouchedFields(UpdateRequest(req))...)); err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, nil, err
	}

	return created, nil, nil
}

func (s *Service) ListForRisk(ctx context.Context, orgID, riskID uuid.UUID, page, pageSize int, sort, order string) ([]*Measurement, int, error) {
	if _, err := s.risksRepo.GetByID(ctx, orgID, riskID); err != nil {
		return nil, 0, translateRiskError(err)
	}
	return s.repo.ListByRisk(ctx, orgID, riskID, ListFilters{
		Sort:     normalizeMeasurementSort(sort),
		Order:    normalizeListOrder(order),
		Page:     normalizePage(page),
		PageSize: normalizePageSize(pageSize),
	})
}

func (s *Service) Get(ctx context.Context, orgID, id uuid.UUID) (*Measurement, error) {
	return s.repo.GetByID(ctx, orgID, id)
}

func (s *Service) Update(ctx context.Context, orgID, id uuid.UUID, _ auth.Role, _ uuid.UUID, req UpdateRequest) (*Measurement, map[string][]string, error) {
	if fields, err := req.Validate(); err != nil {
		return nil, fields, err
	}

	existing, err := s.repo.GetByID(ctx, orgID, id)
	if err != nil {
		return nil, nil, err
	}

	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, nil, err
	}
	defer tx.Rollback(ctx)
	if err := s.risksRepo.LockInTx(ctx, tx, orgID, existing.RiskID); err != nil {
		return nil, nil, translateRiskError(err)
	}
	// Re-read after acquiring the risk lock: another measurement mutation may
	// have completed while this request was waiting for that lock.
	existing, err = s.repo.GetByIDInTx(ctx, tx, orgID, id)
	if err != nil {
		return nil, nil, err
	}

	patch := UpdatePatch{
		InherentImpact:      req.InherentImpact,
		InherentProbability: req.InherentProbability,
		InherentScore:       computeScorePointer(effectiveInt(req.InherentImpact, existing.InherentImpact), effectiveInt(req.InherentProbability, existing.InherentProbability)),
		InherentScoreSet:    true,
		ResidualImpact:      req.ResidualImpact,
		ResidualProbability: req.ResidualProbability,
		ResidualScore:       computeScorePointer(effectiveInt(req.ResidualImpact, existing.ResidualImpact), effectiveInt(req.ResidualProbability, existing.ResidualProbability)),
		ResidualScoreSet:    true,
		ConfidenceLevel:     trimStringPointer(req.ConfidenceLevel),
		Detectability:       trimStringPointer(req.Detectability),
		ExistingControls:    req.ExistingControls,
		Notes:               req.Notes,
	}

	item, err := s.repo.UpdateInTx(ctx, tx, orgID, id, patch)
	if err != nil {
		return nil, nil, err
	}
	if item.InherentScore != nil || item.ResidualScore != nil {
		if err := s.reconcileRiskFromLatest(ctx, tx, orgID, item.RiskID); err != nil {
			return nil, nil, err
		}
	}
	if err := recordMeasurementMutationTx(ctx, tx, orgID, item.RiskID, item.ID, audit.ActionUpdated, uuid.Nil, measurementTouchedFields(req)); err != nil {
		return nil, nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, nil, err
	}

	return item, nil, nil
}

func (s *Service) Delete(ctx context.Context, orgID, id uuid.UUID) error {
	item, err := s.repo.GetByID(ctx, orgID, id)
	if err != nil {
		return err
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := s.risksRepo.LockInTx(ctx, tx, orgID, item.RiskID); err != nil {
		return translateRiskError(err)
	}
	item, err = s.repo.GetByIDInTx(ctx, tx, orgID, id)
	if err != nil {
		return err
	}
	if err := s.repo.DeleteInTx(ctx, tx, orgID, id); err != nil {
		return err
	}
	if item.InherentScore != nil || item.ResidualScore != nil {
		if err := s.reconcileRiskFromLatest(ctx, tx, orgID, item.RiskID); err != nil {
			return err
		}
	}
	if err := recordMeasurementMutationTx(ctx, tx, orgID, item.RiskID, item.ID, audit.ActionDeleted, uuid.Nil, []string{}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// The audit event contains identifiers and request correlation only, never
// measurement notes, control descriptions or score details. It shares the
// business transaction: an audit write failure must abort the mutation.
func recordMeasurementMutationTx(ctx context.Context, tx pgx.Tx, orgID, riskID, id uuid.UUID, action string, fallbackActor uuid.UUID, fields []string) error {
	var actor *uuid.UUID
	if userID, ok := auth.UserIDFrom(ctx); ok && userID != uuid.Nil {
		actor = &userID
	} else if fallbackActor != uuid.Nil {
		actor = &fallbackActor
	}
	_, err := tx.Exec(ctx, `INSERT INTO audit_logs
		(organization_id,user_id,action,entity_type,entity_id,metadata)
		VALUES ($1,$2,$3,$4,$5,jsonb_build_object('risk_id',$6::uuid,'request_id',NULLIF($7::text,''),'fields',$8::text[]))`,
		orgID, actor, action, audit.EntityMeasurement, id, riskID, chimiddleware.GetReqID(ctx), fields)
	return err
}

func measurementTouchedFields(req UpdateRequest) []string {
	fields := make([]string, 0, 9)
	if req.InherentImpact != nil {
		fields = append(fields, "inherent_impact")
	}
	if req.InherentProbability != nil {
		fields = append(fields, "inherent_probability")
	}
	if req.InherentImpact != nil || req.InherentProbability != nil {
		fields = append(fields, "inherent_score")
	}
	if req.ResidualImpact != nil {
		fields = append(fields, "residual_impact")
	}
	if req.ResidualProbability != nil {
		fields = append(fields, "residual_probability")
	}
	if req.ResidualImpact != nil || req.ResidualProbability != nil {
		fields = append(fields, "residual_score")
	}
	if req.ConfidenceLevel != nil {
		fields = append(fields, "confidence_level")
	}
	if req.Detectability != nil {
		fields = append(fields, "detectability")
	}
	if req.ExistingControls != nil {
		fields = append(fields, "existing_controls")
	}
	if req.Notes != nil {
		fields = append(fields, "notes")
	}
	return fields
}

func (s *Service) reconcileRiskFromLatest(ctx context.Context, tx pgx.Tx, orgID, riskID uuid.UUID) error {
	latest, err := s.repo.LatestScoredByRiskInTx(ctx, tx, orgID, riskID)
	if errors.Is(err, ErrNotFound) {
		// After removing the final scored measurement there is no defensible
		// derived score to display. An unscored observation does not clear a
		// manually entered risk score because this path is not called for it.
		_, err = s.risksRepo.UpdateInTx(ctx, tx, orgID, riskID, risks.UpdatePatch{
			ImpactSet: true, ProbabilitySet: true, SeveritySet: true,
		})
		return translateRiskError(err)
	}
	if err != nil {
		return err
	}
	return s.updateRiskFromMeasurement(ctx, tx, latest)
}

func (s *Service) updateRiskFromMeasurement(ctx context.Context, tx pgx.Tx, item *Measurement) error {
	patch, ok := riskPatchFromMeasurement(item)
	if !ok {
		return nil
	}
	_, err := s.risksRepo.UpdateInTx(ctx, tx, item.OrganizationID, item.RiskID, patch)
	return translateRiskError(err)
}

func riskPatchFromMeasurement(item *Measurement) (risks.UpdatePatch, bool) {
	if item.ResidualImpact != nil && item.ResidualProbability != nil {
		return riskPatch(item.ResidualImpact, item.ResidualProbability, item.ResidualScore), true
	}
	if item.InherentImpact != nil && item.InherentProbability != nil {
		return riskPatch(item.InherentImpact, item.InherentProbability, item.InherentScore), true
	}
	return risks.UpdatePatch{}, false
}

func riskPatch(impact, probability, score *int) risks.UpdatePatch {
	patch := risks.UpdatePatch{
		Impact:         impact,
		ImpactSet:      true,
		Probability:    probability,
		ProbabilitySet: true,
		SeveritySet:    true,
	}
	if score != nil {
		severity := risks.Severity(*score)
		patch.Severity = &severity
	}
	return patch
}

func normalizePage(page int) int {
	if page < 1 {
		return defaultPage
	}
	return page
}

func normalizePageSize(pageSize int) int {
	if pageSize < 1 {
		return defaultPageSize
	}
	if pageSize > maxPageSize {
		return maxPageSize
	}
	return pageSize
}

func normalizeMeasurementSort(sort string) string {
	if strings.TrimSpace(sort) == "" {
		return defaultMeasurementSort
	}
	return strings.TrimSpace(sort)
}

func normalizeListOrder(order string) string {
	if strings.TrimSpace(order) == "" {
		return defaultListOrder
	}
	return strings.TrimSpace(order)
}

func confidenceLevelPointer(value *string) *ConfidenceLevel {
	if value == nil {
		return nil
	}
	result := ConfidenceLevel(strings.TrimSpace(*value))
	return &result
}

func detectabilityPointer(value *string) *Detectability {
	if value == nil {
		return nil
	}
	result := Detectability(strings.TrimSpace(*value))
	return &result
}

func computeScorePointer(impact, probability *int) *int {
	if impact == nil || probability == nil {
		return nil
	}
	if validate.ImpactProbability(*impact) != nil || validate.ImpactProbability(*probability) != nil {
		return nil
	}
	result := *impact * *probability
	return &result
}

func effectiveInt(patch, existing *int) *int {
	if patch != nil {
		return patch
	}
	return existing
}

func trimStringPointer(value *string) *string {
	if value == nil {
		return nil
	}
	trimmed := strings.TrimSpace(*value)
	return &trimmed
}

func translateRiskError(err error) error {
	if errors.Is(err, risks.ErrNotFound) {
		return ErrNotFound
	}
	return err
}
