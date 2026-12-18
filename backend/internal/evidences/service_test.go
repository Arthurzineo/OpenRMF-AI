package evidences

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/auth"
)

func timePointer(value time.Time) *time.Time {
	return &value
}

func TestServiceCreateURLListGetAndDownload(t *testing.T) {
	orgID := uuid.New()
	userID := uuid.New()
	relatedID := uuid.New()
	repo := &testEvidenceRepository{items: map[uuid.UUID]*Evidence{}}
	svc := &Service{
		repo: repo,
		lookups: RelatedEntityLookups{
			Projects: RelatedEntityLookupFunc(func(ctx context.Context, gotOrgID, gotID uuid.UUID) (string, error) {
				if gotOrgID != orgID || gotID != relatedID {
					t.Fatalf("lookup got org=%s id=%s, want org=%s id=%s", gotOrgID, gotID, orgID, relatedID)
				}
				return "Project", nil
			}),
		},
		storage: NewStorage(t.TempDir()),
	}

	item, fields, err := svc.CreateURL(context.Background(), orgID, userID, CreateRequest{
		RelatedEntityType: string(RelatedEntityTypeProject),
		RelatedEntityID:   relatedID,
		EvidenceType:      string(EvidenceTypeLink),
		FileName:          stringPointer(" external link "),
		URL:               stringPointer(" https://example.com/evidence.pdf "),
		Description:       stringPointer("  description  "),
		ValidUntil:        timePointer(time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)),
	})
	if err != nil {
		t.Fatalf("CreateURL() error = %v, fields = %#v", err, fields)
	}
	if item.URL == nil || *item.URL != "https://example.com/evidence.pdf" || item.ReviewStatus != ReviewStatusPending {
		t.Fatalf("CreateURL() item = %#v", item)
	}
	if item.FileName == nil || *item.FileName != "external link" || item.Description == nil || *item.Description != "description" {
		t.Fatalf("trimmed fields not applied: %#v", item)
	}
	if item.ValidUntil == nil || item.ValidUntil.Format(dateLayout) != "2026-12-31" {
		t.Fatalf("valid_until = %#v, want 2026-12-31", item.ValidUntil)
	}

	got, err := svc.Get(context.Background(), orgID, item.ID)
	if err != nil || got.ID != item.ID || got.RelatedEntityName == nil || *got.RelatedEntityName != "Project" {
		t.Fatalf("Get() = %#v, %v; want created item", got, err)
	}

	items, total, err := svc.List(context.Background(), orgID, ListFilters{PageSize: 500})
	if err != nil {
		t.Fatalf("List() error = %v", err)
	}
	if total != 1 || len(items) != 1 || items[0].RelatedEntityName == nil || *items[0].RelatedEntityName != "Project" || repo.listFilters.Page != defaultPage || repo.listFilters.PageSize != maxPageSize {
		t.Fatalf("List() items=%#v total=%d filters=%#v", items, total, repo.listFilters)
	}

	related, err := svc.ListByRelated(context.Background(), orgID, RelatedEntityTypeProject, relatedID)
	if err != nil || len(related) != 1 || related[0].ID != item.ID || related[0].RelatedEntityName == nil || *related[0].RelatedEntityName != "Project" {
		t.Fatalf("ListByRelated() = %#v, %v; want created item", related, err)
	}
	if _, err := svc.Download(context.Background(), orgID, item.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Download(url-only) error = %v, want ErrNotFound", err)
	}
}

func TestServiceDeleteByRelatedEntityRemovesOnlyMatchingEvidence(t *testing.T) {
	orgID := uuid.New()
	relatedID := uuid.New()
	otherID := uuid.New()
	matchID := uuid.New()
	otherEvidenceID := uuid.New()
	repo := &testEvidenceRepository{items: map[uuid.UUID]*Evidence{
		matchID: {
			ID:                matchID,
			OrganizationID:    orgID,
			RelatedEntityType: RelatedEntityTypeRisk,
			RelatedEntityID:   relatedID,
			EvidenceType:      EvidenceTypeDocument,
			ReviewStatus:      ReviewStatusPending,
		},
		otherEvidenceID: {
			ID:                otherEvidenceID,
			OrganizationID:    orgID,
			RelatedEntityType: RelatedEntityTypeRisk,
			RelatedEntityID:   otherID,
			EvidenceType:      EvidenceTypeDocument,
			ReviewStatus:      ReviewStatusPending,
		},
	}}
	svc := &Service{repo: repo, storage: NewStorage(t.TempDir())}

	count, err := svc.DeleteByRelatedEntity(context.Background(), nil, orgID, RelatedEntityTypeRisk, relatedID)
	if err != nil {
		t.Fatalf("DeleteByRelatedEntity() error = %v", err)
	}
	if count != 1 {
		t.Fatalf("DeleteByRelatedEntity() count = %d, want 1", count)
	}
	if _, ok := repo.items[matchID]; ok {
		t.Fatal("matching evidence should be deleted")
	}
	if _, ok := repo.items[otherEvidenceID]; !ok {
		t.Fatal("unrelated evidence should be retained")
	}
}

func TestServiceDeletePreservesEvidenceForNonReviewer(t *testing.T) {
	orgID := uuid.New()
	evidenceID := uuid.New()
	storage := NewStorage(t.TempDir())
	path, err := storage.Save(orgID, evidenceID, "pdf", strings.NewReader("%PDF-1.4\n"))
	if err != nil {
		t.Fatal(err)
	}
	repo := &testEvidenceRepository{items: map[uuid.UUID]*Evidence{
		evidenceID: {ID: evidenceID, OrganizationID: orgID, FilePath: &path},
	}}
	svc := &Service{repo: repo, storage: storage}

	if err := svc.Delete(context.Background(), orgID, evidenceID, auth.RoleProjectOwner); !errors.Is(err, ErrForbiddenDelete) {
		t.Fatalf("Delete(project_owner) error = %v, want ErrForbiddenDelete", err)
	}
	if _, ok := repo.items[evidenceID]; !ok {
		t.Fatal("forbidden delete removed metadata")
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("forbidden delete removed file: %v", err)
	}

	if err := svc.Delete(context.Background(), orgID, evidenceID, auth.RoleAIGovernanceManager); err != nil {
		t.Fatalf("Delete(governance_manager) error = %v", err)
	}
	if _, ok := repo.items[evidenceID]; ok {
		t.Fatal("authorized delete retained metadata")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("authorized delete file stat = %v, want not exist", err)
	}
}

func TestServiceDeleteNeverRemovesFileOutsideEvidenceStorage(t *testing.T) {
	orgID, evidenceID := uuid.New(), uuid.New()
	outside := filepath.Join(t.TempDir(), "unrelated.pdf")
	if err := os.WriteFile(outside, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	repo := &testEvidenceRepository{items: map[uuid.UUID]*Evidence{
		evidenceID: {ID: evidenceID, OrganizationID: orgID, FilePath: &outside},
	}}
	svc := &Service{repo: repo, storage: NewStorage(t.TempDir())}
	if err := svc.Delete(context.Background(), orgID, evidenceID, auth.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(outside); err != nil {
		t.Fatalf("Delete removed unrelated file: %v", err)
	}
}

func TestServiceCreateRejectsInvalidURLPayloads(t *testing.T) {
	orgID := uuid.New()
	userID := uuid.New()
	relatedID := uuid.New()
	svc := &Service{
		repo: &testEvidenceRepository{},
		lookups: RelatedEntityLookups{
			Projects: RelatedEntityLookupFunc(func(ctx context.Context, orgID, id uuid.UUID) (string, error) { return "", nil }),
		},
		storage: NewStorage(t.TempDir()),
	}
	base := CreateRequest{
		RelatedEntityType: string(RelatedEntityTypeProject),
		RelatedEntityID:   relatedID,
		EvidenceType:      string(EvidenceTypeLink),
		FileName:          stringPointer("external link"),
	}

	tests := []struct {
		name    string
		url     *string
		wantErr error
	}{
		{name: "file_scheme", url: stringPointer("file:///etc/passwd"), wantErr: ErrInvalidURLScheme},
		{name: "invalid_scheme", url: stringPointer("ftp://example.com/evidence.pdf"), wantErr: ErrInvalidURLScheme},
		{name: "missing_url", url: nil, wantErr: ErrFileOrURLRequired},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := base
			req.URL = tt.url
			_, fields, err := svc.CreateURL(context.Background(), orgID, userID, req)
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("CreateURL() error = %v, fields = %#v; want %v", err, fields, tt.wantErr)
			}
			if len(fields["url"]) == 0 {
				t.Fatalf("fields = %#v, want url validation error", fields)
			}
		})
	}
}

func TestServiceCreateRejectsFilenameTraversalPayloads(t *testing.T) {
	orgID := uuid.New()
	userID := uuid.New()
	relatedID := uuid.New()
	svc := &Service{
		repo: &testEvidenceRepository{},
		lookups: RelatedEntityLookups{
			Projects: RelatedEntityLookupFunc(func(ctx context.Context, orgID, id uuid.UUID) (string, error) { return "", nil }),
		},
		storage: NewStorage(t.TempDir()),
	}

	for _, filename := range []string{"../../etc/passwd", "foo\x00bar.pdf", ".hidden.pdf"} {
		t.Run(filename, func(t *testing.T) {
			_, fields, err := svc.Create(context.Background(), orgID, userID, CreateRequest{
				RelatedEntityType: string(RelatedEntityTypeProject),
				RelatedEntityID:   relatedID,
				EvidenceType:      string(EvidenceTypeDocument),
			}, UploadFile{
				Filename: filename,
				Size:     int64(len("%PDF-1.7\n")),
				File:     strings.NewReader("%PDF-1.7\n"),
			})
			if !errors.Is(err, ErrInvalidFilename) {
				t.Fatalf("Create() error = %v, fields = %#v; want ErrInvalidFilename", err, fields)
			}
		})
	}
}

func TestServiceReviewFlowAndAuthorization(t *testing.T) {
	orgID := uuid.New()
	evidenceID := uuid.New()
	userID := uuid.New()

	t.Run("pending_to_approved_by_admin", func(t *testing.T) {
		repo := newTestEvidenceRepositoryWithItem(orgID, evidenceID, ReviewStatusPending)
		svc := &Service{repo: repo, storage: NewStorage(t.TempDir())}

		item, fields, err := svc.Update(context.Background(), orgID, evidenceID, auth.RoleAdmin, userID, UpdateRequest{ReviewStatus: stringPointer(string(ReviewStatusApproved))})
		if err != nil {
			t.Fatalf("Update() error = %v, fields = %#v", err, fields)
		}
		if item.ReviewStatus != ReviewStatusApproved || item.ReviewedBy == nil || *item.ReviewedBy != userID || item.ReviewedAt == nil {
			t.Fatalf("approved item = %#v", item)
		}
	})

	t.Run("approved_to_pending_invalid", func(t *testing.T) {
		repo := newTestEvidenceRepositoryWithItem(orgID, evidenceID, ReviewStatusApproved)
		svc := &Service{repo: repo, storage: NewStorage(t.TempDir())}

		_, _, err := svc.Update(context.Background(), orgID, evidenceID, auth.RoleAdmin, userID, UpdateRequest{ReviewStatus: stringPointer(string(ReviewStatusPending))})
		if !errors.Is(err, ErrInvalidReviewStatusTransition) {
			t.Fatalf("Update() error = %v, want ErrInvalidReviewStatusTransition", err)
		}
	})

	t.Run("auditor_approve_forbidden", func(t *testing.T) {
		repo := newTestEvidenceRepositoryWithItem(orgID, evidenceID, ReviewStatusPending)
		svc := &Service{repo: repo, storage: NewStorage(t.TempDir())}

		_, _, err := svc.Update(context.Background(), orgID, evidenceID, auth.RoleAuditor, userID, UpdateRequest{ReviewStatus: stringPointer(string(ReviewStatusApproved))})
		if !errors.Is(err, ErrForbiddenReviewDecision) {
			t.Fatalf("Update() error = %v, want ErrForbiddenReviewDecision", err)
		}
	})

	t.Run("risk_analyst_cannot_expire_approved_evidence", func(t *testing.T) {
		repo := newTestEvidenceRepositoryWithItem(orgID, evidenceID, ReviewStatusApproved)
		svc := &Service{repo: repo, storage: NewStorage(t.TempDir())}

		_, _, err := svc.Update(context.Background(), orgID, evidenceID, auth.RoleRiskAnalyst, userID, UpdateRequest{ReviewStatus: stringPointer(string(ReviewStatusExpired))})
		if !errors.Is(err, ErrForbiddenReviewDecision) {
			t.Fatalf("Update() error = %v, want ErrForbiddenReviewDecision", err)
		}
		if got := repo.items[evidenceID].ReviewStatus; got != ReviewStatusApproved {
			t.Fatalf("review status = %q, want approved", got)
		}
	})
}

func TestServiceMarkExpiredAndRelatedErrorTranslation(t *testing.T) {
	orgID := uuid.New()
	evidenceID := uuid.New()
	repo := newTestEvidenceRepositoryWithItem(orgID, evidenceID, ReviewStatusApproved)
	svc := &Service{
		repo: repo,
		lookups: RelatedEntityLookups{
			Projects: RelatedEntityLookupFunc(func(ctx context.Context, orgID, id uuid.UUID) (string, error) {
				return "", ErrNotFound
			}),
		},
		storage: NewStorage(t.TempDir()),
	}

	count, err := svc.MarkExpired(context.Background())
	if err != nil {
		t.Fatalf("MarkExpired() error = %v", err)
	}
	if count != 1 || repo.items[evidenceID].ReviewStatus != ReviewStatusExpired {
		t.Fatalf("MarkExpired() count=%d item=%#v", count, repo.items[evidenceID])
	}

	_, _, err = svc.CreateURL(context.Background(), orgID, uuid.New(), CreateRequest{
		RelatedEntityType: string(RelatedEntityTypeProject),
		RelatedEntityID:   uuid.New(),
		EvidenceType:      string(EvidenceTypeLink),
		FileName:          stringPointer("external link"),
		URL:               stringPointer("https://example.com/evidence.pdf"),
	})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("CreateURL() lookup error = %v, want ErrNotFound", err)
	}
	items, total, err := svc.List(context.Background(), orgID, ListFilters{PageSize: defaultPageSize})
	if err != nil || total != 1 || len(items) != 1 || items[0].RelatedEntityName != nil {
		t.Fatalf("List() with deleted related entity = items=%#v total=%d err=%v; want item with empty name", items, total, err)
	}
	if translateRelatedEntityError(ErrUnknownRelatedEntity) != ErrUnknownRelatedEntity || translateRelatedEntityError(nil) != nil {
		t.Fatal("translateRelatedEntityError returned unexpected result")
	}
}

func TestServiceValidationHelpersAndDTO(t *testing.T) {
	now := time.Date(2026, 5, 19, 12, 0, 0, 0, time.UTC)
	reviewedAt := now.Add(time.Hour)
	reviewerID := uuid.New()
	size := int64(123)
	item := &Evidence{
		ID:                uuid.New(),
		OrganizationID:    uuid.New(),
		RelatedEntityType: RelatedEntityTypeRisk,
		RelatedEntityID:   uuid.New(),
		EvidenceType:      EvidenceTypeDocument,
		FileName:          stringPointer("evidence.pdf"),
		MimeType:          stringPointer("application/pdf"),
		FileSizeBytes:     &size,
		ReviewStatus:      ReviewStatusApproved,
		ReviewedBy:        &reviewerID,
		ReviewedAt:        &reviewedAt,
		CreatedAt:         now,
		UpdatedAt:         now,
	}

	resp := ToResponse(item)
	if resp.ReviewedAt == nil || *resp.ReviewedAt != reviewedAt.Format(timestampLayout) || resp.FileSizeBytes == nil || *resp.FileSizeBytes != size {
		t.Fatalf("ToResponse() = %#v", resp)
	}
	if ToResponse(nil).ID != uuid.Nil {
		t.Fatal("ToResponse(nil) should return zero response")
	}
	jsonReq := CreateJSONRequest{Name: "link", URL: "https://example.com"}
	if converted := jsonReq.ToCreateRequest(); converted.FileName == nil || *converted.FileName != "link" || converted.URL == nil || *converted.URL != jsonReq.URL {
		t.Fatalf("ToCreateRequest() = %#v", converted)
	}
	if !RelatedEntityTypeRisk.Valid() || RelatedEntityType("bad").Valid() || !EvidenceTypeDocument.Valid() || EvidenceType("bad").Valid() || !ReviewStatusPending.Valid() || ReviewStatus("bad").Valid() {
		t.Fatal("enum validation returned unexpected result")
	}
	if normalizePage(0) != defaultPage || normalizePage(2) != 2 || normalizePageSize(0) != defaultPageSize || normalizePageSize(200) != maxPageSize || totalPages(21, 20) != 2 {
		t.Fatal("pagination helpers returned unexpected result")
	}
	if !IsValidationError(ErrInvalid) || !IsValidationError(ErrFileOrURLRequired) || IsValidationError(ErrNotFound) {
		t.Fatal("IsValidationError returned unexpected result")
	}
}

func TestRelatedEntityLookups(t *testing.T) {
	orgID := uuid.New()
	entityID := uuid.New()
	calls := 0
	lookup := RelatedEntityLookupFunc(func(ctx context.Context, gotOrgID, gotID uuid.UUID) (string, error) {
		calls++
		if gotOrgID != orgID || gotID != entityID {
			t.Fatalf("lookup got org=%s id=%s, want org=%s id=%s", gotOrgID, gotID, orgID, entityID)
		}
		return "Entity", nil
	})
	lookups := RelatedEntityLookups{
		ProfileItems:      lookup,
		GovernanceItems:   lookup,
		Projects:          lookup,
		MapAssessments:    lookup,
		Risks:             lookup,
		RiskMeasurements:  lookup,
		ManagementActions: lookup,
	}

	for _, relatedType := range []RelatedEntityType{
		RelatedEntityTypeProfileItem,
		RelatedEntityTypeGovernanceItem,
		RelatedEntityTypeProject,
		RelatedEntityTypeMapAssessment,
		RelatedEntityTypeRisk,
		RelatedEntityTypeRiskMeasurement,
		RelatedEntityTypeManagementAction,
	} {
		if err := ValidateRelatedEntityExists(context.Background(), lookups, orgID, relatedType, entityID); err != nil {
			t.Fatalf("ValidateRelatedEntityExists(%q) error = %v", relatedType, err)
		}
	}
	if calls != 7 {
		t.Fatalf("lookup calls = %d, want 7", calls)
	}
	if name, err := ResolveRelatedEntityName(context.Background(), lookups, orgID, RelatedEntityTypeGovernanceItem, entityID); err != nil || name != "Entity" {
		t.Fatalf("governance name = %q, err = %v; want Entity", name, err)
	}
	if name, err := ResolveRelatedEntityName(context.Background(), lookups, orgID, RelatedEntityTypeReport, entityID); err != nil || name != "" {
		t.Fatalf("report name = %q, err = %v; want empty name", name, err)
	}
	errorLookups := RelatedEntityLookups{
		Risks: RelatedEntityLookupFunc(func(context.Context, uuid.UUID, uuid.UUID) (string, error) {
			return "", ErrNotFound
		}),
	}
	if name, err := ResolveRelatedEntityName(context.Background(), errorLookups, orgID, RelatedEntityTypeRisk, entityID); err != nil || name != "" {
		t.Fatalf("missing risk name = %q, err = %v; want empty name", name, err)
	}
	if err := ValidateRelatedEntityExists(context.Background(), lookups, orgID, RelatedEntityTypeReport, entityID); !errors.Is(err, ErrRelatedEntityTypeUnsupported) {
		t.Fatalf("report lookup error = %v, want ErrRelatedEntityTypeUnsupported", err)
	}
	if err := ValidateRelatedEntityExists(context.Background(), lookups, orgID, RelatedEntityType("bad"), entityID); !errors.Is(err, ErrUnknownRelatedEntity) {
		t.Fatalf("bad lookup error = %v, want ErrUnknownRelatedEntity", err)
	}
}

func TestRelatedNamesReuseOnlyWithinList(t *testing.T) {
	calls := 0
	svc := Service{lookups: RelatedEntityLookups{Projects: RelatedEntityLookupFunc(func(context.Context, uuid.UUID, uuid.UUID) (string, error) { calls++; return "Project", nil })}}
	id := uuid.New()
	for range 2 {
		items := []*Evidence{{RelatedEntityType: RelatedEntityTypeProject, RelatedEntityID: id}, nil, {RelatedEntityType: RelatedEntityTypeProject, RelatedEntityID: id}}
		svc.enrichRelatedEntityNames(context.Background(), uuid.New(), items)
		if items[2].RelatedEntityName == nil {
			t.Fatal("missing name")
		}
	}
	if calls != 2 {
		t.Fatalf("got %d lookups, want 2", calls)
	}
}
