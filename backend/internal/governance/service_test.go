package governance

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizations"
)

type fakeGovernanceRepository struct {
	createdOrgID uuid.UUID
	createdItem  *GovernanceItem
	createResult *GovernanceItem
	createErr    error
	getResult    *GovernanceItem
	getErr       error
	updatedOrgID uuid.UUID
	updatedID    uuid.UUID
	updatedPatch UpdatePatch
	updateResult *GovernanceItem
	updateErr    error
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

func (f *fakeGovernanceRepository) Create(ctx context.Context, orgID uuid.UUID, item *GovernanceItem) (*GovernanceItem, error) {
	f.createdOrgID = orgID
	f.createdItem = item
	if f.createResult != nil || f.createErr != nil {
		return f.createResult, f.createErr
	}
	return item, nil
}

func (f *fakeGovernanceRepository) GetByID(ctx context.Context, orgID, id uuid.UUID) (*GovernanceItem, error) {
	if f.getResult != nil || f.getErr != nil {
		return f.getResult, f.getErr
	}
	return nil, ErrNotFound
}

func (f *fakeGovernanceRepository) List(ctx context.Context, orgID uuid.UUID, filters ListFilters) ([]*GovernanceItem, int, error) {
	return nil, 0, nil
}

func (f *fakeGovernanceRepository) Update(ctx context.Context, orgID, id uuid.UUID, patch UpdatePatch) (*GovernanceItem, error) {
	f.updatedOrgID = orgID
	f.updatedID = id
	f.updatedPatch = patch
	if f.updateResult != nil || f.updateErr != nil {
		return f.updateResult, f.updateErr
	}
	item := &GovernanceItem{
		ID:             id,
		OrganizationID: orgID,
		Type:           TypeAIPolicy,
		Title:          "AI policy",
		Status:         StatusDraft,
	}
	if f.getResult != nil {
		*item = *f.getResult
	}
	if patch.Type != nil {
		item.Type = Type(*patch.Type)
	}
	if patch.Title != nil {
		item.Title = *patch.Title
	}
	if patch.Description != nil {
		item.Description = patch.Description
	}
	if patch.Status != nil {
		item.Status = Status(*patch.Status)
	}
	if patch.MaturityLevel != nil {
		item.MaturityLevel = patch.MaturityLevel
	}
	if patch.OwnerUserID != nil {
		item.OwnerUserID = patch.OwnerUserID
	}
	if patch.LastReviewAt != nil {
		item.LastReviewAt = patch.LastReviewAt
	}
	if patch.NextReviewAt != nil {
		item.NextReviewAt = patch.NextReviewAt
	}
	if patch.EvidenceRequired != nil {
		item.EvidenceRequired = *patch.EvidenceRequired
	}
	return item, nil
}

func (f *fakeGovernanceRepository) Delete(ctx context.Context, orgID, id uuid.UUID) error {
	return ErrNotFound
}

func TestServiceCreatePropagatesValidationErrors(t *testing.T) {
	svc := &Service{repo: &fakeGovernanceRepository{}}

	item, fields, err := svc.Create(context.Background(), uuid.New(), CreateRequest{})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("Create() error = %v, want %v", err, ErrInvalid)
	}
	if item != nil {
		t.Fatalf("Create() item = %#v, want nil", item)
	}
	if len(fields["type"]) == 0 || len(fields["title"]) == 0 || len(fields["status"]) == 0 {
		t.Fatalf("Create() fields = %#v, want type, title, and status errors", fields)
	}
}

func TestServiceCreateMapsRequestToRepositoryItem(t *testing.T) {
	orgID := uuid.New()
	ownerID := uuid.New()
	description := "AI usage rules"
	maturityLevel := 3
	lastReviewAt := "2026-05-14T10:30:00Z"
	nextReviewAt := "2026-06-14T10:30:00Z"
	evidenceRequired := true
	repo := &fakeGovernanceRepository{}
	svc := &Service{repo: repo, members: fakeMemberLookup{}}

	_, fields, err := svc.Create(context.Background(), orgID, CreateRequest{
		Type:             string(TypeAIPolicy),
		Title:            "AI policy",
		Description:      &description,
		Status:           string(StatusDraft),
		MaturityLevel:    &maturityLevel,
		OwnerUserID:      &ownerID,
		LastReviewAt:     &lastReviewAt,
		NextReviewAt:     &nextReviewAt,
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
	if item.Type != TypeAIPolicy || item.Title != "AI policy" || item.Status != StatusDraft {
		t.Fatalf("item core fields = %#v", item)
	}
	if item.Description == nil || *item.Description != description {
		t.Fatalf("item.Description = %#v, want %q", item.Description, description)
	}
	if item.MaturityLevel == nil || *item.MaturityLevel != maturityLevel {
		t.Fatalf("item.MaturityLevel = %#v, want %d", item.MaturityLevel, maturityLevel)
	}
	if item.OwnerUserID == nil || *item.OwnerUserID != ownerID {
		t.Fatalf("item.OwnerUserID = %#v, want %s", item.OwnerUserID, ownerID)
	}
	if item.LastReviewAt == nil || !item.LastReviewAt.Equal(time.Date(2026, 5, 14, 10, 30, 0, 0, time.UTC)) {
		t.Fatalf("item.LastReviewAt = %#v, want 2026-05-14T10:30:00Z", item.LastReviewAt)
	}
	if item.NextReviewAt == nil || !item.NextReviewAt.Equal(time.Date(2026, 6, 14, 10, 30, 0, 0, time.UTC)) {
		t.Fatalf("item.NextReviewAt = %#v, want 2026-06-14T10:30:00Z", item.NextReviewAt)
	}
	if !item.EvidenceRequired {
		t.Fatal("item.EvidenceRequired = false, want true")
	}
}

func TestServiceReviewDates(t *testing.T) {
	fakeNow := time.Date(2026, 5, 15, 12, 0, 0, 0, time.UTC)
	nextReview := fakeNow.AddDate(0, 6, 0)
	explicitLast := "2026-04-01T10:00:00Z"
	explicitNext := "2026-10-01T10:00:00Z"

	t.Run("CreateActiveSetsLastReview", func(t *testing.T) {
		repo := &fakeGovernanceRepository{}
		svc := &Service{repo: repo, Now: func() time.Time { return fakeNow }}

		item, fields, err := svc.Create(context.Background(), uuid.New(), CreateRequest{
			Type:   string(TypeAIPolicy),
			Title:  "AI policy",
			Status: string(StatusActive),
		})
		if err != nil {
			t.Fatalf("Create() error = %v, fields = %#v", err, fields)
		}
		if item.LastReviewAt == nil || !item.LastReviewAt.Equal(fakeNow) {
			t.Fatalf("LastReviewAt = %#v, want %s", item.LastReviewAt, fakeNow)
		}
	})

	t.Run("CreateActiveSetsNextReview", func(t *testing.T) {
		repo := &fakeGovernanceRepository{}
		svc := &Service{repo: repo, Now: func() time.Time { return fakeNow }}

		item, fields, err := svc.Create(context.Background(), uuid.New(), CreateRequest{
			Type:   string(TypeAIPolicy),
			Title:  "AI policy",
			Status: string(StatusActive),
		})
		if err != nil {
			t.Fatalf("Create() error = %v, fields = %#v", err, fields)
		}
		if item.NextReviewAt == nil || !item.NextReviewAt.Equal(nextReview) {
			t.Fatalf("NextReviewAt = %#v, want %s", item.NextReviewAt, nextReview)
		}
	})

	t.Run("CreateActiveExplicitDatesKept", func(t *testing.T) {
		repo := &fakeGovernanceRepository{}
		svc := &Service{repo: repo, Now: func() time.Time { return fakeNow }}

		item, fields, err := svc.Create(context.Background(), uuid.New(), CreateRequest{
			Type:         string(TypeAIPolicy),
			Title:        "AI policy",
			Status:       string(StatusActive),
			LastReviewAt: &explicitLast,
			NextReviewAt: &explicitNext,
		})
		if err != nil {
			t.Fatalf("Create() error = %v, fields = %#v", err, fields)
		}
		wantLast, _ := time.Parse(timestampLayout, explicitLast)
		wantNext, _ := time.Parse(timestampLayout, explicitNext)
		if item.LastReviewAt == nil || !item.LastReviewAt.Equal(wantLast) {
			t.Fatalf("LastReviewAt = %#v, want %s", item.LastReviewAt, wantLast)
		}
		if item.NextReviewAt == nil || !item.NextReviewAt.Equal(wantNext) {
			t.Fatalf("NextReviewAt = %#v, want %s", item.NextReviewAt, wantNext)
		}
	})

	t.Run("CreateDraftDoesNotAutoSet", func(t *testing.T) {
		repo := &fakeGovernanceRepository{}
		svc := &Service{repo: repo, Now: func() time.Time { return fakeNow }}

		item, fields, err := svc.Create(context.Background(), uuid.New(), CreateRequest{
			Type:   string(TypeAIPolicy),
			Title:  "AI policy",
			Status: string(StatusDraft),
		})
		if err != nil {
			t.Fatalf("Create() error = %v, fields = %#v", err, fields)
		}
		if item.LastReviewAt != nil || item.NextReviewAt != nil {
			t.Fatalf("review dates = %#v/%#v, want nil/nil", item.LastReviewAt, item.NextReviewAt)
		}
	})

	t.Run("UpdateTransitionToActiveAutoSets", func(t *testing.T) {
		orgID := uuid.New()
		itemID := uuid.New()
		active := string(StatusActive)
		repo := &fakeGovernanceRepository{
			getResult: &GovernanceItem{ID: itemID, OrganizationID: orgID, Type: TypeAIPolicy, Title: "AI policy", Status: StatusDraft},
		}
		svc := &Service{repo: repo, Now: func() time.Time { return fakeNow }}

		item, fields, err := svc.Update(context.Background(), orgID, itemID, UpdateRequest{Status: &active})
		if err != nil {
			t.Fatalf("Update() error = %v, fields = %#v", err, fields)
		}
		if item.LastReviewAt == nil || !item.LastReviewAt.Equal(fakeNow) {
			t.Fatalf("LastReviewAt = %#v, want %s", item.LastReviewAt, fakeNow)
		}
		if item.NextReviewAt == nil || !item.NextReviewAt.Equal(nextReview) {
			t.Fatalf("NextReviewAt = %#v, want %s", item.NextReviewAt, nextReview)
		}
	})

	t.Run("UpdateAlreadyActiveDoesNotResetReview", func(t *testing.T) {
		orgID := uuid.New()
		itemID := uuid.New()
		existingLast := time.Date(2026, 3, 1, 9, 0, 0, 0, time.UTC)
		title := "Updated AI policy"
		repo := &fakeGovernanceRepository{
			updateResult: &GovernanceItem{ID: itemID, OrganizationID: orgID, Type: TypeAIPolicy, Title: title, Status: StatusActive, LastReviewAt: &existingLast},
		}
		svc := &Service{repo: repo, Now: func() time.Time { return fakeNow }}

		item, fields, err := svc.Update(context.Background(), orgID, itemID, UpdateRequest{Title: &title})
		if err != nil {
			t.Fatalf("Update() error = %v, fields = %#v", err, fields)
		}
		if repo.updatedPatch.LastReviewAt != nil {
			t.Fatalf("patch.LastReviewAt = %#v, want nil", repo.updatedPatch.LastReviewAt)
		}
		if item.LastReviewAt == nil || !item.LastReviewAt.Equal(existingLast) {
			t.Fatalf("LastReviewAt = %#v, want %s", item.LastReviewAt, existingLast)
		}
	})

	t.Run("UpdateActiveWithExplicitLastReview", func(t *testing.T) {
		orgID := uuid.New()
		itemID := uuid.New()
		active := string(StatusActive)
		repo := &fakeGovernanceRepository{
			getResult: &GovernanceItem{ID: itemID, OrganizationID: orgID, Type: TypeAIPolicy, Title: "AI policy", Status: StatusDraft},
		}
		svc := &Service{repo: repo, Now: func() time.Time { return fakeNow }}

		item, fields, err := svc.Update(context.Background(), orgID, itemID, UpdateRequest{
			Status:       &active,
			LastReviewAt: &explicitLast,
		})
		if err != nil {
			t.Fatalf("Update() error = %v, fields = %#v", err, fields)
		}
		wantLast, _ := time.Parse(timestampLayout, explicitLast)
		if item.LastReviewAt == nil || !item.LastReviewAt.Equal(wantLast) {
			t.Fatalf("LastReviewAt = %#v, want %s", item.LastReviewAt, wantLast)
		}
		if repo.updatedPatch.NextReviewAt != nil {
			t.Fatalf("patch.NextReviewAt = %#v, want nil", repo.updatedPatch.NextReviewAt)
		}
		if item.NextReviewAt != nil {
			t.Fatalf("NextReviewAt = %#v, want nil", item.NextReviewAt)
		}
	})
}
