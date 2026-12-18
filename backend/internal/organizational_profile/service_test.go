package organizational_profile

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/evidences"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizations"
)

type fakeProfileRepository struct {
	createdOrgID       uuid.UUID
	createdItem        *ProfileItem
	createResult       *ProfileItem
	createErr          error
	groupedOrgID       uuid.UUID
	groupedResult      map[Function][]*ProfileItem
	groupedErr         error
	summaryOrgID       uuid.UUID
	summaryResult      []*ProfileItem
	summaryErr         error
	clearPlanCalls     int
	clearPlanInTxCalls int
	clearPlanResult    *ProfileItem
	clearPlanErr       error
}

type fakeProfileSummaryRepository struct {
	fakeProfileRepository
	aggregateOrgID uuid.UUID
	aggregateOut   SummaryResult
	aggregateErr   error
}

type fakeMemberLookup struct {
	err error
}

func (f fakeMemberLookup) GetMember(ctx context.Context, orgID, userID uuid.UUID) (*organizations.Member, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &organizations.Member{UserID: userID, Role: "risk_analyst"}, nil
}

func (f *fakeProfileSummaryRepository) Summary(ctx context.Context, orgID uuid.UUID) (SummaryResult, error) {
	f.aggregateOrgID = orgID
	return f.aggregateOut, f.aggregateErr
}

func (f *fakeProfileRepository) Create(ctx context.Context, orgID uuid.UUID, item *ProfileItem) (*ProfileItem, error) {
	f.createdOrgID = orgID
	f.createdItem = item
	if f.createResult != nil || f.createErr != nil {
		return f.createResult, f.createErr
	}
	return item, nil
}

func (f *fakeProfileRepository) GetByID(ctx context.Context, orgID, id uuid.UUID) (*ProfileItem, error) {
	return nil, ErrNotFound
}

func (f *fakeProfileRepository) List(ctx context.Context, orgID uuid.UUID, filters ListFilters) ([]*ProfileItem, int, error) {
	return nil, 0, nil
}

func (f *fakeProfileRepository) ListGroupedByFunction(ctx context.Context, orgID uuid.UUID) (map[Function][]*ProfileItem, error) {
	f.groupedOrgID = orgID
	if f.groupedResult != nil || f.groupedErr != nil {
		return f.groupedResult, f.groupedErr
	}
	return emptyProfileItemGroups(), nil
}

func (f *fakeProfileRepository) ListEligibleForSummary(ctx context.Context, orgID uuid.UUID) ([]*ProfileItem, error) {
	f.summaryOrgID = orgID
	if f.summaryResult != nil || f.summaryErr != nil {
		return f.summaryResult, f.summaryErr
	}
	return nil, nil
}

func (f *fakeProfileRepository) Update(ctx context.Context, orgID, id uuid.UUID, patch UpdatePatch) (*ProfileItem, error) {
	return nil, ErrNotFound
}

func (f *fakeProfileRepository) ClearPlan(ctx context.Context, orgID, id uuid.UUID) (*ProfileItem, error) {
	f.clearPlanCalls++
	if f.clearPlanResult != nil || f.clearPlanErr != nil {
		return f.clearPlanResult, f.clearPlanErr
	}
	return nil, ErrNotFound
}

func (f *fakeProfileRepository) ClearPlanInTx(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) (*ProfileItem, error) {
	f.clearPlanInTxCalls++
	if f.clearPlanResult != nil || f.clearPlanErr != nil {
		return f.clearPlanResult, f.clearPlanErr
	}
	return &ProfileItem{ID: id, OrganizationID: orgID, Function: FunctionGovern, Title: "cleared"}, nil
}

func (f *fakeProfileRepository) Delete(ctx context.Context, orgID, id uuid.UUID) error {
	return ErrNotFound
}

type fakeEvidenceRepository struct {
	calls       int
	relatedType evidences.RelatedEntityType
	relatedID   uuid.UUID
}

func (f *fakeEvidenceRepository) DeleteByRelatedEntity(ctx context.Context, tx pgx.Tx, orgID uuid.UUID, relatedType evidences.RelatedEntityType, relatedID uuid.UUID) (int64, error) {
	f.calls++
	f.relatedType = relatedType
	f.relatedID = relatedID
	return 1, nil
}

type fakeTxBeginner struct {
	tx *fakeTx
}

func (f *fakeTxBeginner) Begin(context.Context) (pgx.Tx, error) {
	f.tx = &fakeTx{}
	return f.tx, nil
}

type fakeTx struct {
	committed  bool
	rolledBack bool
}

func (f *fakeTx) Begin(context.Context) (pgx.Tx, error) { return f, nil }

func (f *fakeTx) Commit(context.Context) error {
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

func (f *fakeTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errors.New("not implemented")
}

func (f *fakeTx) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeTx) QueryRow(context.Context, string, ...any) pgx.Row { return nil }

func (f *fakeTx) Conn() *pgx.Conn { return nil }

func TestSummaryServiceComputesRepositoryItems(t *testing.T) {
	orgID := uuid.New()
	repo := &fakeProfileRepository{
		summaryResult: []*ProfileItem{
			summaryItem(FunctionGovern, 2, 4),
			summaryItem(FunctionMap, 4, 4),
		},
	}
	svc := &Service{repo: repo, members: fakeMemberLookup{}}

	got, err := svc.Summary(context.Background(), orgID)
	if err != nil {
		t.Fatalf("Summary() error = %v", err)
	}

	if repo.summaryOrgID != orgID {
		t.Fatalf("repo orgID = %s, want %s", repo.summaryOrgID, orgID)
	}
	if got.CurrentScore != 3.0 || got.TargetScore != 4.0 || got.ProgressPercentage != 75.0 {
		t.Fatalf("Summary() = %#v, want 3.0/4.0/75.0", got)
	}
}

func TestSummaryServiceUsesRepositoryAggregateWhenAvailable(t *testing.T) {
	orgID := uuid.New()
	repo := &fakeProfileSummaryRepository{
		fakeProfileRepository: fakeProfileRepository{
			summaryResult: []*ProfileItem{
				summaryItem(FunctionGovern, 0, 5),
			},
		},
		aggregateOut: SummaryResult{
			CurrentScore:       4,
			TargetScore:        5,
			ProgressPercentage: 80,
			ScoresByFunction:   map[string]float64{string(FunctionGovern): 4},
		},
	}
	svc := &Service{repo: repo}

	got, err := svc.Summary(context.Background(), orgID)
	if err != nil {
		t.Fatalf("Summary() error = %v", err)
	}

	if repo.aggregateOrgID != orgID {
		t.Fatalf("aggregate orgID = %s, want %s", repo.aggregateOrgID, orgID)
	}
	if repo.summaryOrgID != uuid.Nil {
		t.Fatalf("ListEligibleForSummary called unexpectedly with orgID %s", repo.summaryOrgID)
	}
	if got.CurrentScore != 4 || got.TargetScore != 5 || got.ProgressPercentage != 80 {
		t.Fatalf("Summary() = %#v, want aggregate result", got)
	}
}

func TestServiceCreatePropagatesValidationErrors(t *testing.T) {
	svc := &Service{repo: &fakeProfileRepository{}}

	item, fields, err := svc.Create(context.Background(), uuid.New(), CreateRequest{})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("Create() error = %v, want %v", err, ErrInvalid)
	}
	if item != nil {
		t.Fatalf("Create() item = %#v, want nil", item)
	}
	if len(fields["function"]) == 0 || len(fields["title"]) == 0 {
		t.Fatalf("Create() fields = %#v, want function and title errors", fields)
	}
}

func TestServiceCreateMapsRequestToRepositoryItem(t *testing.T) {
	orgID := uuid.New()
	ownerID := uuid.New()
	category := "governance"
	code := "GV-1"
	description := "Policy exists"
	currentLevel := 2
	targetLevel := 4
	priority := string(PriorityHigh)
	planNotes := "Coordinate evidence and owner follow-up in Q2."
	status := string(StatusInProgress)
	dueDate := "2026-06-01"
	evidenceRequired := true
	repo := &fakeProfileRepository{}
	svc := &Service{repo: repo, members: fakeMemberLookup{}}

	_, fields, err := svc.Create(context.Background(), orgID, CreateRequest{
		Function:         string(FunctionGovern),
		Category:         &category,
		Code:             &code,
		Title:            "AI policy",
		Description:      &description,
		CurrentLevel:     &currentLevel,
		TargetLevel:      &targetLevel,
		Priority:         &priority,
		PlanNotes:        &planNotes,
		OwnerUserID:      &ownerID,
		DueDate:          &dueDate,
		Status:           &status,
		EvidenceRequired: &evidenceRequired,
	})
	if err != nil {
		t.Fatalf("Create() error = %v, fields = %#v", err, fields)
	}

	if repo.createdOrgID != orgID {
		t.Fatalf("repo orgID = %s, want %s", repo.createdOrgID, orgID)
	}
	item := repo.createdItem
	if item == nil {
		t.Fatal("repo item is nil")
	}
	if item.OrganizationID != orgID {
		t.Fatalf("item.OrganizationID = %s, want %s", item.OrganizationID, orgID)
	}
	if item.Function != FunctionGovern || item.Title != "AI policy" {
		t.Fatalf("item core fields = %#v", item)
	}
	if item.Priority == nil || *item.Priority != PriorityHigh {
		t.Fatalf("item.Priority = %#v, want high", item.Priority)
	}
	if item.PlanNotes == nil || *item.PlanNotes != planNotes {
		t.Fatalf("item.PlanNotes = %#v, want %q", item.PlanNotes, planNotes)
	}
	if item.Status == nil || *item.Status != StatusInProgress {
		t.Fatalf("item.Status = %#v, want in_progress", item.Status)
	}
	if item.DueDate == nil || !item.DueDate.Equal(time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)) {
		t.Fatalf("item.DueDate = %#v, want 2026-06-01 UTC", item.DueDate)
	}
	if !item.EvidenceRequired {
		t.Fatal("item.EvidenceRequired = false, want true")
	}
}

func TestServiceClearPlanWithDeleteEvidencesUsesTransaction(t *testing.T) {
	orgID := uuid.New()
	itemID := uuid.New()
	repo := &fakeProfileRepository{
		clearPlanResult: &ProfileItem{
			ID:             itemID,
			OrganizationID: orgID,
			Function:       FunctionManage,
			Title:          "Clear plan item",
		},
	}
	evidenceRepo := &fakeEvidenceRepository{}
	txBeginner := &fakeTxBeginner{}
	svc := &Service{repo: repo, pool: txBeginner, evidences: evidenceRepo}

	item, err := svc.ClearPlan(context.Background(), orgID, itemID, ClearPlanRequest{DeleteEvidences: true})
	if err != nil {
		t.Fatalf("ClearPlan() error = %v", err)
	}
	if item == nil || item.ID != itemID {
		t.Fatalf("ClearPlan() item = %#v, want %s", item, itemID)
	}
	if repo.clearPlanCalls != 0 || repo.clearPlanInTxCalls != 1 {
		t.Fatalf("clear plan calls = nonTx:%d tx:%d, want 0/1", repo.clearPlanCalls, repo.clearPlanInTxCalls)
	}
	if evidenceRepo.calls != 1 || evidenceRepo.relatedType != evidences.RelatedEntityTypeProfileItem || evidenceRepo.relatedID != itemID {
		t.Fatalf("evidence delete = calls:%d type:%s id:%s, want profile_item/%s", evidenceRepo.calls, evidenceRepo.relatedType, evidenceRepo.relatedID, itemID)
	}
	if txBeginner.tx == nil || !txBeginner.tx.committed {
		t.Fatalf("transaction committed = %#v, want committed", txBeginner.tx)
	}
}

func TestServiceListGroupedByFunctionIncludesEmptyFunctionKeys(t *testing.T) {
	orgID := uuid.New()
	repo := &fakeProfileRepository{
		groupedResult: map[Function][]*ProfileItem{},
	}
	svc := &Service{repo: repo}

	grouped, err := svc.ListGroupedByFunction(context.Background(), orgID)
	if err != nil {
		t.Fatalf("ListGroupedByFunction() error = %v", err)
	}
	if repo.groupedOrgID != orgID {
		t.Fatalf("repo orgID = %s, want %s", repo.groupedOrgID, orgID)
	}

	for _, key := range []string{"govern", "map", "measure", "manage"} {
		items, ok := grouped[key]
		if !ok {
			t.Fatalf("grouped[%q] missing", key)
		}
		if len(items) != 0 {
			t.Fatalf("grouped[%q] length = %d, want 0", key, len(items))
		}
	}
	if len(grouped) != 4 {
		t.Fatalf("grouped has %d keys, want 4", len(grouped))
	}
}

func TestComputeGapsFiltersGapLabelAndCounts(t *testing.T) {
	orgID := uuid.New()
	svc := &Service{repo: &fakeProfileRepository{groupedResult: gapTestItems()}}
	label := GapLabelHigh

	items, counts, err := svc.ComputeGaps(context.Background(), orgID, GapFilters{GapLabel: &label})
	if err != nil {
		t.Fatalf("ComputeGaps() error = %v", err)
	}

	if len(items) != 2 {
		t.Fatalf("ComputeGaps() returned %d items, want 2", len(items))
	}
	if counts != (GapCounts{High: 2}) {
		t.Fatalf("ComputeGaps() counts = %#v, want high=2 only", counts)
	}
	for _, item := range items {
		if item.GapLabel != GapLabelHigh {
			t.Fatalf("item.GapLabel = %q, want %q", item.GapLabel, GapLabelHigh)
		}
	}
}

func TestComputeGapsFiltersFunctionAndCounts(t *testing.T) {
	orgID := uuid.New()
	svc := &Service{repo: &fakeProfileRepository{groupedResult: gapTestItems()}}
	function := string(FunctionMeasure)

	items, counts, err := svc.ComputeGaps(context.Background(), orgID, GapFilters{Function: &function})
	if err != nil {
		t.Fatalf("ComputeGaps() error = %v", err)
	}

	if len(items) != 4 {
		t.Fatalf("ComputeGaps() returned %d items, want 4", len(items))
	}
	if counts != (GapCounts{None: 1, Low: 1, Medium: 1, High: 1}) {
		t.Fatalf("ComputeGaps() counts = %#v, want one of each label", counts)
	}
	for _, item := range items {
		if item.Function != function {
			t.Fatalf("item.Function = %q, want %q", item.Function, function)
		}
	}
}

func TestComputeGapsCombinesFiltersAndSkipsMissingLevels(t *testing.T) {
	orgID := uuid.New()
	grouped := gapTestItems()
	grouped[FunctionGovern] = append(grouped[FunctionGovern],
		&ProfileItem{ID: uuid.New(), Function: FunctionGovern, Title: "missing current", TargetLevel: intPtr(3)},
		&ProfileItem{ID: uuid.New(), Function: FunctionGovern, Title: "missing target", CurrentLevel: intPtr(1)},
	)
	svc := &Service{repo: &fakeProfileRepository{groupedResult: grouped}}
	function := string(FunctionGovern)
	label := GapLabelMedium

	items, counts, err := svc.ComputeGaps(context.Background(), orgID, GapFilters{
		Function: &function,
		GapLabel: &label,
	})
	if err != nil {
		t.Fatalf("ComputeGaps() error = %v", err)
	}

	if len(items) != 1 {
		t.Fatalf("ComputeGaps() returned %d items, want 1", len(items))
	}
	if counts != (GapCounts{Medium: 1}) {
		t.Fatalf("ComputeGaps() counts = %#v, want medium=1 only", counts)
	}
	if items[0].Function != function || items[0].GapLabel != label {
		t.Fatalf("ComputeGaps() item = %#v, want govern medium", items[0])
	}
}

func gapTestItems() map[Function][]*ProfileItem {
	return map[Function][]*ProfileItem{
		FunctionGovern: {
			gapTestItem(FunctionGovern, "govern none", 3, 3),
			gapTestItem(FunctionGovern, "govern low", 2, 3),
			gapTestItem(FunctionGovern, "govern medium", 1, 3),
			gapTestItem(FunctionGovern, "govern high", 0, 3),
		},
		FunctionMeasure: {
			gapTestItem(FunctionMeasure, "measure none", 4, 4),
			gapTestItem(FunctionMeasure, "measure low", 3, 4),
			gapTestItem(FunctionMeasure, "measure medium", 2, 4),
			gapTestItem(FunctionMeasure, "measure high", 1, 4),
		},
	}
}

func gapTestItem(function Function, title string, currentLevel, targetLevel int) *ProfileItem {
	return &ProfileItem{
		ID:           uuid.New(),
		Function:     function,
		Title:        title,
		CurrentLevel: &currentLevel,
		TargetLevel:  &targetLevel,
	}
}

func intPtr(value int) *int {
	return &value
}
