package projects

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizations"
)

type fakeProjectRepository struct {
	createdOrgID uuid.UUID
	createdItem  *AIProject
	createResult *AIProject
	createErr    error
	updatedOrgID uuid.UUID
	updatedID    uuid.UUID
	updatedPatch UpdatePatch
	updateResult *AIProject
	updateErr    error
	deletedOrgID uuid.UUID
	deletedID    uuid.UUID
	deleteErr    error
	getResult    *AIProject
	getErr       error
	summaryOrgID uuid.UUID
	summaryID    uuid.UUID
	summaryRow   SummaryRow
	summaryErr   error
	listFilters  ListFilters
	listResult   []*AIProject
	listTotal    int
	listErr      error
	lastQuery    string
	lastArgs     []any
	statsOrgID   uuid.UUID
	statsResult  StatsResult
	statsErr     error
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

func (f *fakeProjectRepository) Create(ctx context.Context, orgID uuid.UUID, item *AIProject) (*AIProject, error) {
	f.createdOrgID = orgID
	f.createdItem = item
	if f.createResult != nil || f.createErr != nil {
		return f.createResult, f.createErr
	}
	return item, nil
}

func (f *fakeProjectRepository) GetByID(ctx context.Context, orgID, id uuid.UUID) (*AIProject, error) {
	if f.getResult != nil || f.getErr != nil {
		return f.getResult, f.getErr
	}
	return nil, ErrNotFound
}

func (f *fakeProjectRepository) List(ctx context.Context, orgID uuid.UUID, filters ListFilters) ([]*AIProject, int, error) {
	f.listFilters = filters
	f.lastQuery = listOrderByClause(filters.Sort, filters.Order)
	f.lastArgs = []any{filters.PageSize, (filters.Page - 1) * filters.PageSize}
	return f.listResult, f.listTotal, f.listErr
}

func (f *fakeProjectRepository) Update(ctx context.Context, orgID, id uuid.UUID, patch UpdatePatch) (*AIProject, error) {
	f.updatedOrgID = orgID
	f.updatedID = id
	f.updatedPatch = patch
	if f.updateResult != nil || f.updateErr != nil {
		return f.updateResult, f.updateErr
	}
	return &AIProject{ID: id, OrganizationID: orgID, Name: "Claims triage", AIType: AITypeRAG, Status: StatusDraft}, nil
}

func (f *fakeProjectRepository) ApproveRetirement(_ context.Context, orgID, id, actorID uuid.UUID) (*AIProject, error) {
	return &AIProject{ID: id, OrganizationID: orgID, RetirementApprovedBy: &actorID}, nil
}

func (f *fakeProjectRepository) ExecuteRetirement(_ context.Context, orgID, id, actorID uuid.UUID) (*AIProject, error) {
	return &AIProject{ID: id, OrganizationID: orgID, Status: StatusRetired, RetirementExecutedBy: &actorID}, nil
}

func (f *fakeProjectRepository) Delete(ctx context.Context, orgID, id uuid.UUID) error {
	f.deletedOrgID = orgID
	f.deletedID = id
	if f.deleteErr != nil {
		return f.deleteErr
	}
	return nil
}

func (f *fakeProjectRepository) ProjectSummary(ctx context.Context, orgID, projectID uuid.UUID) (SummaryRow, error) {
	f.summaryOrgID = orgID
	f.summaryID = projectID
	if f.summaryRow.RisksBySeverity == nil {
		f.summaryRow.RisksBySeverity = emptySeverityCounts()
	}
	return f.summaryRow, f.summaryErr
}

func (f *fakeProjectRepository) Stats(ctx context.Context, orgID uuid.UUID) (StatsResult, error) {
	f.statsOrgID = orgID
	return f.statsResult, f.statsErr
}

func TestServiceCreatePropagatesValidationErrors(t *testing.T) {
	svc := &Service{repo: &fakeProjectRepository{}}

	item, fields, err := svc.Create(context.Background(), uuid.New(), CreateRequest{})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("Create() error = %v, want %v", err, ErrInvalid)
	}
	if item != nil {
		t.Fatalf("Create() item = %#v, want nil", item)
	}
	if len(fields["name"]) == 0 || len(fields["ai_type"]) == 0 || len(fields["status"]) == 0 {
		t.Fatalf("Create() fields = %#v, want name, ai_type, and status errors", fields)
	}
}

func TestServiceUpdateRetirementRequiresPlanAndGovernanceRole(t *testing.T) {
	orgID, projectID, ownerID := uuid.New(), uuid.New(), uuid.New()
	repo := &fakeProjectRepository{getResult: &AIProject{ID: projectID, OrganizationID: orgID, OwnerUserID: &ownerID, Status: StatusInProduction}}
	svc := &Service{repo: repo, members: fakeMemberLookup{}}
	retired := string(StatusRetired)
	communication, rollback, retention := "Notify affected users", "Restore previous service", "Keep records for 90 days"

	_, fields, err := svc.Update(context.Background(), orgID, projectID, UpdateRequest{Status: &retired}, auth.RoleAdmin, ownerID)
	if !errors.Is(err, ErrInvalid) || len(fields["retirement_communication_plan"]) == 0 || len(fields["retirement_rollback_plan"]) == 0 || len(fields["retirement_retention_plan"]) == 0 {
		t.Fatalf("missing retirement plan: err=%v fields=%#v", err, fields)
	}
	if repo.updatedID != uuid.Nil {
		t.Fatal("repository updated project without retirement plan")
	}

	request := UpdateRequest{Status: &retired, RetirementCommunicationPlan: &communication, RetirementRollbackPlan: &rollback, RetirementRetentionPlan: &retention}
	_, _, err = svc.Update(context.Background(), orgID, projectID, request, auth.RoleProjectOwner, ownerID)
	if !errors.Is(err, ErrForbiddenOwnership) {
		t.Fatalf("project owner retirement error=%v, want forbidden", err)
	}

	_, fields, err = svc.Update(context.Background(), orgID, projectID, request, auth.RoleAIGovernanceManager, ownerID)
	if !errors.Is(err, ErrInvalid) || len(fields["status"]) == 0 || repo.updatedID != uuid.Nil {
		t.Fatalf("manager bypassed retirement workflow: err=%v fields=%#v updated=%s", err, fields, repo.updatedID)
	}
}

func TestServiceUpdateCannotRetireWithoutExplicitExecution(t *testing.T) {
	orgID, projectID, actorID := uuid.New(), uuid.New(), uuid.New()
	communication, rollback, retention := "Notify users", "Restore service", "Retain records"
	repo := &fakeProjectRepository{getResult: &AIProject{ID: projectID, OrganizationID: orgID, Status: StatusInProduction}}
	svc := &Service{repo: repo, members: fakeMemberLookup{}}
	retired := string(StatusRetired)
	_, fields, err := svc.Update(context.Background(), orgID, projectID, UpdateRequest{
		Status: &retired, RetirementCommunicationPlan: &communication,
		RetirementRollbackPlan: &rollback, RetirementRetentionPlan: &retention,
	}, auth.RoleAdmin, actorID)
	if !errors.Is(err, ErrInvalid) || len(fields["status"]) == 0 || repo.updatedID != uuid.Nil {
		t.Fatalf("direct retirement = err %v fields %#v updated %s; want 422 before any write", err, fields, repo.updatedID)
	}
}

func TestServiceUpdateOwnerCannotReactivateRetiredProject(t *testing.T) {
	orgID, projectID, ownerID := uuid.New(), uuid.New(), uuid.New()
	communication, rollback, retention := "Notify users", "Restore service", "Keep records"
	repo := &fakeProjectRepository{getResult: &AIProject{
		ID: projectID, OrganizationID: orgID, OwnerUserID: &ownerID, Status: StatusRetired,
		RetirementCommunicationPlan: &communication, RetirementRollbackPlan: &rollback, RetirementRetentionPlan: &retention,
	}}
	svc := &Service{repo: repo, members: fakeMemberLookup{}}
	active := string(StatusInProduction)
	_, _, err := svc.Update(context.Background(), orgID, projectID, UpdateRequest{Status: &active}, auth.RoleProjectOwner, ownerID)
	if !errors.Is(err, ErrForbiddenOwnership) || repo.updatedID != uuid.Nil {
		t.Fatalf("owner reactivation error=%v updatedID=%s", err, repo.updatedID)
	}
}

func TestServiceUpdateCannotRewriteExecutedRetirementPlan(t *testing.T) {
	orgID, projectID, actorID := uuid.New(), uuid.New(), uuid.New()
	communication, rollback, retention := "Notify users", "Restore service", "Retain records"
	replacement := "New unapproved retention"
	repo := &fakeProjectRepository{getResult: &AIProject{
		ID: projectID, OrganizationID: orgID, Status: StatusRetired,
		RetirementCommunicationPlan: &communication, RetirementRollbackPlan: &rollback, RetirementRetentionPlan: &retention,
	}}
	svc := &Service{repo: repo, members: fakeMemberLookup{}}
	_, fields, err := svc.Update(context.Background(), orgID, projectID, UpdateRequest{RetirementRetentionPlan: &replacement}, auth.RoleAdmin, actorID)
	if !errors.Is(err, ErrInvalid) || len(fields["retirement_retention_plan"]) == 0 || repo.updatedID != uuid.Nil {
		t.Fatalf("executed plan rewrite = err %v fields %#v updated %s", err, fields, repo.updatedID)
	}
}

func TestServiceCreateCannotStartRetired(t *testing.T) {
	repo := &fakeProjectRepository{}
	svc := &Service{repo: repo, members: fakeMemberLookup{}}
	_, fields, err := svc.Create(context.Background(), uuid.New(), CreateRequest{
		Name: "Never active", AIType: string(AITypeRAG), Status: string(StatusRetired),
	})
	if !errors.Is(err, ErrInvalid) || len(fields["status"]) == 0 || repo.createdItem != nil {
		t.Fatalf("retired creation err=%v fields=%#v created=%#v", err, fields, repo.createdItem)
	}
}

func TestServiceUpdateOwnerCanKeepOwnAssignmentButCannotReassign(t *testing.T) {
	orgID, projectID, ownerID := uuid.New(), uuid.New(), uuid.New()
	ownerText := ownerID.String()
	name := "Updated by owner"
	repo := &fakeProjectRepository{getResult: &AIProject{ID: projectID, OrganizationID: orgID, OwnerUserID: &ownerID, Status: StatusDraft}}
	svc := &Service{repo: repo, members: fakeMemberLookup{}}
	_, fields, err := svc.Update(context.Background(), orgID, projectID, UpdateRequest{Name: &name, OwnerUserID: &ownerText}, auth.RoleProjectOwner, ownerID)
	if err != nil {
		t.Fatalf("unchanged owner assignment err=%v fields=%#v", err, fields)
	}
	other := uuid.NewString()
	_, _, err = svc.Update(context.Background(), orgID, projectID, UpdateRequest{OwnerUserID: &other}, auth.RoleProjectOwner, ownerID)
	if !errors.Is(err, ErrForbiddenOwnership) {
		t.Fatalf("changed owner assignment err=%v, want forbidden", err)
	}
}

func TestServiceSummaryReturnsProjectAndZeroCounts(t *testing.T) {
	orgID := uuid.New()
	projectID := uuid.New()
	project := &AIProject{
		ID:             projectID,
		OrganizationID: orgID,
		Name:           "Claims triage",
		AIType:         AITypeRAG,
		Status:         StatusDraft,
	}
	repo := &fakeProjectRepository{getResult: project}
	svc := &Service{repo: repo, members: fakeMemberLookup{}}

	got, err := svc.Summary(context.Background(), orgID, projectID)
	if err != nil {
		t.Fatalf("Summary() error = %v", err)
	}

	if got.Project != project {
		t.Fatalf("Summary().Project = %#v, want project", got.Project)
	}
	if repo.summaryOrgID != orgID || repo.summaryID != projectID {
		t.Fatalf("summary target = %s/%s, want %s/%s", repo.summaryOrgID, repo.summaryID, orgID, projectID)
	}
	if got.RisksCount != 0 || got.OpenActions != 0 || got.HasMapAssessment {
		t.Fatalf("Summary() counts = %#v, want zeros/false", got)
	}
	wantSeverities := emptySeverityCounts()
	for key, want := range wantSeverities {
		if got.RisksBySeverity[key] != want {
			t.Fatalf("RisksBySeverity[%q] = %d, want %d", key, got.RisksBySeverity[key], want)
		}
	}
}

func TestServiceSummaryMissingProjectReturnsNotFound(t *testing.T) {
	svc := &Service{repo: &fakeProjectRepository{getErr: ErrNotFound}}

	_, err := svc.Summary(context.Background(), uuid.New(), uuid.New())
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("Summary() error = %v, want %v", err, ErrNotFound)
	}
}

func TestServiceCreateMapsRequestToRepositoryItem(t *testing.T) {
	orgID := uuid.New()
	ownerID := uuid.New()
	ownerIDString := ownerID.String()
	description := "Assists analysts with claims triage"
	department := "Operations"
	modelName := "gpt-4.1"
	provider := "OpenAI"
	purpose := "Triage incoming claims"
	inputData := "Claim notes"
	outputData := "Suggested category"
	affectedUsers := "Claims analysts"
	environment := string(EnvironmentDevelopment)
	criticality := string(CriticalityHigh)
	repo := &fakeProjectRepository{}
	svc := &Service{repo: repo, members: fakeMemberLookup{}}

	_, fields, err := svc.Create(context.Background(), orgID, CreateRequest{
		Name:          "Claims triage",
		Description:   &description,
		OwnerUserID:   &ownerIDString,
		Department:    &department,
		AIType:        string(AITypeRAG),
		ModelName:     &modelName,
		Provider:      &provider,
		Purpose:       &purpose,
		InputData:     &inputData,
		OutputData:    &outputData,
		AffectedUsers: &affectedUsers,
		Environment:   &environment,
		Status:        string(StatusDraft),
		Criticality:   &criticality,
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
	if item.Name != "Claims triage" || item.AIType != AITypeRAG || item.Status != StatusDraft {
		t.Fatalf("item core fields = %#v", item)
	}
	if item.OwnerUserID == nil || *item.OwnerUserID != ownerID {
		t.Fatalf("item.OwnerUserID = %#v, want %s", item.OwnerUserID, ownerID)
	}
	if item.Environment == nil || *item.Environment != EnvironmentDevelopment {
		t.Fatalf("item.Environment = %#v, want %q", item.Environment, EnvironmentDevelopment)
	}
	if item.Criticality == nil || *item.Criticality != CriticalityHigh {
		t.Fatalf("item.Criticality = %#v, want %q", item.Criticality, CriticalityHigh)
	}
	if item.Description == nil || *item.Description != description || item.Department == nil || *item.Department != department {
		t.Fatalf("item optional fields = %#v", item)
	}
}

func TestServiceUpdatePropagatesValidationErrors(t *testing.T) {
	emptyName := "   "
	svc := &Service{repo: &fakeProjectRepository{}}

	item, fields, err := svc.Update(context.Background(), uuid.New(), uuid.New(), UpdateRequest{Name: &emptyName}, auth.RoleAdmin, uuid.New())
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("Update() error = %v, want %v", err, ErrInvalid)
	}
	if item != nil {
		t.Fatalf("Update() item = %#v, want nil", item)
	}
	if len(fields["name"]) == 0 {
		t.Fatalf("Update() fields = %#v, want name error", fields)
	}
}

func TestServiceUpdateMapsRequestToRepositoryPatch(t *testing.T) {
	orgID := uuid.New()
	itemID := uuid.New()
	ownerID := uuid.New()
	ownerIDString := ownerID.String()
	name := "Updated claims triage"
	aiType := string(AITypeClassicalML)
	status := string(StatusApproved)
	environment := string(EnvironmentProduction)
	criticality := string(CriticalityCritical)
	repo := &fakeProjectRepository{getResult: &AIProject{ID: itemID, OrganizationID: orgID}}
	svc := &Service{repo: repo, members: fakeMemberLookup{}}

	_, fields, err := svc.Update(context.Background(), orgID, itemID, UpdateRequest{
		Name:        &name,
		OwnerUserID: &ownerIDString,
		AIType:      &aiType,
		Environment: &environment,
		Status:      &status,
		Criticality: &criticality,
	}, auth.RoleAdmin, uuid.New())
	if err != nil {
		t.Fatalf("Update() error = %v, fields = %#v", err, fields)
	}

	if repo.updatedOrgID != orgID || repo.updatedID != itemID {
		t.Fatalf("repo update target = %s/%s, want %s/%s", repo.updatedOrgID, repo.updatedID, orgID, itemID)
	}
	patch := repo.updatedPatch
	if patch.Name == nil || *patch.Name != name {
		t.Fatalf("patch.Name = %#v, want %q", patch.Name, name)
	}
	if patch.OwnerUserID == nil || *patch.OwnerUserID != ownerID {
		t.Fatalf("patch.OwnerUserID = %#v, want %s", patch.OwnerUserID, ownerID)
	}
	if patch.AIType == nil || *patch.AIType != aiType || patch.Status == nil || *patch.Status != status {
		t.Fatalf("patch enum fields = %#v", patch)
	}
	if patch.Environment == nil || *patch.Environment != environment {
		t.Fatalf("patch.Environment = %#v, want %q", patch.Environment, environment)
	}
	if patch.Criticality == nil || *patch.Criticality != criticality {
		t.Fatalf("patch.Criticality = %#v, want %q", patch.Criticality, criticality)
	}
}

func TestServiceCreateRejectsOwnerOutsideOrganization(t *testing.T) {
	orgID := uuid.New()
	ownerID := uuid.NewString()
	repo := &fakeProjectRepository{}
	svc := &Service{repo: repo, members: fakeMemberLookup{err: organizations.ErrNotFound}}

	item, fields, err := svc.Create(context.Background(), orgID, CreateRequest{
		Name:        "Claims triage",
		OwnerUserID: &ownerID,
		AIType:      string(AITypeRAG),
		Status:      string(StatusDraft),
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
	if repo.createdItem != nil {
		t.Fatalf("repo.Create called with %#v, want not called", repo.createdItem)
	}
}

func TestServiceUpdateOwnershipRules(t *testing.T) {
	orgID := uuid.New()
	projectID := uuid.New()
	ownerID := uuid.New()
	otherUserID := uuid.New()
	name := "Updated claims triage"

	tests := []struct {
		name         string
		callerRole   auth.Role
		callerUserID uuid.UUID
		ownerUserID  *uuid.UUID
		request      UpdateRequest
		wantErr      error
	}{
		{
			name:         "OwnerEditsOwnProject",
			callerRole:   auth.RoleProjectOwner,
			callerUserID: ownerID,
			ownerUserID:  &ownerID,
			request:      UpdateRequest{Name: &name},
		},
		{
			name:         "OwnerEditsOthersProject",
			callerRole:   auth.RoleProjectOwner,
			callerUserID: otherUserID,
			ownerUserID:  &ownerID,
			request:      UpdateRequest{Name: &name},
			wantErr:      ErrForbiddenOwnership,
		},
		{
			name:         "AdminEditsAnyProject",
			callerRole:   auth.RoleAdmin,
			callerUserID: otherUserID,
			ownerUserID:  &ownerID,
			request:      UpdateRequest{Name: &name},
		},
		{
			name:         "ManagerEditsAnyProject",
			callerRole:   auth.RoleAIGovernanceManager,
			callerUserID: otherUserID,
			ownerUserID:  &ownerID,
			request:      UpdateRequest{Name: &name},
		},
		{
			name:         "OwnerAttemptsOwnerReassignment",
			callerRole:   auth.RoleProjectOwner,
			callerUserID: ownerID,
			ownerUserID:  &ownerID,
			request:      UpdateRequest{OwnerUserID: stringPointer(otherUserID.String())},
			wantErr:      ErrForbiddenOwnership,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &fakeProjectRepository{
				getResult: &AIProject{
					ID:             projectID,
					OrganizationID: orgID,
					OwnerUserID:    tt.ownerUserID,
				},
			}
			svc := &Service{repo: repo, members: fakeMemberLookup{}}

			item, fields, err := svc.Update(context.Background(), orgID, projectID, tt.request, tt.callerRole, tt.callerUserID)
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("Update() error = %v, want %v", err, tt.wantErr)
				}
				if item != nil {
					t.Fatalf("Update() item = %#v, want nil", item)
				}
				if repo.updatedID != uuid.Nil {
					t.Fatalf("repo.Update called with id %s, want not called", repo.updatedID)
				}
				return
			}

			if err != nil {
				t.Fatalf("Update() error = %v, fields = %#v", err, fields)
			}
			if repo.updatedOrgID != orgID || repo.updatedID != projectID {
				t.Fatalf("repo update target = %s/%s, want %s/%s", repo.updatedOrgID, repo.updatedID, orgID, projectID)
			}
		})
	}
}

func TestServiceDeleteOwnershipRules(t *testing.T) {
	orgID := uuid.New()
	projectID := uuid.New()
	ownerID := uuid.New()
	otherUserID := uuid.New()
	repo := &fakeProjectRepository{
		getResult: &AIProject{
			ID:             projectID,
			OrganizationID: orgID,
			OwnerUserID:    &ownerID,
		},
	}
	svc := &Service{repo: repo}

	err := svc.Delete(context.Background(), orgID, projectID, auth.RoleProjectOwner, otherUserID)
	if !errors.Is(err, ErrForbiddenOwnership) {
		t.Fatalf("Delete() error = %v, want %v", err, ErrForbiddenOwnership)
	}
	if repo.deletedID != uuid.Nil {
		t.Fatalf("repo.Delete called with id %s, want not called", repo.deletedID)
	}
}

func TestServiceDeleteRequiresTransactionalDependencies(t *testing.T) {
	orgID := uuid.New()
	projectID := uuid.New()
	repo := &fakeProjectRepository{
		getResult: &AIProject{
			ID:             projectID,
			OrganizationID: orgID,
			Name:           "Claims triage",
			AIType:         AITypeRAG,
			Status:         StatusDraft,
		},
	}
	svc := &Service{repo: repo}

	err := svc.Delete(context.Background(), orgID, projectID, auth.RoleAdmin, uuid.New())
	if !errors.Is(err, errTransactionalDeleteUnavailable) {
		t.Fatalf("Delete() error = %v, want errTransactionalDeleteUnavailable", err)
	}
	if repo.deletedID != uuid.Nil {
		t.Fatalf("repo.Delete called with id %s, want no fallback delete", repo.deletedID)
	}
}

func TestServiceDeleteBlocksActiveAndRetiredProjects(t *testing.T) {
	for _, status := range []Status{StatusInProduction, StatusSuspended, StatusRetired} {
		t.Run(string(status), func(t *testing.T) {
			orgID, projectID := uuid.New(), uuid.New()
			repo := &fakeProjectRepository{getResult: &AIProject{ID: projectID, OrganizationID: orgID, Status: status}}
			svc := &Service{repo: repo}
			err := svc.Delete(context.Background(), orgID, projectID, auth.RoleAdmin, uuid.New())
			if !errors.Is(err, ErrProjectDeletionBlocked) || repo.deletedID != uuid.Nil {
				t.Fatalf("Delete(%s) = %v deleted=%s, want retention/retirement conflict", status, err, repo.deletedID)
			}
		})
	}
}

func TestServiceListFiltersAndPagination(t *testing.T) {
	t.Run("invalid sort returns ErrInvalid and sort field", func(t *testing.T) {
		sort := "garbage"

		fields, err := (ListRequest{Sort: &sort}).Validate()
		if !errors.Is(err, ErrInvalid) {
			t.Fatalf("Validate() error = %v, want %v", err, ErrInvalid)
		}
		if len(fields["sort"]) == 0 {
			t.Fatalf("Validate() fields = %#v, want sort error", fields)
		}
	})

	t.Run("valid sort and order are passed safely", func(t *testing.T) {
		sort := "created_at"
		order := "desc"
		items := []*AIProject{
			{Name: "newer"},
			{Name: "older"},
		}
		repo := &fakeProjectRepository{listResult: items, listTotal: len(items)}
		svc := &Service{repo: repo}

		got, total, err := svc.List(context.Background(), uuid.New(), ListRequest{
			Sort:  &sort,
			Order: &order,
		}, 1, 20)
		if err != nil {
			t.Fatalf("List() error = %v", err)
		}
		if total != 2 || len(got) != 2 || got[0].Name != "newer" || got[1].Name != "older" {
			t.Fatalf("List() items/total = %#v/%d, want returned slice in order and total 2", got, total)
		}
		if repo.listFilters.Sort != "created_at" || repo.listFilters.Order != "desc" {
			t.Fatalf("repo filters = %#v, want created_at desc", repo.listFilters)
		}
		if repo.lastQuery != "created_at DESC, id DESC" {
			t.Fatalf("order clause = %q, want created_at DESC, id DESC", repo.lastQuery)
		}
		if len(repo.lastArgs) != 2 || repo.lastArgs[0] != 20 || repo.lastArgs[1] != 0 {
			t.Fatalf("repo args = %#v, want limit 20 offset 0", repo.lastArgs)
		}
	})

	t.Run("page_size 200 clamps to 100", func(t *testing.T) {
		repo := &fakeProjectRepository{}
		svc := &Service{repo: repo}

		_, _, err := svc.List(context.Background(), uuid.New(), ListRequest{}, 1, 200)
		if err != nil {
			t.Fatalf("List() error = %v", err)
		}
		if repo.listFilters.PageSize != 100 {
			t.Fatalf("PageSize = %d, want 100", repo.listFilters.PageSize)
		}
	})

	t.Run("page_size 0 defaults to 20", func(t *testing.T) {
		repo := &fakeProjectRepository{}
		svc := &Service{repo: repo}

		_, _, err := svc.List(context.Background(), uuid.New(), ListRequest{}, 1, 0)
		if err != nil {
			t.Fatalf("List() error = %v", err)
		}
		if repo.listFilters.PageSize != 20 {
			t.Fatalf("PageSize = %d, want 20", repo.listFilters.PageSize)
		}
	})
}

func TestHandlerListClampedPageSizeMeta(t *testing.T) {
	repo := &fakeProjectRepository{listTotal: 250}
	handler := NewHandler(&Service{repo: repo}, nil)
	req := httptest.NewRequest(http.MethodGet, "/projects?page_size=200", nil)
	req = req.WithContext(auth.WithOrganizationID(req.Context(), uuid.New()))
	rec := httptest.NewRecorder()

	handler.List(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var body struct {
		Meta struct {
			Page       int `json:"page"`
			PageSize   int `json:"page_size"`
			Total      int `json:"total"`
			TotalPages int `json:"total_pages"`
		} `json:"meta"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Meta.PageSize != 100 || body.Meta.TotalPages != 3 {
		t.Fatalf("meta = %#v, want page_size 100 and total_pages 3", body.Meta)
	}
}

func TestHandlerListInvalidSortDetails(t *testing.T) {
	handler := NewHandler(&Service{repo: &fakeProjectRepository{}}, nil)
	req := httptest.NewRequest(http.MethodGet, "/projects?sort=garbage", nil)
	req = req.WithContext(auth.WithOrganizationID(req.Context(), uuid.New()))
	rec := httptest.NewRecorder()

	handler.List(rec, req)

	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status = %d, want %d: %s", rec.Code, http.StatusUnprocessableEntity, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"sort"`) || !strings.Contains(rec.Body.String(), "created_at") {
		t.Fatalf("response body = %s, want details.sort with accepted values", rec.Body.String())
	}
}

func TestHandlerSummaryResponseShape(t *testing.T) {
	orgID := uuid.New()
	projectID := uuid.New()
	updatedAt := time.Date(2026, 5, 15, 14, 30, 0, 0, time.UTC)
	repo := &fakeProjectRepository{
		getResult: &AIProject{
			ID:             projectID,
			OrganizationID: orgID,
			Name:           "Claims triage",
			AIType:         AITypeRAG,
			Status:         StatusDraft,
			UpdatedAt:      updatedAt,
		},
		summaryRow: SummaryRow{RisksBySeverity: emptySeverityCounts()},
	}
	handler := NewHandler(&Service{repo: repo}, nil)
	req := httptest.NewRequest(http.MethodGet, "/projects/"+projectID.String()+"/summary", nil)
	req = req.WithContext(auth.WithOrganizationID(req.Context(), orgID))
	routeCtx := chi.NewRouteContext()
	routeCtx.URLParams.Add("id", projectID.String())
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, routeCtx))
	rec := httptest.NewRecorder()

	handler.HandleSummary(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d: %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var body struct {
		Data SummaryResponse `json:"data"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&body); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if body.Data.Project.ID != projectID || body.Data.Project.Name != "Claims triage" {
		t.Fatalf("project response = %#v, want project body", body.Data.Project)
	}
	if body.Data.LastUpdated != "2026-05-15T14:30:00Z" {
		t.Fatalf("last_updated = %q, want project updated_at", body.Data.LastUpdated)
	}
	if body.Data.RisksCount != 0 || body.Data.OpenActions != 0 || body.Data.HasMapAssessment {
		t.Fatalf("counts = %#v, want zeros/false", body.Data)
	}
	for key, want := range emptySeverityCounts() {
		if body.Data.RisksBySeverity[key] != want {
			t.Fatalf("risks_by_severity[%q] = %d, want %d", key, body.Data.RisksBySeverity[key], want)
		}
	}
}

func stringPointer(value string) *string {
	return &value
}
