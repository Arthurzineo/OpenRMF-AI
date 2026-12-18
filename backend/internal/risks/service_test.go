package risks

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizations"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/projects"
)

type fakeRiskRepository struct {
	listOrgID    uuid.UUID
	listFilters  ListFilters
	listResult   []*Risk
	listTotal    int
	listErr      error
	getResult    *Risk
	getErr       error
	updatedOrgID uuid.UUID
	updatedID    uuid.UUID
	updatedPatch UpdatePatch
	updateResult *Risk
	updateErr    error
	createdItem  *Risk
	deleteCalled bool
	deletedOrgID uuid.UUID
	deletedID    uuid.UUID
	statsOrgID   uuid.UUID
	statsResult  StatsResult
	statsErr     error
}

func (f *fakeRiskRepository) Create(ctx context.Context, item *Risk) (*Risk, error) {
	f.createdItem = item
	return item, nil
}

func (f *fakeRiskRepository) List(ctx context.Context, orgID uuid.UUID, filters ListFilters) ([]*Risk, int, error) {
	f.listOrgID = orgID
	f.listFilters = filters
	return f.listResult, f.listTotal, f.listErr
}

func (f *fakeRiskRepository) GetByID(ctx context.Context, orgID, id uuid.UUID) (*Risk, error) {
	if f.getResult != nil || f.getErr != nil {
		return f.getResult, f.getErr
	}
	return nil, ErrNotFound
}

func (f *fakeRiskRepository) Update(ctx context.Context, orgID, id uuid.UUID, patch UpdatePatch) (*Risk, error) {
	f.updatedOrgID = orgID
	f.updatedID = id
	f.updatedPatch = patch
	if f.updateResult != nil || f.updateErr != nil {
		return f.updateResult, f.updateErr
	}

	item := &Risk{ID: id, OrganizationID: orgID, Title: "Stored risk", Source: SourceManual, Category: CategorySecurity, Status: StatusNew}
	if f.getResult != nil {
		*item = *f.getResult
	}
	if patch.Impact != nil {
		item.Impact = patch.Impact
	}
	if patch.Probability != nil {
		item.Probability = patch.Probability
	}
	if patch.SeveritySet {
		item.Severity = patch.Severity
	}
	return item, nil
}

func (f *fakeRiskRepository) Delete(ctx context.Context, orgID, id uuid.UUID) error {
	f.deleteCalled = true
	f.deletedOrgID = orgID
	f.deletedID = id
	return nil
}

func (f *fakeRiskRepository) Stats(ctx context.Context, orgID uuid.UUID) (StatsResult, error) {
	f.statsOrgID = orgID
	return f.statsResult, f.statsErr
}

type fakeProjectRepository struct {
	getOrgID  uuid.UUID
	getID     uuid.UUID
	getResult *projects.AIProject
	getErr    error
}

type fakeMapAssessmentRepository struct {
	getOrgID  uuid.UUID
	getID     uuid.UUID
	getResult MapAssessmentReference
	getErr    error
}

func (f *fakeMapAssessmentRepository) GetByID(ctx context.Context, orgID, id uuid.UUID) (MapAssessmentReference, error) {
	f.getOrgID = orgID
	f.getID = id
	if f.getErr != nil {
		return MapAssessmentReference{}, f.getErr
	}
	if f.getResult.ID != uuid.Nil {
		return f.getResult, nil
	}
	return MapAssessmentReference{ID: id, ProjectID: uuid.New()}, nil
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

func (f *fakeProjectRepository) GetByID(ctx context.Context, orgID, id uuid.UUID) (*projects.AIProject, error) {
	f.getOrgID = orgID
	f.getID = id
	if f.getResult != nil || f.getErr != nil {
		return f.getResult, f.getErr
	}
	return &projects.AIProject{ID: id, OrganizationID: orgID}, nil
}

func TestServiceCreateValidatesRelatedProjectAndMapAssessment(t *testing.T) {
	orgID := uuid.New()
	projectID := uuid.New()
	mapID := uuid.New()
	status := string(StatusNew)
	repo := &fakeRiskRepository{}
	projectsRepo := &fakeProjectRepository{}
	mapRepo := &fakeMapAssessmentRepository{
		getResult: MapAssessmentReference{ID: mapID, ProjectID: uuid.New()},
	}
	svc := &Service{repo: repo, projectsRepo: projectsRepo, mapRepo: mapRepo}

	item, fields, err := svc.Create(context.Background(), orgID, auth.RoleAdmin, uuid.New(), CreateRequest{
		ProjectID:       &projectID,
		MapAssessmentID: &mapID,
		Title:           "Cross tenant reference",
		Source:          string(SourceManual),
		Category:        string(CategorySecurity),
		Status:          &status,
	})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("Create() error = %v, want %v", err, ErrInvalid)
	}
	if item != nil {
		t.Fatalf("Create() item = %#v, want nil", item)
	}
	if len(fields["map_assessment_id"]) == 0 {
		t.Fatalf("Create() fields = %#v, want map_assessment_id error", fields)
	}
	if repo.createdItem != nil {
		t.Fatalf("repo.Create called with %#v, want not called", repo.createdItem)
	}
	if projectsRepo.getOrgID != orgID || projectsRepo.getID != projectID {
		t.Fatalf("project lookup = %s/%s, want %s/%s", projectsRepo.getOrgID, projectsRepo.getID, orgID, projectID)
	}
	if mapRepo.getOrgID != orgID || mapRepo.getID != mapID {
		t.Fatalf("map lookup = %s/%s, want %s/%s", mapRepo.getOrgID, mapRepo.getID, orgID, mapID)
	}
}

func TestServiceCreateRejectsOwnerOutsideOrganization(t *testing.T) {
	orgID := uuid.New()
	ownerID := uuid.New()
	status := string(StatusNew)
	repo := &fakeRiskRepository{}
	svc := &Service{repo: repo, members: fakeMemberLookup{err: organizations.ErrNotFound}}

	item, fields, err := svc.Create(context.Background(), orgID, auth.RoleAdmin, uuid.New(), CreateRequest{
		Title:       "Owner outside org",
		Source:      string(SourceManual),
		Category:    string(CategorySecurity),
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
	if repo.createdItem != nil {
		t.Fatalf("repo.Create called with %#v, want not called", repo.createdItem)
	}
}

func TestServiceUpdateRecomputesSeverityWithExistingProbability(t *testing.T) {
	orgID := uuid.New()
	riskID := uuid.New()
	impact := 2
	probability := 3
	severity := Severity(6)
	newImpact := 4
	repo := &fakeRiskRepository{
		getResult: &Risk{
			ID:             riskID,
			OrganizationID: orgID,
			Title:          "Stored risk",
			Source:         SourceManual,
			Category:       CategorySecurity,
			Impact:         &impact,
			Probability:    &probability,
			Severity:       &severity,
			Status:         StatusNew,
		},
	}
	svc := &Service{repo: repo}

	item, fields, err := svc.Update(context.Background(), orgID, riskID, auth.RoleAdmin, uuid.New(), UpdateRequest{Impact: &newImpact})
	if err != nil {
		t.Fatalf("Update() error = %v, fields = %#v", err, fields)
	}

	if repo.updatedOrgID != orgID || repo.updatedID != riskID {
		t.Fatalf("repo update target = %s/%s, want %s/%s", repo.updatedOrgID, repo.updatedID, orgID, riskID)
	}
	if repo.updatedPatch.Severity == nil {
		t.Fatal("patch.Severity = nil, want 12")
	}
	if !repo.updatedPatch.SeveritySet {
		t.Fatal("patch.SeveritySet = false, want true")
	}
	if *repo.updatedPatch.Severity != Severity(12) {
		t.Fatalf("patch.Severity = %d, want 12", *repo.updatedPatch.Severity)
	}
	if item.Severity == nil || *item.Severity != Severity(12) {
		t.Fatalf("item.Severity = %#v, want 12", item.Severity)
	}
	if item.Severity.Label() != "high" {
		t.Fatalf("item.Severity.Label() = %q, want high", item.Severity.Label())
	}
}

func TestServiceListForProjectValidatesProjectAndInjectsProjectFilter(t *testing.T) {
	orgID := uuid.New()
	projectID := uuid.New()
	repo := &fakeRiskRepository{listResult: []*Risk{}, listTotal: 7}
	projectsRepo := &fakeProjectRepository{}
	svc := &Service{repo: repo, projectsRepo: projectsRepo}

	items, total, err := svc.ListForProject(context.Background(), orgID, projectID, ListFilters{
		Sort:     "title",
		Order:    "asc",
		Page:     2,
		PageSize: 5,
	})
	if err != nil {
		t.Fatalf("ListForProject() error = %v", err)
	}
	if items == nil {
		t.Fatal("ListForProject() items = nil, want empty slice")
	}
	if total != 7 {
		t.Fatalf("ListForProject() total = %d, want 7", total)
	}
	if projectsRepo.getOrgID != orgID || projectsRepo.getID != projectID {
		t.Fatalf("project lookup = %s/%s, want %s/%s", projectsRepo.getOrgID, projectsRepo.getID, orgID, projectID)
	}
	if repo.listOrgID != orgID {
		t.Fatalf("repo list org = %s, want %s", repo.listOrgID, orgID)
	}
	if repo.listFilters.ProjectID == nil || *repo.listFilters.ProjectID != projectID {
		t.Fatalf("repo project filter = %#v, want %s", repo.listFilters.ProjectID, projectID)
	}
	if repo.listFilters.Sort != "title" || repo.listFilters.Order != "asc" || repo.listFilters.Page != 2 || repo.listFilters.PageSize != 5 {
		t.Fatalf("repo filters = %#v, want normalized input filters", repo.listFilters)
	}
}

func TestServiceListForProjectRejectsProjectIDOverride(t *testing.T) {
	orgID := uuid.New()
	projectID := uuid.New()
	overrideID := uuid.New()
	repo := &fakeRiskRepository{}
	projectsRepo := &fakeProjectRepository{}
	svc := &Service{repo: repo, projectsRepo: projectsRepo}

	_, _, err := svc.ListForProject(context.Background(), orgID, projectID, ListFilters{ProjectID: &overrideID})
	if err == nil {
		t.Fatal("ListForProject() error = nil, want ErrInvalid")
	}
	if err != ErrInvalid {
		t.Fatalf("ListForProject() error = %v, want %v", err, ErrInvalid)
	}
	if projectsRepo.getID != uuid.Nil {
		t.Fatalf("project lookup happened for invalid filters: %s", projectsRepo.getID)
	}
	if repo.listOrgID != uuid.Nil {
		t.Fatalf("repo list happened for invalid filters: %s", repo.listOrgID)
	}
}

func TestServiceDeleteRequiresTransactionalDependencies(t *testing.T) {
	orgID := uuid.New()
	riskID := uuid.New()
	repo := &fakeRiskRepository{
		getResult: &Risk{
			ID:             riskID,
			OrganizationID: orgID,
			Title:          "Stored risk",
			Source:         SourceManual,
			Category:       CategorySecurity,
			Status:         StatusNew,
		},
	}
	svc := &Service{repo: repo}

	err := svc.Delete(context.Background(), orgID, riskID, auth.RoleAdmin, uuid.New())
	if !errors.Is(err, errTransactionalDeleteUnavailable) {
		t.Fatalf("Delete() error = %v, want errTransactionalDeleteUnavailable", err)
	}
	if repo.deleteCalled {
		t.Fatalf("repo.Delete called for %s/%s, want no fallback delete", repo.deletedOrgID, repo.deletedID)
	}
}
