package measurements

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/risks"
)

type fakeTxBeginner struct {
	tx       *fakeTx
	auditErr error
}

func (f *fakeTxBeginner) BeginTx(context.Context, pgx.TxOptions) (pgx.Tx, error) {
	f.tx = &fakeTx{auditErr: f.auditErr}
	return f.tx, nil
}

type fakeTx struct {
	pending     []func()
	committed   bool
	rolledBack  bool
	auditErr    error
	auditEvents int
}

func (f *fakeTx) stage(fn func()) {
	f.pending = append(f.pending, fn)
}

func (f *fakeTx) Begin(context.Context) (pgx.Tx, error) { return f, nil }

func (f *fakeTx) Commit(context.Context) error {
	for _, fn := range f.pending {
		fn()
	}
	f.committed = true
	return nil
}

func (f *fakeTx) Rollback(context.Context) error {
	f.rolledBack = true
	return nil
}

func (f *fakeTx) CopyFrom(context.Context, pgx.Identifier, []string, pgx.CopyFromSource) (int64, error) {
	return 0, errors.New("not implemented")
}

func (f *fakeTx) SendBatch(context.Context, *pgx.Batch) pgx.BatchResults { return nil }

func (f *fakeTx) LargeObjects() pgx.LargeObjects { return pgx.LargeObjects{} }

func (f *fakeTx) Prepare(context.Context, string, string) (*pgconn.StatementDescription, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeTx) Exec(_ context.Context, query string, _ ...any) (pgconn.CommandTag, error) {
	if !strings.Contains(query, "INSERT INTO audit_logs") {
		return pgconn.CommandTag{}, errors.New("not implemented")
	}
	if f.auditErr != nil {
		return pgconn.CommandTag{}, f.auditErr
	}
	f.stage(func() { f.auditEvents++ })
	return pgconn.NewCommandTag("INSERT 0 1"), nil
}

func (f *fakeTx) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeTx) QueryRow(context.Context, string, ...any) pgx.Row { return nil }

func (f *fakeTx) Conn() *pgx.Conn { return nil }

type fakeMeasurementRepository struct {
	items         map[uuid.UUID]*Measurement
	pendingUpdate *Measurement
	pendingDelete uuid.UUID
}

func (f *fakeMeasurementRepository) Create(context.Context, *Measurement) (*Measurement, error) {
	return nil, errors.New("unexpected Create call")
}

func (f *fakeMeasurementRepository) CreateInTx(_ context.Context, tx pgx.Tx, item *Measurement) (*Measurement, error) {
	if f.items == nil {
		f.items = map[uuid.UUID]*Measurement{}
	}
	created := *item
	created.ID = uuid.New()
	created.CreatedAt = time.Now()
	created.UpdatedAt = created.CreatedAt
	tx.(*fakeTx).stage(func() {
		stored := created
		f.items[created.ID] = &stored
	})
	return &created, nil
}

func (f *fakeMeasurementRepository) ListByRisk(context.Context, uuid.UUID, uuid.UUID, ListFilters) ([]*Measurement, int, error) {
	return nil, 0, nil
}

func (f *fakeMeasurementRepository) GetByID(_ context.Context, _ uuid.UUID, id uuid.UUID) (*Measurement, error) {
	if item, ok := f.items[id]; ok {
		copy := *item
		return &copy, nil
	}
	return nil, ErrNotFound
}

func (f *fakeMeasurementRepository) GetByIDInTx(ctx context.Context, _ pgx.Tx, orgID, id uuid.UUID) (*Measurement, error) {
	return f.GetByID(ctx, orgID, id)
}

func (f *fakeMeasurementRepository) LatestScoredByRiskInTx(_ context.Context, _ pgx.Tx, _, riskID uuid.UUID) (*Measurement, error) {
	var latest *Measurement
	for _, item := range f.items {
		if item.RiskID == riskID && item.ID != f.pendingDelete {
			candidate := item
			if f.pendingUpdate != nil && item.ID == f.pendingUpdate.ID {
				candidate = f.pendingUpdate
			}
			if (candidate.InherentScore != nil || candidate.ResidualScore != nil) && (latest == nil || candidate.CreatedAt.After(latest.CreatedAt)) {
				latest = candidate
			}
		}
	}
	if latest == nil {
		return nil, ErrNotFound
	}
	return latest, nil
}

func (f *fakeMeasurementRepository) Update(context.Context, uuid.UUID, uuid.UUID, UpdatePatch) (*Measurement, error) {
	return nil, errors.New("unexpected Update call")
}

func (f *fakeMeasurementRepository) UpdateInTx(_ context.Context, tx pgx.Tx, orgID, id uuid.UUID, patch UpdatePatch) (*Measurement, error) {
	existing, ok := f.items[id]
	if !ok {
		return nil, ErrNotFound
	}
	updated := *existing
	updated.OrganizationID = orgID
	if patch.InherentImpact != nil {
		updated.InherentImpact = patch.InherentImpact
	}
	if patch.InherentProbability != nil {
		updated.InherentProbability = patch.InherentProbability
	}
	if patch.InherentScoreSet {
		updated.InherentScore = patch.InherentScore
	}
	if patch.ResidualImpact != nil {
		updated.ResidualImpact = patch.ResidualImpact
	}
	if patch.ResidualProbability != nil {
		updated.ResidualProbability = patch.ResidualProbability
	}
	if patch.ResidualScoreSet {
		updated.ResidualScore = patch.ResidualScore
	}
	updated.UpdatedAt = time.Now()
	f.pendingUpdate = &updated
	tx.(*fakeTx).stage(func() {
		stored := updated
		f.items[id] = &stored
	})
	return &updated, nil
}

func (f *fakeMeasurementRepository) Delete(context.Context, uuid.UUID, uuid.UUID) error { return nil }

func (f *fakeMeasurementRepository) DeleteInTx(_ context.Context, tx pgx.Tx, _, id uuid.UUID) error {
	if _, ok := f.items[id]; !ok {
		return ErrNotFound
	}
	f.pendingDelete = id
	tx.(*fakeTx).stage(func() { delete(f.items, id) })
	return nil
}

type fakeRiskRepository struct {
	updatePatch risks.UpdatePatch
	updateErr   error
	updateCalls int
}

func (f *fakeRiskRepository) GetByID(context.Context, uuid.UUID, uuid.UUID) (*risks.Risk, error) {
	return &risks.Risk{}, nil
}

func (f *fakeRiskRepository) LockInTx(context.Context, pgx.Tx, uuid.UUID, uuid.UUID) error {
	return nil
}

func (f *fakeRiskRepository) UpdateInTx(_ context.Context, _ pgx.Tx, _ uuid.UUID, _ uuid.UUID, patch risks.UpdatePatch) (*risks.Risk, error) {
	f.updateCalls++
	if f.updateErr != nil {
		return nil, f.updateErr
	}
	f.updatePatch = patch
	return &risks.Risk{}, nil
}

func TestServiceCreateForRiskPropagatesInherentToRisk(t *testing.T) {
	orgID := uuid.New()
	riskID := uuid.New()
	callerID := uuid.New()
	inherentImpact := 3
	inherentProbability := 4
	measurementsRepo := &fakeMeasurementRepository{}
	risksRepo := &fakeRiskRepository{}
	txBeginner := &fakeTxBeginner{}
	svc := &Service{repo: measurementsRepo, risksRepo: risksRepo, pool: txBeginner}

	item, fields, err := svc.CreateForRisk(context.Background(), orgID, riskID, callerID, CreateRequest{
		InherentImpact:      &inherentImpact,
		InherentProbability: &inherentProbability,
	})
	if err != nil {
		t.Fatalf("CreateForRisk() error = %v, fields = %#v", err, fields)
	}

	assertRiskPatch(t, risksRepo.updatePatch, inherentImpact, inherentProbability, risks.Severity(12))
	if _, ok := measurementsRepo.items[item.ID]; !ok {
		t.Fatalf("measurement %s was not committed", item.ID)
	}
	if !txBeginner.tx.committed {
		t.Fatal("transaction was not committed")
	}
	if txBeginner.tx.auditEvents != 1 {
		t.Fatalf("committed audit events = %d, want 1", txBeginner.tx.auditEvents)
	}
}

func TestServiceCreateForRiskPrefersResidualOverInherent(t *testing.T) {
	orgID := uuid.New()
	riskID := uuid.New()
	callerID := uuid.New()
	inherentImpact := 5
	inherentProbability := 5
	residualImpact := 2
	residualProbability := 3
	risksRepo := &fakeRiskRepository{}
	svc := &Service{
		repo:      &fakeMeasurementRepository{},
		risksRepo: risksRepo,
		pool:      &fakeTxBeginner{},
	}

	_, fields, err := svc.CreateForRisk(context.Background(), orgID, riskID, callerID, CreateRequest{
		InherentImpact:      &inherentImpact,
		InherentProbability: &inherentProbability,
		ResidualImpact:      &residualImpact,
		ResidualProbability: &residualProbability,
	})
	if err != nil {
		t.Fatalf("CreateForRisk() error = %v, fields = %#v", err, fields)
	}

	assertRiskPatch(t, risksRepo.updatePatch, residualImpact, residualProbability, risks.Severity(6))
}

func TestServiceUpdateAddsResidualAndPropagatesResidualToRisk(t *testing.T) {
	orgID := uuid.New()
	riskID := uuid.New()
	measurementID := uuid.New()
	inherentImpact := 4
	inherentProbability := 4
	inherentScore := 16
	residualImpact := 2
	residualProbability := 5
	measurementsRepo := &fakeMeasurementRepository{
		items: map[uuid.UUID]*Measurement{
			measurementID: {
				ID:                  measurementID,
				OrganizationID:      orgID,
				RiskID:              riskID,
				InherentImpact:      &inherentImpact,
				InherentProbability: &inherentProbability,
				InherentScore:       &inherentScore,
			},
		},
	}
	risksRepo := &fakeRiskRepository{}
	svc := &Service{repo: measurementsRepo, risksRepo: risksRepo, pool: &fakeTxBeginner{}}

	_, fields, err := svc.Update(context.Background(), orgID, measurementID, auth.RoleAdmin, uuid.New(), UpdateRequest{
		ResidualImpact:      &residualImpact,
		ResidualProbability: &residualProbability,
	})
	if err != nil {
		t.Fatalf("Update() error = %v, fields = %#v", err, fields)
	}

	assertRiskPatch(t, risksRepo.updatePatch, residualImpact, residualProbability, risks.Severity(10))
}

func TestServiceCreateForRiskRollsBackWhenRiskUpdateFails(t *testing.T) {
	orgID := uuid.New()
	riskID := uuid.New()
	callerID := uuid.New()
	inherentImpact := 3
	inherentProbability := 3
	measurementsRepo := &fakeMeasurementRepository{}
	txBeginner := &fakeTxBeginner{}
	svc := &Service{
		repo:      measurementsRepo,
		risksRepo: &fakeRiskRepository{updateErr: errors.New("risk update failed")},
		pool:      txBeginner,
	}

	item, fields, err := svc.CreateForRisk(context.Background(), orgID, riskID, callerID, CreateRequest{
		InherentImpact:      &inherentImpact,
		InherentProbability: &inherentProbability,
	})
	if err == nil {
		t.Fatalf("CreateForRisk() error = nil, item = %#v, fields = %#v", item, fields)
	}
	if len(measurementsRepo.items) != 0 {
		t.Fatalf("measurements committed after failed risk update: %#v", measurementsRepo.items)
	}
	if txBeginner.tx == nil || !txBeginner.tx.rolledBack {
		t.Fatal("transaction was not rolled back")
	}
	if txBeginner.tx.committed {
		t.Fatal("transaction was committed")
	}
}

func TestServiceDeleteLastScoredMeasurementClearsRiskScore(t *testing.T) {
	orgID, riskID, measurementID := uuid.New(), uuid.New(), uuid.New()
	impact, probability, score := 3, 5, 15
	repo := &fakeMeasurementRepository{items: map[uuid.UUID]*Measurement{
		measurementID: {ID: measurementID, OrganizationID: orgID, RiskID: riskID,
			InherentImpact: &impact, InherentProbability: &probability, InherentScore: &score},
	}}
	risksRepo := &fakeRiskRepository{}
	txBeginner := &fakeTxBeginner{}
	svc := &Service{repo: repo, risksRepo: risksRepo, pool: txBeginner}
	if err := svc.Delete(context.Background(), orgID, measurementID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if _, ok := repo.items[measurementID]; ok || !txBeginner.tx.committed {
		t.Fatal("measurement delete was not committed")
	}
	if txBeginner.tx.auditEvents != 1 {
		t.Fatalf("delete audit events = %d, want 1", txBeginner.tx.auditEvents)
	}
	patch := risksRepo.updatePatch
	if !patch.ImpactSet || patch.Impact != nil || !patch.ProbabilitySet || patch.Probability != nil || !patch.SeveritySet || patch.Severity != nil {
		t.Fatalf("risk clear patch = %#v", patch)
	}
}

func TestServiceUpdateOlderMeasurementKeepsLatestScore(t *testing.T) {
	orgID, riskID, olderID, latestID := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	olderImpact, olderProbability, olderScore := 2, 2, 4
	latestImpact, latestProbability, latestScore := 4, 4, 16
	repo := &fakeMeasurementRepository{items: map[uuid.UUID]*Measurement{
		olderID: {ID: olderID, OrganizationID: orgID, RiskID: riskID,
			CreatedAt: time.Unix(100, 0), InherentImpact: &olderImpact, InherentProbability: &olderProbability, InherentScore: &olderScore},
		latestID: {ID: latestID, OrganizationID: orgID, RiskID: riskID,
			CreatedAt: time.Unix(200, 0), InherentImpact: &latestImpact, InherentProbability: &latestProbability, InherentScore: &latestScore},
	}}
	risksRepo := &fakeRiskRepository{}
	txBeginner := &fakeTxBeginner{}
	svc := &Service{repo: repo, risksRepo: risksRepo, pool: txBeginner}
	updatedImpact := 5
	if _, _, err := svc.Update(context.Background(), orgID, olderID, auth.RoleAdmin, uuid.New(), UpdateRequest{InherentImpact: &updatedImpact}); err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	assertRiskPatch(t, risksRepo.updatePatch, 4, 4, risks.Severity(16))
	if txBeginner.tx.auditEvents != 1 {
		t.Fatalf("update audit events = %d, want 1", txBeginner.tx.auditEvents)
	}
}

func TestServiceDeleteRollsBackWhenRiskReconciliationFails(t *testing.T) {
	orgID, riskID, measurementID := uuid.New(), uuid.New(), uuid.New()
	impact, probability, score := 2, 3, 6
	repo := &fakeMeasurementRepository{items: map[uuid.UUID]*Measurement{
		measurementID: {ID: measurementID, OrganizationID: orgID, RiskID: riskID,
			InherentImpact: &impact, InherentProbability: &probability, InherentScore: &score},
	}}
	txBeginner := &fakeTxBeginner{}
	svc := &Service{repo: repo, risksRepo: &fakeRiskRepository{updateErr: errors.New("risk write failed")}, pool: txBeginner}
	if err := svc.Delete(context.Background(), orgID, measurementID); err == nil {
		t.Fatal("Delete() unexpectedly succeeded")
	}
	if _, ok := repo.items[measurementID]; !ok || txBeginner.tx.committed || !txBeginner.tx.rolledBack {
		t.Fatal("measurement was deleted despite failed score reconciliation")
	}
}

func TestServiceCreateRollsBackWhenAuditFails(t *testing.T) {
	orgID, riskID, callerID := uuid.New(), uuid.New(), uuid.New()
	impact, probability := 3, 4
	repo := &fakeMeasurementRepository{}
	txBeginner := &fakeTxBeginner{auditErr: errors.New("audit write failed")}
	svc := &Service{repo: repo, risksRepo: &fakeRiskRepository{}, pool: txBeginner}
	if _, _, err := svc.CreateForRisk(context.Background(), orgID, riskID, callerID, CreateRequest{InherentImpact: &impact, InherentProbability: &probability}); err == nil {
		t.Fatal("CreateForRisk() succeeded without required audit")
	}
	if len(repo.items) != 0 || txBeginner.tx.committed || !txBeginner.tx.rolledBack {
		t.Fatal("measurement committed despite audit failure")
	}
}

func TestServiceDeleteRollsBackWhenAuditFails(t *testing.T) {
	orgID, riskID, measurementID := uuid.New(), uuid.New(), uuid.New()
	impact, probability, score := 2, 3, 6
	repo := &fakeMeasurementRepository{items: map[uuid.UUID]*Measurement{
		measurementID: {ID: measurementID, OrganizationID: orgID, RiskID: riskID,
			InherentImpact: &impact, InherentProbability: &probability, InherentScore: &score},
	}}
	txBeginner := &fakeTxBeginner{auditErr: errors.New("audit write failed")}
	svc := &Service{repo: repo, risksRepo: &fakeRiskRepository{}, pool: txBeginner}
	if err := svc.Delete(context.Background(), orgID, measurementID); err == nil {
		t.Fatal("Delete() succeeded without required audit")
	}
	if _, ok := repo.items[measurementID]; !ok || txBeginner.tx.committed || !txBeginner.tx.rolledBack {
		t.Fatal("measurement deleted despite audit failure")
	}
}

func TestServiceUpdateObservationDoesNotClearManualRiskScore(t *testing.T) {
	orgID, riskID, measurementID := uuid.New(), uuid.New(), uuid.New()
	repo := &fakeMeasurementRepository{items: map[uuid.UUID]*Measurement{
		measurementID: {ID: measurementID, OrganizationID: orgID, RiskID: riskID},
	}}
	risksRepo := &fakeRiskRepository{}
	svc := &Service{repo: repo, risksRepo: risksRepo, pool: &fakeTxBeginner{}}
	note := "updated observation"
	if _, _, err := svc.Update(context.Background(), orgID, measurementID, auth.RoleAdmin, uuid.New(), UpdateRequest{Notes: &note}); err != nil {
		t.Fatalf("Update() error = %v", err)
	}
	if risksRepo.updateCalls != 0 {
		t.Fatalf("risk score updates = %d, want zero", risksRepo.updateCalls)
	}
}

func assertRiskPatch(t *testing.T, patch risks.UpdatePatch, impact, probability int, severity risks.Severity) {
	t.Helper()
	if patch.Impact == nil || *patch.Impact != impact {
		t.Fatalf("patch.Impact = %#v, want %d", patch.Impact, impact)
	}
	if patch.Probability == nil || *patch.Probability != probability {
		t.Fatalf("patch.Probability = %#v, want %d", patch.Probability, probability)
	}
	if !patch.SeveritySet {
		t.Fatal("patch.SeveritySet = false, want true")
	}
	if patch.Severity == nil || *patch.Severity != severity {
		t.Fatalf("patch.Severity = %#v, want %d", patch.Severity, severity)
	}
}
