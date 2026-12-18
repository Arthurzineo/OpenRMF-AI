package management

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/evidences"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizational_profile"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizations"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/risks"
)

type fakeManagementRepository struct {
	items         map[uuid.UUID]*ManagementAction
	createCalls   int
	createErr     error
	listOrgID     uuid.UUID
	listFilters   ListFilters
	listErr       error
	kanbanOrgID   uuid.UUID
	kanbanFilters KanbanFilters
	kanbanErr     error
	getOrgID      uuid.UUID
	getID         uuid.UUID
	getResult     *ManagementAction
	getErr        error
	updateOrgID   uuid.UUID
	updateID      uuid.UUID
	updatePatch   UpdatePatch
	updateCalls   int
	updateErr     error
	deleteOrgID   uuid.UUID
	deleteID      uuid.UUID
	deleteCalls   int
	deleteErr     error
}

type fakeMemberLookup struct {
	err error
}

func (f fakeMemberLookup) GetMember(ctx context.Context, orgID, userID uuid.UUID) (*organizations.Member, error) {
	if f.err != nil {
		return nil, f.err
	}
	return &organizations.Member{UserID: userID, Role: string(auth.RoleRiskAnalyst)}, nil
}

func (f *fakeManagementRepository) Create(ctx context.Context, item *ManagementAction) (*ManagementAction, error) {
	f.createCalls++
	if f.createErr != nil {
		return nil, f.createErr
	}
	if item.ID == uuid.Nil {
		item.ID = uuid.New()
	}
	if item.CreatedAt.IsZero() {
		now := time.Date(2026, 5, 19, 12, 0, 0, 0, time.UTC)
		item.CreatedAt = now
		item.UpdatedAt = now
	}
	if f.items == nil {
		f.items = map[uuid.UUID]*ManagementAction{}
	}
	clone := *item
	f.items[item.ID] = &clone
	return item, nil
}

func (f *fakeManagementRepository) List(ctx context.Context, orgID uuid.UUID, filters ListFilters) ([]*ManagementAction, int, error) {
	f.listOrgID = orgID
	f.listFilters = filters
	if f.listErr != nil {
		return nil, 0, f.listErr
	}
	items := f.filtered(orgID, filters.OwnerUserID, filters.RiskID, filters.ProfileItemID, filters.Priority)
	if filters.Status != nil {
		filtered := items[:0]
		for _, item := range items {
			if item.Status == Status(*filters.Status) {
				filtered = append(filtered, item)
			}
		}
		items = filtered
	}
	return items, len(items), nil
}

func (f *fakeManagementRepository) Kanban(ctx context.Context, orgID uuid.UUID, filters KanbanFilters) ([]*ManagementAction, error) {
	f.kanbanOrgID = orgID
	f.kanbanFilters = filters
	if f.kanbanErr != nil {
		return nil, f.kanbanErr
	}
	return f.filtered(orgID, filters.OwnerUserID, filters.RiskID, nil, filters.Priority), nil
}

func (f *fakeManagementRepository) GetByID(ctx context.Context, orgID, id uuid.UUID) (*ManagementAction, error) {
	f.getOrgID = orgID
	f.getID = id
	if f.getResult != nil || f.getErr != nil {
		return f.getResult, f.getErr
	}
	if item, ok := f.items[id]; ok && item.OrganizationID == orgID {
		clone := *item
		return &clone, nil
	}
	return nil, ErrNotFound
}

func (f *fakeManagementRepository) Update(ctx context.Context, orgID, id uuid.UUID, patch UpdatePatch) (*ManagementAction, error) {
	f.updateCalls++
	f.updateOrgID = orgID
	f.updateID = id
	f.updatePatch = patch
	if f.updateErr != nil {
		return nil, f.updateErr
	}

	var item ManagementAction
	if f.getResult != nil {
		item = *f.getResult
	} else if stored, ok := f.items[id]; ok && stored.OrganizationID == orgID {
		item = *stored
	} else {
		return nil, ErrNotFound
	}
	if patch.TargetSet {
		item.RiskID = patch.RiskID
		item.ProfileItemID = patch.ProfileItemID
	}
	if patch.Title != nil {
		item.Title = *patch.Title
	}
	if patch.Status != nil {
		item.Status = Status(*patch.Status)
	}
	if patch.Priority != nil {
		value := Priority(*patch.Priority)
		item.Priority = &value
	}
	if patch.OwnerUserID != nil {
		item.OwnerUserID = patch.OwnerUserID
	}
	if f.items != nil {
		clone := item
		f.items[id] = &clone
	}
	return &item, nil
}

func (f *fakeManagementRepository) Delete(ctx context.Context, orgID, id uuid.UUID) error {
	f.deleteCalls++
	f.deleteOrgID = orgID
	f.deleteID = id
	if f.deleteErr != nil {
		return f.deleteErr
	}
	if item, ok := f.items[id]; ok && item.OrganizationID == orgID {
		delete(f.items, id)
		return nil
	}
	return ErrNotFound
}

func (f *fakeManagementRepository) DeleteInTx(ctx context.Context, tx pgx.Tx, orgID, id uuid.UUID) error {
	if fake, ok := tx.(*fakeTx); ok {
		fake.stage(func() {
			_ = f.Delete(ctx, orgID, id)
		})
		return nil
	}
	return f.Delete(ctx, orgID, id)
}

func (f *fakeManagementRepository) filtered(orgID uuid.UUID, ownerID, riskID, profileItemID *uuid.UUID, priority *string) []*ManagementAction {
	items := []*ManagementAction{}
	for _, item := range f.items {
		if item.OrganizationID != orgID {
			continue
		}
		if ownerID != nil && (item.OwnerUserID == nil || *item.OwnerUserID != *ownerID) {
			continue
		}
		if riskID != nil && (item.RiskID == nil || *item.RiskID != *riskID) {
			continue
		}
		if profileItemID != nil && (item.ProfileItemID == nil || *item.ProfileItemID != *profileItemID) {
			continue
		}
		if priority != nil && (item.Priority == nil || *item.Priority != Priority(*priority)) {
			continue
		}
		clone := *item
		items = append(items, &clone)
	}
	return items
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
	pending    []func()
	committed  bool
	rolledBack bool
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

func (f *fakeTx) Exec(context.Context, string, ...any) (pgconn.CommandTag, error) {
	return pgconn.CommandTag{}, errors.New("not implemented")
}

func (f *fakeTx) Query(context.Context, string, ...any) (pgx.Rows, error) {
	return nil, errors.New("not implemented")
}

func (f *fakeTx) QueryRow(_ context.Context, query string, args ...any) pgx.Row {
	if strings.Contains(query, "set_config('openrmf.actor_user_id'") && len(args) == 1 {
		return fakeRow{values: []any{args[0]}}
	}
	return fakeRow{err: pgx.ErrNoRows}
}

func (f *fakeTx) Conn() *pgx.Conn { return nil }

type fakeRiskRepository struct {
	items map[uuid.UUID]*risks.Risk
	err   error
}

func (f *fakeRiskRepository) GetByID(ctx context.Context, orgID, id uuid.UUID) (*risks.Risk, error) {
	if f.err != nil {
		return nil, f.err
	}
	if item, ok := f.items[id]; ok && item.OrganizationID == orgID {
		return item, nil
	}
	return nil, risks.ErrNotFound
}

type fakeProfileRepository struct {
	items map[uuid.UUID]*organizational_profile.ProfileItem
	err   error
}

func (f *fakeProfileRepository) GetByID(ctx context.Context, orgID, id uuid.UUID) (*organizational_profile.ProfileItem, error) {
	if f.err != nil {
		return nil, f.err
	}
	if item, ok := f.items[id]; ok && item.OrganizationID == orgID {
		return item, nil
	}
	return nil, organizational_profile.ErrNotFound
}

func TestServiceCRUDHappyPathsForRiskAndProfileTargets(t *testing.T) {
	orgID := uuid.New()
	riskID := uuid.New()
	profileItemID := uuid.New()
	ownerID := uuid.New()
	priority := string(PriorityHigh)
	status := string(StatusNew)
	repo := &fakeManagementRepository{items: map[uuid.UUID]*ManagementAction{}}
	evidenceRepo := &fakeEvidenceRepository{}
	txBeginner := &fakeTxBeginner{}
	svc := &Service{
		repo: repo,
		risksRepo: &fakeRiskRepository{items: map[uuid.UUID]*risks.Risk{
			riskID: {ID: riskID, OrganizationID: orgID},
		}},
		profileRepo: &fakeProfileRepository{items: map[uuid.UUID]*organizational_profile.ProfileItem{
			profileItemID: {ID: profileItemID, OrganizationID: orgID},
		}},
		members:   fakeMemberLookup{},
		pool:      txBeginner,
		evidences: evidenceRepo,
	}

	riskAction, fields, err := svc.Create(context.Background(), orgID, auth.RoleAdmin, ownerID, CreateRequest{
		RiskID:      &riskID,
		Title:       " risk action ",
		OwnerUserID: &ownerID,
		Priority:    &priority,
		Status:      &status,
	})
	if err != nil {
		t.Fatalf("Create(risk) error = %v, fields = %#v", err, fields)
	}
	if riskAction.RiskID == nil || *riskAction.RiskID != riskID || riskAction.ProfileItemID != nil || riskAction.Title != "risk action" {
		t.Fatalf("risk action = %#v", riskAction)
	}

	profileAction, fields, err := svc.Create(context.Background(), orgID, auth.RoleAdmin, ownerID, CreateRequest{
		ProfileItemID: &profileItemID,
		Title:         "profile action",
		Status:        &status,
	})
	if err != nil {
		t.Fatalf("Create(profile) error = %v, fields = %#v", err, fields)
	}
	if profileAction.ProfileItemID == nil || *profileAction.ProfileItemID != profileItemID || profileAction.RiskID != nil {
		t.Fatalf("profile action = %#v", profileAction)
	}

	listed, total, err := svc.List(context.Background(), orgID, ListFilters{Priority: &priority})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if total != 1 || len(listed) != 1 || listed[0].ID != riskAction.ID {
		t.Fatalf("List() = %#v total=%d, want risk action only", listed, total)
	}
	if repo.listFilters.Page != defaultPage || repo.listFilters.PageSize != defaultPageSize {
		t.Fatalf("normalized list filters = %#v", repo.listFilters)
	}

	got, err := svc.Get(context.Background(), orgID, profileAction.ID)
	if err != nil || got.ID != profileAction.ID {
		t.Fatalf("Get() = %#v, %v; want profile action", got, err)
	}

	title := "updated risk action"
	updated, fields, err := svc.Update(context.Background(), orgID, riskAction.ID, auth.RoleAdmin, ownerID, UpdateRequest{Title: &title})
	if err != nil {
		t.Fatalf("Update() error = %v, fields = %#v", err, fields)
	}
	if updated.Title != title || repo.updatePatch.Title == nil || *repo.updatePatch.Title != title {
		t.Fatalf("Update() item=%#v patch=%#v, want title update", updated, repo.updatePatch)
	}

	if err := svc.Delete(context.Background(), orgID, riskAction.ID, auth.RoleAdmin, ownerID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if evidenceRepo.calls != 1 || evidenceRepo.relatedType != evidences.RelatedEntityTypeManagementAction || evidenceRepo.relatedID != riskAction.ID {
		t.Fatalf("evidence delete = calls:%d type:%s id:%s, want management_action/%s", evidenceRepo.calls, evidenceRepo.relatedType, evidenceRepo.relatedID, riskAction.ID)
	}
	if txBeginner.tx == nil || !txBeginner.tx.committed {
		t.Fatalf("transaction committed = %#v, want committed", txBeginner.tx)
	}
	if _, err := svc.Get(context.Background(), orgID, riskAction.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get(deleted) error = %v, want ErrNotFound", err)
	}
}

func TestServiceCreateAndUpdateTargetXORValidation(t *testing.T) {
	orgID := uuid.New()
	riskID := uuid.New()
	profileItemID := uuid.New()
	svc := &Service{repo: &fakeManagementRepository{}}

	cases := []struct {
		name string
		req  CreateRequest
	}{
		{name: "both_nil", req: CreateRequest{Title: "missing target"}},
		{name: "both_set", req: CreateRequest{RiskID: &riskID, ProfileItemID: &profileItemID, Title: "too many targets"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, fields, err := svc.Create(context.Background(), orgID, auth.RoleAdmin, uuid.New(), tc.req)
			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("Create() error = %v, want ErrInvalid", err)
			}
			if len(fields["risk_id"]) == 0 || len(fields["profile_item_id"]) == 0 {
				t.Fatalf("fields = %#v, want risk_id/profile_item_id XOR errors", fields)
			}
		})
	}

	_, fields, err := svc.Update(context.Background(), orgID, uuid.New(), auth.RoleAdmin, uuid.New(), UpdateRequest{
		RiskID:        &riskID,
		ProfileItemID: &profileItemID,
	})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("Update() error = %v, want ErrInvalid", err)
	}
	if len(fields["risk_id"]) == 0 || len(fields["profile_item_id"]) == 0 {
		t.Fatalf("fields = %#v, want risk_id/profile_item_id XOR errors", fields)
	}
}

func TestServiceCreateRejectsOwnerOutsideOrganization(t *testing.T) {
	orgID := uuid.New()
	riskID := uuid.New()
	ownerID := uuid.New()
	status := string(StatusNew)
	repo := &fakeManagementRepository{items: map[uuid.UUID]*ManagementAction{}}
	svc := &Service{
		repo: repo,
		risksRepo: &fakeRiskRepository{items: map[uuid.UUID]*risks.Risk{
			riskID: {ID: riskID, OrganizationID: orgID},
		}},
		members: fakeMemberLookup{err: organizations.ErrNotFound},
	}

	item, fields, err := svc.Create(context.Background(), orgID, auth.RoleAdmin, uuid.New(), CreateRequest{
		RiskID:      &riskID,
		Title:       "Collect evidence",
		OwnerUserID: &ownerID,
		Status:      &status,
	})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("Create() error = %v, want %v", err, ErrInvalid)
	}
	if item != nil {
		t.Fatalf("Create() item = %#v, want nil", item)
	}
	if len(fields["owner_user_id"]) == 0 {
		t.Fatalf("Create() fields = %#v, want owner_user_id error", fields)
	}
	if repo.createCalls != 0 {
		t.Fatalf("repo.Create calls = %d, want 0", repo.createCalls)
	}
}

func TestServiceCrossTenantIsolationReturnsNotFound(t *testing.T) {
	orgA := uuid.New()
	orgB := uuid.New()
	actionID := uuid.New()
	riskID := uuid.New()
	repo := &fakeManagementRepository{items: map[uuid.UUID]*ManagementAction{
		actionID: {
			ID:             actionID,
			OrganizationID: orgA,
			RiskID:         &riskID,
			Title:          "org a action",
			Status:         StatusNew,
		},
	}}
	svc := &Service{repo: repo}

	items, total, err := svc.List(context.Background(), orgB, ListFilters{})
	if err != nil {
		t.Fatalf("List(orgB) error = %v", err)
	}
	if len(items) != 0 || total != 0 {
		t.Fatalf("List(orgB) = %#v total=%d, want empty", items, total)
	}
	if _, err := svc.Get(context.Background(), orgB, actionID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get(orgB) error = %v, want ErrNotFound", err)
	}
	title := "blocked"
	if _, _, err := svc.Update(context.Background(), orgB, actionID, auth.RoleAdmin, uuid.New(), UpdateRequest{Title: &title}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Update(orgB) error = %v, want ErrNotFound", err)
	}
	if err := svc.Delete(context.Background(), orgB, actionID, auth.RoleAdmin, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Delete(orgB) error = %v, want ErrNotFound", err)
	}
}

func TestServiceDeleteRequiresTransactionalDependencies(t *testing.T) {
	orgID := uuid.New()
	actionID := uuid.New()
	repo := &fakeManagementRepository{
		items: map[uuid.UUID]*ManagementAction{
			actionID: {
				ID:             actionID,
				OrganizationID: orgID,
				Title:          "action",
				Status:         StatusNew,
			},
		},
	}
	svc := &Service{repo: repo}

	err := svc.Delete(context.Background(), orgID, actionID, auth.RoleAdmin, uuid.New())
	if !errors.Is(err, errTransactionalDeleteUnavailable) {
		t.Fatalf("Delete() error = %v, want errTransactionalDeleteUnavailable", err)
	}
	if repo.deleteCalls != 0 {
		t.Fatalf("repo.Delete calls = %d, want no fallback delete", repo.deleteCalls)
	}
}

func TestServiceKanbanHasNineBucketsAndFilters(t *testing.T) {
	orgID := uuid.New()
	ownerID := uuid.New()
	otherOwnerID := uuid.New()
	riskID := uuid.New()
	otherRiskID := uuid.New()
	high := PriorityHigh
	low := PriorityLow
	repo := &fakeManagementRepository{items: map[uuid.UUID]*ManagementAction{
		uuid.New(): {ID: uuid.New(), OrganizationID: orgID, RiskID: &riskID, Title: "match", OwnerUserID: &ownerID, Priority: &high, Status: StatusNew},
		uuid.New(): {ID: uuid.New(), OrganizationID: orgID, RiskID: &riskID, Title: "wrong owner", OwnerUserID: &otherOwnerID, Priority: &high, Status: StatusClosed},
		uuid.New(): {ID: uuid.New(), OrganizationID: orgID, RiskID: &otherRiskID, Title: "wrong risk", OwnerUserID: &ownerID, Priority: &high, Status: StatusMonitoring},
		uuid.New(): {ID: uuid.New(), OrganizationID: orgID, RiskID: &riskID, Title: "wrong priority", OwnerUserID: &ownerID, Priority: &low, Status: StatusAccepted},
	}}
	priority := string(PriorityHigh)
	svc := &Service{repo: repo}

	board, err := svc.Kanban(context.Background(), orgID, KanbanFilters{OwnerUserID: &ownerID, RiskID: &riskID, Priority: &priority})
	if err != nil {
		t.Fatalf("Kanban() error = %v", err)
	}
	if len(board.New) != 1 || board.New[0].Title != "match" {
		t.Fatalf("board.New = %#v, want match", board.New)
	}
	buckets := map[string]int{
		"new":              len(board.New),
		"under_review":     len(board.UnderReview),
		"plan_defined":     len(board.PlanDefined),
		"in_mitigation":    len(board.InMitigation),
		"waiting_evidence": len(board.WaitingEvidence),
		"accepted":         len(board.Accepted),
		"mitigated":        len(board.Mitigated),
		"monitoring":       len(board.Monitoring),
		"closed":           len(board.Closed),
	}
	if len(buckets) != 9 {
		t.Fatalf("bucket count = %d, want 9", len(buckets))
	}
	want := map[string]int{"new": 1, "under_review": 0, "plan_defined": 0, "in_mitigation": 0, "waiting_evidence": 0, "accepted": 0, "mitigated": 0, "monitoring": 0, "closed": 0}
	if !reflect.DeepEqual(buckets, want) {
		t.Fatalf("buckets = %#v, want %#v", buckets, want)
	}
}

func TestServiceUpdateCloseAllowsAdmin(t *testing.T) {
	orgID := uuid.New()
	actionID := uuid.New()
	ownerID := uuid.New()
	status := string(StatusClosed)
	repo := &fakeManagementRepository{
		getResult: &ManagementAction{
			ID:             actionID,
			OrganizationID: orgID,
			Title:          "action",
			OwnerUserID:    &ownerID,
			Status:         StatusUnderReview,
		},
	}
	svc := &Service{repo: repo}

	if _, _, err := svc.Update(context.Background(), orgID, actionID, auth.RoleAdmin, uuid.New(), UpdateRequest{Status: &status}); err != nil {
		t.Fatalf("Update(admin close) error = %v, want nil", err)
	}
	if repo.updateCalls != 1 {
		t.Fatalf("repo.Update calls = %d, want 1", repo.updateCalls)
	}
}

func TestDTOConversionsAndValidationHelpers(t *testing.T) {
	now := time.Date(2026, 5, 19, 12, 0, 0, 0, time.UTC)
	due := now.AddDate(0, 0, 7)
	riskID := uuid.New()
	decision := TreatmentDecisionMitigate
	priority := PriorityCritical
	action := &ManagementAction{
		ID:                uuid.New(),
		OrganizationID:    uuid.New(),
		RiskID:            &riskID,
		Title:             "dto",
		TreatmentDecision: &decision,
		Priority:          &priority,
		DueDate:           &due,
		Status:            StatusNew,
		CreatedAt:         now,
		UpdatedAt:         now,
	}

	resp := ToResponse(action)
	if resp.TreatmentDecision == nil || *resp.TreatmentDecision != string(TreatmentDecisionMitigate) || resp.Priority == nil || *resp.Priority != string(PriorityCritical) || resp.DueDate == nil || *resp.DueDate != "2026-05-26" {
		t.Fatalf("ToResponse() = %#v", resp)
	}
	item := ToKanbanItem(action)
	if item.ID != action.ID || item.RiskID == nil || *item.RiskID != riskID {
		t.Fatalf("ToKanbanItem() = %#v", item)
	}
	if ToResponse(nil).ID != uuid.Nil || ToKanbanItem(nil).ID != uuid.Nil {
		t.Fatal("nil DTO conversion should return zero values")
	}
	if !TreatmentDecisionAvoid.Valid() || TreatmentDecision("bogus").Valid() || !PriorityMedium.Valid() || Priority("bogus").Valid() || Status("bogus").Valid() {
		t.Fatal("enum validation returned unexpected result")
	}
	if normalizePage(0) != defaultPage || normalizePage(2) != 2 || normalizePageSize(0) != defaultPageSize || normalizePageSize(200) != maxPageSize || totalPages(21, 20) != 2 {
		t.Fatal("pagination helpers returned unexpected result")
	}
	if got := datePointer(ptrString("bad-date")); got != nil {
		t.Fatalf("datePointer(bad-date) = %#v, want nil", got)
	}
}

func TestValidateRequestsAndFilters(t *testing.T) {
	riskID := uuid.New()
	status := " "
	req := CreateRequest{RiskID: &riskID, Title: "title", Status: &status}
	if fields, err := req.Validate(); err != nil {
		t.Fatalf("CreateRequest.Validate() error = %v, fields=%#v", err, fields)
	}
	if req.Status == nil || *req.Status != string(StatusNew) {
		t.Fatalf("default status = %#v, want new", req.Status)
	}

	badDecision := "bad"
	badPriority := "bad"
	badStatus := "bad"
	badDate := "2026/05/19"
	fields, err := (&CreateRequest{
		RiskID:            &riskID,
		Title:             " ",
		TreatmentDecision: &badDecision,
		Priority:          &badPriority,
		Status:            &badStatus,
		DueDate:           &badDate,
	}).Validate()
	if !errors.Is(err, ErrInvalid) || len(fields) < 5 {
		t.Fatalf("CreateRequest.Validate() fields=%#v err=%v, want multiple validation errors", fields, err)
	}
	fields, err = (UpdateRequest{Title: ptrString(" "), TreatmentDecision: &badDecision, Priority: &badPriority, Status: &badStatus, DueDate: &badDate}).Validate()
	if !errors.Is(err, ErrInvalid) || len(fields) < 5 {
		t.Fatalf("UpdateRequest.Validate() fields=%#v err=%v, want multiple validation errors", fields, err)
	}
	fields, err = ValidateListFilters(&ListFilters{Status: &badStatus, Priority: &badPriority})
	if !errors.Is(err, ErrInvalid) || len(fields) != 2 {
		t.Fatalf("ValidateListFilters() fields=%#v err=%v, want status/priority errors", fields, err)
	}
	fields, err = ValidateKanbanFilters(&KanbanFilters{Priority: &badPriority})
	if !errors.Is(err, ErrInvalid) || len(fields["priority"]) == 0 {
		t.Fatalf("ValidateKanbanFilters() fields=%#v err=%v, want priority error", fields, err)
	}
	if fields, err := ValidateListFilters(nil); err != nil || fields != nil {
		t.Fatalf("ValidateListFilters(nil) = %#v, %v; want nil", fields, err)
	}
	if fields, err := ValidateKanbanFilters(nil); err != nil || fields != nil {
		t.Fatalf("ValidateKanbanFilters(nil) = %#v, %v; want nil", fields, err)
	}
}

func ptrString(value string) *string {
	return &value
}

func TestHandlerCRUDCrossTenantAndValidation(t *testing.T) {
	orgA := uuid.New()
	orgB := uuid.New()
	userID := uuid.New()
	riskID := uuid.New()
	profileItemID := uuid.New()
	repo := &fakeManagementRepository{items: map[uuid.UUID]*ManagementAction{}}
	evidenceRepo := &fakeEvidenceRepository{}
	txBeginner := &fakeTxBeginner{}
	handler := NewHandler(&Service{
		repo: repo,
		risksRepo: &fakeRiskRepository{items: map[uuid.UUID]*risks.Risk{
			riskID: {ID: riskID, OrganizationID: orgA},
		}},
		profileRepo: &fakeProfileRepository{items: map[uuid.UUID]*organizational_profile.ProfileItem{
			profileItemID: {ID: profileItemID, OrganizationID: orgA},
		}},
		pool:      txBeginner,
		evidences: evidenceRepo,
	})

	riskPayload := map[string]any{"risk_id": riskID.String(), "title": "handler risk action", "status": "new"}
	rec := executeHandler(t, http.MethodPost, "/management/actions/", orgA, userID, auth.RoleAdmin, "", riskPayload, handler.Create)
	assertHTTPStatus(t, rec, http.StatusCreated)
	var created responseEnvelope[Response]
	decodeTestJSON(t, rec.Body.Bytes(), &created)
	if created.Data.RiskID == nil || *created.Data.RiskID != riskID {
		t.Fatalf("created risk action = %#v", created.Data)
	}

	profilePayload := map[string]any{"profile_item_id": profileItemID.String(), "title": "handler profile action", "status": "new"}
	rec = executeHandler(t, http.MethodPost, "/management/actions/", orgA, userID, auth.RoleAdmin, "", profilePayload, handler.Create)
	assertHTTPStatus(t, rec, http.StatusCreated)

	rec = executeHandler(t, http.MethodGet, "/management/actions/", orgA, userID, auth.RoleAdmin, "", nil, handler.List)
	assertHTTPStatus(t, rec, http.StatusOK)
	var listed responseEnvelope[[]Response]
	decodeTestJSON(t, rec.Body.Bytes(), &listed)
	if len(listed.Data) != 2 {
		t.Fatalf("List() length = %d, want 2", len(listed.Data))
	}

	rec = executeHandler(t, http.MethodGet, "/management/actions/"+created.Data.ID.String(), orgA, userID, auth.RoleAdmin, created.Data.ID.String(), nil, handler.Get)
	assertHTTPStatus(t, rec, http.StatusOK)

	rec = executeHandler(t, http.MethodPut, "/management/actions/"+created.Data.ID.String(), orgA, userID, auth.RoleAdmin, created.Data.ID.String(), map[string]any{"title": "handler updated"}, handler.Update)
	assertHTTPStatus(t, rec, http.StatusOK)

	rec = executeHandler(t, http.MethodGet, "/management/actions/", orgB, userID, auth.RoleAdmin, "", nil, handler.List)
	assertHTTPStatus(t, rec, http.StatusOK)
	decodeTestJSON(t, rec.Body.Bytes(), &listed)
	if len(listed.Data) != 0 {
		t.Fatalf("List(orgB) length = %d, want 0", len(listed.Data))
	}
	rec = executeHandler(t, http.MethodGet, "/management/actions/"+created.Data.ID.String(), orgB, userID, auth.RoleAdmin, created.Data.ID.String(), nil, handler.Get)
	assertHTTPStatus(t, rec, http.StatusNotFound)
	rec = executeHandler(t, http.MethodPut, "/management/actions/"+created.Data.ID.String(), orgB, userID, auth.RoleAdmin, created.Data.ID.String(), map[string]any{"title": "blocked"}, handler.Update)
	assertHTTPStatus(t, rec, http.StatusNotFound)
	rec = executeHandler(t, http.MethodDelete, "/management/actions/"+created.Data.ID.String(), orgB, userID, auth.RoleAdmin, created.Data.ID.String(), nil, handler.Delete)
	assertHTTPStatus(t, rec, http.StatusNotFound)

	rec = executeHandler(t, http.MethodDelete, "/management/actions/"+created.Data.ID.String(), orgA, userID, auth.RoleAdmin, created.Data.ID.String(), nil, handler.Delete)
	assertHTTPStatus(t, rec, http.StatusNoContent)
	if evidenceRepo.calls != 1 || evidenceRepo.relatedID != created.Data.ID || txBeginner.tx == nil || !txBeginner.tx.committed {
		t.Fatalf("transactional evidence cleanup not called: calls=%d id=%s tx=%#v", evidenceRepo.calls, evidenceRepo.relatedID, txBeginner.tx)
	}
	rec = executeHandler(t, http.MethodGet, "/management/actions/"+created.Data.ID.String(), orgA, userID, auth.RoleAdmin, created.Data.ID.String(), nil, handler.Get)
	assertHTTPStatus(t, rec, http.StatusNotFound)

	rec = executeHandler(t, http.MethodPost, "/management/actions/", orgA, userID, auth.RoleAdmin, "", map[string]any{"title": "missing target"}, handler.Create)
	assertHTTPStatus(t, rec, http.StatusUnprocessableEntity)
	rec = executeHandler(t, http.MethodPut, "/management/actions/not-a-uuid", orgA, userID, auth.RoleAdmin, "not-a-uuid", map[string]any{"title": "bad route"}, handler.Update)
	assertHTTPStatus(t, rec, http.StatusNotFound)
	rec = executeHandler(t, http.MethodGet, "/management/actions/?owner_user_id=bad", orgA, userID, auth.RoleAdmin, "", nil, handler.List)
	assertHTTPStatus(t, rec, http.StatusUnprocessableEntity)
}

func TestHandlerKanbanAndScopedLists(t *testing.T) {
	orgID := uuid.New()
	userID := uuid.New()
	riskID := uuid.New()
	profileItemID := uuid.New()
	priority := PriorityHigh
	repo := &fakeManagementRepository{items: map[uuid.UUID]*ManagementAction{}}
	handler := NewHandler(&Service{
		repo: repo,
		risksRepo: &fakeRiskRepository{items: map[uuid.UUID]*risks.Risk{
			riskID: {ID: riskID, OrganizationID: orgID},
		}},
		profileRepo: &fakeProfileRepository{items: map[uuid.UUID]*organizational_profile.ProfileItem{
			profileItemID: {ID: profileItemID, OrganizationID: orgID},
		}},
	})
	repo.items[uuid.New()] = &ManagementAction{ID: uuid.New(), OrganizationID: orgID, RiskID: &riskID, Title: "risk action", OwnerUserID: &userID, Priority: &priority, Status: StatusNew, CreatedAt: time.Now(), UpdatedAt: time.Now()}
	repo.items[uuid.New()] = &ManagementAction{ID: uuid.New(), OrganizationID: orgID, ProfileItemID: &profileItemID, Title: "profile action", Status: StatusClosed, CreatedAt: time.Now(), UpdatedAt: time.Now()}

	rec := executeHandler(t, http.MethodGet, "/management/kanban?owner_user_id="+userID.String()+"&risk_id="+riskID.String()+"&priority=high", orgID, userID, auth.RoleAdmin, "", nil, handler.Kanban)
	assertHTTPStatus(t, rec, http.StatusOK)
	var board responseEnvelope[map[string][]KanbanItem]
	decodeTestJSON(t, rec.Body.Bytes(), &board)
	if len(board.Data) != 9 || len(board.Data["new"]) != 1 || board.Data["under_review"] == nil || board.Data["closed"] == nil {
		t.Fatalf("kanban data = %#v, want exactly 9 array buckets with one new item", board.Data)
	}

	rec = executeHandler(t, http.MethodGet, "/risks/"+riskID.String()+"/actions/", orgID, userID, auth.RoleAdmin, "", nil, func(w http.ResponseWriter, r *http.Request) {
		setRouteParam(r, "risk_id", riskID.String())
		handler.ListByRisk(w, r)
	})
	assertHTTPStatus(t, rec, http.StatusOK)

	rec = executeHandler(t, http.MethodGet, "/profile/items/"+profileItemID.String()+"/actions/", orgID, userID, auth.RoleAdmin, "", nil, func(w http.ResponseWriter, r *http.Request) {
		setRouteParam(r, "profile_item_id", profileItemID.String())
		handler.ListByProfileItem(w, r)
	})
	assertHTTPStatus(t, rec, http.StatusOK)

	rec = executeHandler(t, http.MethodGet, "/risks/"+riskID.String()+"/actions/?profile_item_id="+profileItemID.String(), orgID, userID, auth.RoleAdmin, "", nil, func(w http.ResponseWriter, r *http.Request) {
		setRouteParam(r, "risk_id", riskID.String())
		handler.ListByRisk(w, r)
	})
	assertHTTPStatus(t, rec, http.StatusUnprocessableEntity)

	rec = executeHandler(t, http.MethodGet, "/profile/items/"+profileItemID.String()+"/actions/?risk_id="+riskID.String(), orgID, userID, auth.RoleAdmin, "", nil, func(w http.ResponseWriter, r *http.Request) {
		setRouteParam(r, "profile_item_id", profileItemID.String())
		handler.ListByProfileItem(w, r)
	})
	assertHTTPStatus(t, rec, http.StatusUnprocessableEntity)

	rec = executeHandler(t, http.MethodGet, "/management/kanban?priority=bad", orgID, userID, auth.RoleAdmin, "", nil, handler.Kanban)
	assertHTTPStatus(t, rec, http.StatusUnprocessableEntity)
}

func executeHandler(t *testing.T, method, target string, orgID, userID uuid.UUID, role auth.Role, actionID string, body any, h http.HandlerFunc) *httptest.ResponseRecorder {
	t.Helper()
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("Marshal() error = %v", err)
		}
		reader = bytes.NewReader(payload)
	}
	req := httptest.NewRequest(method, target, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	ctx := req.Context()
	if orgID != uuid.Nil {
		ctx = auth.WithOrganizationID(ctx, orgID)
	}
	if userID != uuid.Nil {
		ctx = auth.WithUserID(ctx, userID)
	}
	if role != "" {
		ctx = auth.WithRole(ctx, string(role))
	}
	req = req.WithContext(ctx)
	if actionID != "" {
		setRouteParam(req, "id", actionID)
	}
	rec := httptest.NewRecorder()
	h(rec, req)
	return rec
}

func setRouteParam(r *http.Request, key, value string) {
	routeContext := chi.RouteContext(r.Context())
	if routeContext == nil {
		routeContext = chi.NewRouteContext()
		*r = *r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, routeContext))
	}
	routeContext.URLParams.Add(key, value)
}

type responseEnvelope[T any] struct {
	Data T   `json:"data"`
	Meta any `json:"meta,omitempty"`
}

func assertHTTPStatus(t *testing.T, rec *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rec.Code != want {
		t.Fatalf("status = %d, want %d: %s", rec.Code, want, rec.Body.String())
	}
}

func decodeTestJSON(t *testing.T, body []byte, dest any) {
	t.Helper()
	if err := json.Unmarshal(body, dest); err != nil {
		t.Fatalf("Unmarshal(%s) error = %v", body, err)
	}
}

func TestServiceUpdateAllowsValidStatusTransitions(t *testing.T) {
	valid := map[Status][]Status{
		StatusNew:             {StatusUnderReview},
		StatusUnderReview:     {StatusNew, StatusPlanDefined, StatusAccepted, StatusClosed},
		StatusPlanDefined:     {StatusUnderReview, StatusInMitigation, StatusAccepted},
		StatusInMitigation:    {StatusPlanDefined, StatusWaitingEvidence, StatusMitigated},
		StatusWaitingEvidence: {StatusMitigated, StatusInMitigation},
		StatusMitigated:       {StatusInMitigation, StatusWaitingEvidence, StatusMonitoring, StatusClosed},
		StatusAccepted:        {StatusUnderReview, StatusPlanDefined, StatusMonitoring, StatusClosed},
		StatusMonitoring:      {StatusMitigated, StatusAccepted, StatusClosed},
		StatusClosed:          {StatusUnderReview, StatusMitigated, StatusAccepted, StatusMonitoring},
	}

	for from, targets := range valid {
		for _, to := range targets {
			t.Run(string(from)+"_to_"+string(to), func(t *testing.T) {
				orgID := uuid.New()
				actionID := uuid.New()
				ownerID := uuid.New()
				status := string(to)
				repo := &fakeManagementRepository{
					getResult: &ManagementAction{
						ID:             actionID,
						OrganizationID: orgID,
						Title:          "action",
						OwnerUserID:    &ownerID,
						Status:         from,
					},
				}
				svc := &Service{repo: repo}

				item, fields, err := svc.Update(context.Background(), orgID, actionID, auth.RoleAdmin, uuid.New(), UpdateRequest{Status: &status})
				if err != nil {
					t.Fatalf("Update() error = %v, fields = %#v", err, fields)
				}
				if repo.updateCalls != 1 {
					t.Fatalf("repo.Update calls = %d, want 1", repo.updateCalls)
				}
				if item.Status != to {
					t.Fatalf("item.Status = %q, want %q", item.Status, to)
				}
			})
		}
	}
}

func TestServiceUpdateRejectsInvalidStatusTransitions(t *testing.T) {
	cases := []struct {
		name string
		from Status
		to   Status
	}{
		{name: "new_to_closed", from: StatusNew, to: StatusClosed},
		{name: "accepted_to_mitigated", from: StatusAccepted, to: StatusMitigated},
		{name: "closed_to_plan_defined", from: StatusClosed, to: StatusPlanDefined},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			orgID := uuid.New()
			actionID := uuid.New()
			status := string(tc.to)
			repo := &fakeManagementRepository{
				getResult: &ManagementAction{
					ID:             actionID,
					OrganizationID: orgID,
					Title:          "action",
					Status:         tc.from,
				},
			}
			svc := &Service{repo: repo}

			_, _, err := svc.Update(context.Background(), orgID, actionID, auth.RoleAdmin, uuid.New(), UpdateRequest{Status: &status})
			if !errors.Is(err, ErrInvalidStatusTransition) {
				t.Fatalf("Update() error = %v, want ErrInvalidStatusTransition", err)
			}
			if repo.updateCalls != 0 {
				t.Fatalf("repo.Update calls = %d, want 0", repo.updateCalls)
			}
		})
	}
}

func TestServiceUpdateAllowsIdentityStatusTransition(t *testing.T) {
	orgID := uuid.New()
	actionID := uuid.New()
	status := string(StatusClosed)
	repo := &fakeManagementRepository{
		getResult: &ManagementAction{
			ID:             actionID,
			OrganizationID: orgID,
			Title:          "action",
			Status:         StatusClosed,
		},
	}
	svc := &Service{repo: repo}

	if _, _, err := svc.Update(context.Background(), orgID, actionID, auth.RoleRiskAnalyst, uuid.New(), UpdateRequest{Status: &status}); err != nil {
		t.Fatalf("Update() error = %v, want nil", err)
	}
	if repo.updateCalls != 1 {
		t.Fatalf("repo.Update calls = %d, want 1", repo.updateCalls)
	}
}

func TestServiceUpdateCloseRequiresAdminOrOwner(t *testing.T) {
	orgID := uuid.New()
	actionID := uuid.New()
	ownerID := uuid.New()
	otherUserID := uuid.New()
	status := string(StatusClosed)

	t.Run("non_owner_non_admin_forbidden", func(t *testing.T) {
		repo := &fakeManagementRepository{
			getResult: &ManagementAction{
				ID:             actionID,
				OrganizationID: orgID,
				Title:          "action",
				OwnerUserID:    &ownerID,
				Status:         StatusUnderReview,
			},
		}
		svc := &Service{repo: repo}

		_, _, err := svc.Update(context.Background(), orgID, actionID, auth.RoleRiskAnalyst, otherUserID, UpdateRequest{Status: &status})
		if !errors.Is(err, ErrForbiddenCloseAction) {
			t.Fatalf("Update() error = %v, want ErrForbiddenCloseAction", err)
		}
		if repo.updateCalls != 0 {
			t.Fatalf("repo.Update calls = %d, want 0", repo.updateCalls)
		}
	})

	t.Run("owner_allowed", func(t *testing.T) {
		repo := &fakeManagementRepository{
			getResult: &ManagementAction{
				ID:             actionID,
				OrganizationID: orgID,
				Title:          "action",
				OwnerUserID:    &ownerID,
				Status:         StatusUnderReview,
			},
		}
		svc := &Service{repo: repo}

		if _, _, err := svc.Update(context.Background(), orgID, actionID, auth.RoleRiskAnalyst, ownerID, UpdateRequest{Status: &status}); err != nil {
			t.Fatalf("Update() error = %v, want nil", err)
		}
		if repo.updateCalls != 1 {
			t.Fatalf("repo.Update calls = %d, want 1", repo.updateCalls)
		}
	})
}

func TestHandlerUpdateInvalidStatusTransitionWrites422Code(t *testing.T) {
	orgID := uuid.New()
	actionID := uuid.New()
	status := string(StatusClosed)
	repo := &fakeManagementRepository{
		getResult: &ManagementAction{
			ID:             actionID,
			OrganizationID: orgID,
			Title:          "action",
			Status:         StatusNew,
		},
	}
	handler := NewHandler(&Service{repo: repo})
	body, err := json.Marshal(UpdateRequest{Status: &status})
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}

	req := httptest.NewRequest(http.MethodPut, "/management/actions/"+actionID.String(), bytes.NewReader(body))
	req = req.WithContext(auth.WithRole(auth.WithUserID(auth.WithOrganizationID(req.Context(), orgID), uuid.New()), string(auth.RoleAdmin)))
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("id", actionID.String())
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, routeContext))
	rec := httptest.NewRecorder()

	handler.Update(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d: %s", rec.Code, http.StatusUnprocessableEntity, rec.Body.String())
	}
	var payload struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("Unmarshal() error = %v", err)
	}
	if payload.Error.Code != "invalid_status_transition" {
		t.Fatalf("error code = %q, want invalid_status_transition", payload.Error.Code)
	}
}

func TestHandlerUpdateForbiddenCloseWrites403(t *testing.T) {
	orgID := uuid.New()
	actionID := uuid.New()
	ownerID := uuid.New()
	otherUserID := uuid.New()
	status := string(StatusClosed)
	repo := &fakeManagementRepository{
		getResult: &ManagementAction{
			ID:             actionID,
			OrganizationID: orgID,
			Title:          "action",
			OwnerUserID:    &ownerID,
			Status:         StatusUnderReview,
		},
	}
	handler := NewHandler(&Service{repo: repo})

	rec := executeHandler(t, http.MethodPut, "/management/actions/"+actionID.String(), orgID, otherUserID, auth.RoleRiskAnalyst, actionID.String(), UpdateRequest{Status: &status}, handler.Update)

	assertHTTPStatus(t, rec, http.StatusForbidden)
	var payload struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	decodeTestJSON(t, rec.Body.Bytes(), &payload)
	if payload.Error.Code != "FORBIDDEN" {
		t.Fatalf("error code = %q, want FORBIDDEN", payload.Error.Code)
	}
}

func TestManagementInitialStatuses(t *testing.T) {
	id := uuid.New()
	for _, status := range allowedManagementStatuses {
		req := CreateRequest{RiskID: &id, Title: "Review", Status: &status}
		fields, err := req.Validate()
		initial := status == "new" || status == "under_review" || status == "plan_defined"
		if initial && err != nil || !initial && (!errors.Is(err, ErrInvalid) || len(fields["status"]) == 0) {
			t.Errorf("status=%s, err=%v, fields=%v", status, err, fields)
		}
	}
}
