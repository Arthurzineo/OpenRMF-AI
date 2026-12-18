package builders

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/evidences"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/management"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/map_assessments"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/measurements"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizational_profile"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/projects"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/reports"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/risks"
)

func TestOrganizationalMaturityBuilder(t *testing.T) {
	orgID := uuid.New()
	profile := &fakeProfile{
		summary: organizational_profile.SummaryResult{CurrentScore: 2.5, TargetScore: 4, ProgressPercentage: 62.5},
	}

	content, err := (OrganizationalMaturityBuilder{Profile: profile}).Build(context.Background(), orgID, nil)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if content["type"] != string(reports.ReportTypeOrganizationalMaturity) {
		t.Fatalf("type = %#v", content["type"])
	}
	maturity := content["maturity"].(organizational_profile.SummaryResult)
	if maturity.CurrentScore != 2.5 || profile.summaryOrgID != orgID {
		t.Fatalf("maturity = %#v, org = %s", maturity, profile.summaryOrgID)
	}
}

func TestCurrentVsTargetBuilder(t *testing.T) {
	orgID := uuid.New()
	current, target := 2, 4
	profiles := &fakeProfile{grouped: profileGroups([]*organizational_profile.ProfileItem{{
		ID: orgID, OrganizationID: orgID, Function: organizational_profile.FunctionGovern, Title: "Policy", CurrentLevel: &current, TargetLevel: &target,
	}})}

	content, err := (CurrentVsTargetBuilder{Profiles: profiles}).Build(context.Background(), orgID, nil)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	byFunction := content["by_function"].(map[string][]map[string]any)
	if len(byFunction["govern"]) != 1 || byFunction["govern"][0]["current_level"] != &current || byFunction["govern"][0]["target_level"] != &target {
		t.Fatalf("by_function = %#v", byFunction)
	}
}

func TestGapAnalysisBuilder(t *testing.T) {
	orgID := uuid.New()
	profile := &fakeProfile{
		gaps:   []organizational_profile.GapItem{{ID: uuid.New(), Function: "map", Title: "Inventory", CurrentLevel: 1, TargetLevel: 3, Gap: 2, GapLabel: "medium"}},
		counts: organizational_profile.GapCounts{Medium: 1},
	}

	content, err := (GapAnalysisBuilder{Profile: profile}).Build(context.Background(), orgID, nil)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if len(content["gaps"].([]organizational_profile.GapItem)) != 1 || content["counts"].(organizational_profile.GapCounts).Medium != 1 {
		t.Fatalf("content = %#v", content)
	}
}

func TestAIProjectBuilder(t *testing.T) {
	orgID := uuid.New()
	projectID := uuid.New()
	riskID := uuid.New()
	actionID := uuid.New()
	assessmentID := uuid.New()
	now := time.Now().UTC()
	benefit, alternative := "Faster triage (hypothesis)", "Manual triage"
	project := &projects.AIProject{ID: projectID, OrganizationID: orgID, Name: "Assistant", AIType: projects.AITypeLLMChatbot, Status: projects.StatusApproved, CreatedAt: now, UpdatedAt: now}
	assessment := &map_assessments.MapAssessment{ID: assessmentID, OrganizationID: orgID, ProjectID: projectID, ExpectedBenefits: &benefit, NonAIAlternatives: &alternative, Status: map_assessments.StatusApproved}
	risk := &risks.Risk{ID: riskID, OrganizationID: orgID, ProjectID: &projectID, Title: "Leakage", Source: risks.SourceManual, Category: risks.CategoryPrivacy, Status: risks.StatusMeasured}
	action := &management.ManagementAction{ID: actionID, OrganizationID: orgID, RiskID: &riskID, Title: "Mask data", Status: management.StatusPlanDefined}
	fakes := &fakeDeps{
		project: project, assessment: assessment,
		risks: []*risks.Risk{risk},
		evidences: map[relatedKey][]*evidences.Evidence{
			{entityType: evidences.RelatedEntityTypeProject, entityID: projectID}: {{ID: uuid.New(), OrganizationID: orgID, RelatedEntityType: evidences.RelatedEntityTypeProject, RelatedEntityID: projectID, EvidenceType: evidences.EvidenceTypeDocument, ReviewStatus: evidences.ReviewStatusApproved}},
		},
	}
	managementFake := &fakeManagement{actions: map[uuid.UUID][]*management.ManagementAction{riskID: {action}}}

	content, err := (AIProjectBuilder{Projects: fakes, MapAssessments: fakes, Risks: fakes, Management: managementFake, Evidences: fakes}).Build(context.Background(), orgID, map[string]any{"project_id": projectID.String()})
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	if content["project"].(map[string]any)["id"] != projectID || len(content["risks"].([]map[string]any)) != 1 || len(content["evidences"].([]map[string]any)) == 0 {
		t.Fatalf("content = %#v", content)
	}
	mapContent := content["map_assessment"].(map[string]any)
	if got, ok := mapContent["expected_benefits"].(*string); !ok || *got != benefit {
		t.Fatalf("Map benefits omitted from report: %#v", mapContent)
	}
	if got, ok := mapContent["non_ai_alternatives"].(*string); !ok || *got != alternative {
		t.Fatalf("Map context omitted from report: %#v", mapContent)
	}
	if _, err := (AIProjectBuilder{}).Build(context.Background(), orgID, map[string]any{}); err == nil {
		t.Fatal("Build() without project_id error = nil")
	}
}

func TestProjectMapIncludesRetirementPlan(t *testing.T) {
	communication, rollback, retention := "Notify users", "Restore service", "Keep records"
	approvedBy, executedBy := uuid.New(), uuid.New()
	approvedAt, executedAt := time.Now().UTC(), time.Now().UTC().Add(time.Hour)
	project := &projects.AIProject{
		Status:                      projects.StatusRetired,
		RetirementCommunicationPlan: &communication,
		RetirementRollbackPlan:      &rollback,
		RetirementRetentionPlan:     &retention,
		RetirementApprovedBy:        &approvedBy,
		RetirementApprovedAt:        &approvedAt,
		RetirementExecutedBy:        &executedBy,
		RetirementExecutedAt:        &executedAt,
	}
	got := projectMap(project)
	for field, want := range map[string]string{
		"retirement_communication_plan": communication,
		"retirement_rollback_plan":      rollback,
		"retirement_retention_plan":     retention,
	} {
		value, ok := got[field].(*string)
		if !ok || *value != want {
			t.Fatalf("projectMap()[%q] = %#v, want %q", field, got[field], want)
		}
	}
	if got["retirement_approved_at"] != &approvedAt || got["retirement_executed_at"] != &executedAt {
		t.Fatalf("retirement decision omitted from report: %#v", got)
	}
}

func TestRiskRegisterBuilder(t *testing.T) {
	orgID := uuid.New()
	riskID := uuid.New()
	otherRiskID := uuid.New()
	score := 12
	fakes := &fakeDeps{
		risks: []*risks.Risk{{ID: riskID, OrganizationID: orgID, Title: "Bias", Source: risks.SourceManual, Category: risks.CategoryBias, Status: risks.StatusMeasured}, {ID: otherRiskID, OrganizationID: orgID, Title: "Privacy"}},
		measurements: map[uuid.UUID][]*measurements.Measurement{
			riskID: {{ID: uuid.New(), OrganizationID: orgID, RiskID: riskID, ResidualScore: &score}},
		},
	}

	content, err := (RiskRegisterBuilder{Risks: fakes, Measurements: fakes}).Build(context.Background(), orgID, nil)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	row := content["risks"].([]map[string]any)[0]
	if row["latest_measurement"].(map[string]any)["residual_score"] != &score {
		t.Fatalf("row = %#v", row)
	}
	if got := content["risks"].([]map[string]any)[1]["latest_measurement"].(map[string]any); got != nil {
		t.Fatalf("unmeasured risk latest_measurement = %#v, want nil", got)
	}
	if fakes.measurementBatchCalls != 1 || fakes.measurementSingleCalls != 0 {
		t.Fatalf("measurement calls batch=%d single=%d, want one batch and no N+1", fakes.measurementBatchCalls, fakes.measurementSingleCalls)
	}
}

func TestRiskRegisterRejectsIncompleteSource(t *testing.T) {
	orgID := uuid.New()
	riskID := uuid.New()
	fakes := &fakeDeps{risks: []*risks.Risk{{ID: riskID, OrganizationID: orgID, Title: "Bias"}}, reportedRiskTotal: reportPageSize + 1}
	content, err := (RiskRegisterBuilder{Risks: fakes, Measurements: fakes}).Build(context.Background(), orgID, nil)
	if !errors.Is(err, ErrIncompleteReport) || content != nil {
		t.Fatalf("Build() = %#v, %v; want no partial report and ErrIncompleteReport", content, err)
	}
}

func TestRiskTreatmentPlanBuilder(t *testing.T) {
	orgID := uuid.New()
	riskID := uuid.New()
	fakes := &fakeDeps{
		risks: []*risks.Risk{{ID: riskID, OrganizationID: orgID, Title: "Vendor", Source: risks.SourceManual, Category: risks.CategoryVendorDependency, Status: risks.StatusTreatmentPlanned}},
	}
	managementFake := &fakeManagement{
		actions: map[uuid.UUID][]*management.ManagementAction{
			riskID: {{ID: uuid.New(), OrganizationID: orgID, RiskID: &riskID, Title: "Contract addendum", Status: management.StatusPlanDefined}},
		},
	}

	content, err := (RiskTreatmentPlanBuilder{Risks: fakes, Management: managementFake}).Build(context.Background(), orgID, nil)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	row := content["risks"].([]map[string]any)[0]
	if len(row["management_actions"].([]map[string]any)) != 1 {
		t.Fatalf("row = %#v", row)
	}
}

func TestPendingEvidenceBuilder(t *testing.T) {
	orgID := uuid.New()
	missingID := uuid.New()
	approvedID := uuid.New()
	profiles := &fakeProfile{grouped: profileGroups([]*organizational_profile.ProfileItem{
		{ID: missingID, OrganizationID: orgID, Function: organizational_profile.FunctionMeasure, Title: "Eval records", EvidenceRequired: true},
		{ID: approvedID, OrganizationID: orgID, Function: organizational_profile.FunctionMeasure, Title: "Policy", EvidenceRequired: true},
	})}
	fakes := &fakeDeps{evidences: map[relatedKey][]*evidences.Evidence{
		{entityType: evidences.RelatedEntityTypeProfileItem, entityID: missingID}:  {{ID: uuid.New(), OrganizationID: orgID, RelatedEntityType: evidences.RelatedEntityTypeProfileItem, RelatedEntityID: missingID, EvidenceType: evidences.EvidenceTypeDocument, ReviewStatus: evidences.ReviewStatusRejected}},
		{entityType: evidences.RelatedEntityTypeProfileItem, entityID: approvedID}: {{ID: uuid.New(), OrganizationID: orgID, RelatedEntityType: evidences.RelatedEntityTypeProfileItem, RelatedEntityID: approvedID, EvidenceType: evidences.EvidenceTypeDocument, ReviewStatus: evidences.ReviewStatusApproved}},
	}}

	content, err := (PendingEvidenceBuilder{Profiles: profiles, Evidences: fakes}).Build(context.Background(), orgID, nil)
	if err != nil {
		t.Fatalf("Build() error = %v", err)
	}
	items := content["items"].([]map[string]any)
	if len(items) != 1 || items[0]["profile_item"].(map[string]any)["id"] != missingID {
		t.Fatalf("items = %#v", items)
	}
}

type fakeProfile struct {
	summary      organizational_profile.SummaryResult
	summaryOrgID uuid.UUID
	gaps         []organizational_profile.GapItem
	counts       organizational_profile.GapCounts
	grouped      map[organizational_profile.Function][]*organizational_profile.ProfileItem
}

func (f *fakeProfile) Summary(ctx context.Context, orgID uuid.UUID) (organizational_profile.SummaryResult, error) {
	f.summaryOrgID = orgID
	return f.summary, nil
}

func (f *fakeProfile) ComputeGaps(ctx context.Context, orgID uuid.UUID, filters organizational_profile.GapFilters) ([]organizational_profile.GapItem, organizational_profile.GapCounts, error) {
	return f.gaps, f.counts, nil
}

func (f *fakeProfile) ListGroupedByFunction(ctx context.Context, orgID uuid.UUID) (map[organizational_profile.Function][]*organizational_profile.ProfileItem, error) {
	return f.grouped, nil
}

type relatedKey struct {
	entityType evidences.RelatedEntityType
	entityID   uuid.UUID
}

type fakeDeps struct {
	project                *projects.AIProject
	assessment             *map_assessments.MapAssessment
	risks                  []*risks.Risk
	reportedRiskTotal      int
	measurements           map[uuid.UUID][]*measurements.Measurement
	measurementBatchCalls  int
	measurementSingleCalls int
	evidences              map[relatedKey][]*evidences.Evidence
}

func (f *fakeDeps) GetByID(ctx context.Context, orgID, id uuid.UUID) (*projects.AIProject, error) {
	if f.project == nil || f.project.ID != id || f.project.OrganizationID != orgID {
		return nil, projects.ErrNotFound
	}
	return f.project, nil
}

func (f *fakeDeps) GetActiveByProject(ctx context.Context, orgID, projectID uuid.UUID) (*map_assessments.MapAssessment, error) {
	if f.assessment == nil || f.assessment.ProjectID != projectID || f.assessment.OrganizationID != orgID {
		return nil, map_assessments.ErrNotFound
	}
	return f.assessment, nil
}

func (f *fakeDeps) List(ctx context.Context, orgID uuid.UUID, filters risks.ListFilters) ([]*risks.Risk, int, error) {
	rows := []*risks.Risk{}
	for _, item := range f.risks {
		if item.OrganizationID != orgID {
			continue
		}
		if filters.ProjectID != nil && (item.ProjectID == nil || *item.ProjectID != *filters.ProjectID) {
			continue
		}
		if filters.Status != nil && string(item.Status) != *filters.Status {
			continue
		}
		rows = append(rows, item)
	}
	if f.reportedRiskTotal > 0 {
		return rows, f.reportedRiskTotal, nil
	}
	return rows, len(rows), nil
}

func (f *fakeDeps) ListByRisk(ctx context.Context, orgID, riskID uuid.UUID, filters measurements.ListFilters) ([]*measurements.Measurement, int, error) {
	f.measurementSingleCalls++
	rows := f.measurements[riskID]
	return rows, len(rows), nil
}

func (f *fakeDeps) LatestByRiskIDs(ctx context.Context, orgID uuid.UUID, riskIDs []uuid.UUID) (map[uuid.UUID]*measurements.Measurement, error) {
	f.measurementBatchCalls++
	result := make(map[uuid.UUID]*measurements.Measurement)
	for _, riskID := range riskIDs {
		for _, item := range f.measurements[riskID] {
			if item.OrganizationID == orgID {
				result[riskID] = item
				break
			}
		}
	}
	return result, nil
}

type fakeManagement struct {
	actions map[uuid.UUID][]*management.ManagementAction
}

func (f *fakeManagement) List(ctx context.Context, orgID uuid.UUID, filters management.ListFilters) ([]*management.ManagementAction, int, error) {
	if filters.RiskID == nil {
		return nil, 0, nil
	}
	rows := f.actions[*filters.RiskID]
	return rows, len(rows), nil
}

func (f *fakeDeps) ListByRelated(ctx context.Context, orgID uuid.UUID, entityType evidences.RelatedEntityType, entityID uuid.UUID) ([]*evidences.Evidence, error) {
	return f.evidences[relatedKey{entityType: entityType, entityID: entityID}], nil
}

func profileGroups(items []*organizational_profile.ProfileItem) map[organizational_profile.Function][]*organizational_profile.ProfileItem {
	grouped := map[organizational_profile.Function][]*organizational_profile.ProfileItem{}
	for _, function := range profileFunctions() {
		grouped[function] = []*organizational_profile.ProfileItem{}
	}
	for _, item := range items {
		grouped[item.Function] = append(grouped[item.Function], item)
	}
	return grouped
}
