package builders

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/evidences"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/management"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/map_assessments"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/measurements"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizational_profile"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/projects"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/reports"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/risks"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/validate"
)

const reportPageSize = 500
const maxReportRows = 50000

var ErrIncompleteReport = reports.ErrIncompleteReport

// Reject drifting totals and duplicate rows rather than persisting a partial export.
// This detects pagination anomalies; it is not a transaction-wide snapshot.
func collectRows[T any](ctx context.Context, source string, fetch func(int) ([]*T, int, error), key func(*T) uuid.UUID) ([]*T, error) {
	var rows []*T
	seen := make(map[uuid.UUID]bool)
	expected := -1
	for page := 1; ; page++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		batch, total, err := fetch(page)
		if err != nil {
			return nil, err
		}
		if page == 1 {
			expected = total
		}
		if total < 0 || total > maxReportRows || total != expected || len(batch) != min(reportPageSize, total-len(rows)) {
			return nil, fmt.Errorf("%w: inconsistent or oversized %s", ErrIncompleteReport, source)
		}
		for _, row := range batch {
			if row == nil || seen[key(row)] {
				return nil, fmt.Errorf("%w: missing or duplicate %s", ErrIncompleteReport, source)
			}
			seen[key(row)] = true
		}
		rows = append(rows, batch...)
		if len(rows) == expected {
			return rows, nil
		}
	}
}

type ProfileSummaryService interface {
	Summary(ctx context.Context, orgID uuid.UUID) (organizational_profile.SummaryResult, error)
}

type ProfileGapService interface {
	ComputeGaps(ctx context.Context, orgID uuid.UUID, filters organizational_profile.GapFilters) ([]organizational_profile.GapItem, organizational_profile.GapCounts, error)
}

type ProfileItemRepository interface {
	ListGroupedByFunction(ctx context.Context, orgID uuid.UUID) (map[organizational_profile.Function][]*organizational_profile.ProfileItem, error)
}

type ProjectRepository interface {
	GetByID(ctx context.Context, orgID, id uuid.UUID) (*projects.AIProject, error)
}

type MapAssessmentRepository interface {
	GetActiveByProject(ctx context.Context, orgID, projectID uuid.UUID) (*map_assessments.MapAssessment, error)
}

type RiskRepository interface {
	List(ctx context.Context, orgID uuid.UUID, filters risks.ListFilters) ([]*risks.Risk, int, error)
}

type MeasurementRepository interface {
	LatestByRiskIDs(ctx context.Context, orgID uuid.UUID, riskIDs []uuid.UUID) (map[uuid.UUID]*measurements.Measurement, error)
}

type RiskRegisterSnapshotReader interface {
	Read(ctx context.Context, orgID uuid.UUID) ([]map[string]any, error)
}

type RiskTreatmentSnapshotReader interface {
	Read(ctx context.Context, orgID uuid.UUID, statuses []string) ([]map[string]any, error)
}

type AIProjectSnapshotReader interface {
	Read(ctx context.Context, orgID, projectID uuid.UUID) (map[string]any, error)
}

type PendingEvidenceSnapshotReader interface {
	Read(ctx context.Context, orgID uuid.UUID) ([]map[string]any, error)
}

type ManagementRepository interface {
	List(ctx context.Context, orgID uuid.UUID, filters management.ListFilters) ([]*management.ManagementAction, int, error)
}

type EvidenceRepository interface {
	ListByRelated(ctx context.Context, orgID uuid.UUID, entityType evidences.RelatedEntityType, entityID uuid.UUID) ([]*evidences.Evidence, error)
}

type OrganizationalMaturityBuilder struct {
	Profile ProfileSummaryService
}

func (b OrganizationalMaturityBuilder) Build(ctx context.Context, orgID uuid.UUID, filters map[string]any) (map[string]any, error) {
	summary, err := b.Profile.Summary(ctx, orgID)
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"type":     string(reports.ReportTypeOrganizationalMaturity),
		"maturity": summary,
	}, nil
}

type CurrentVsTargetBuilder struct {
	Profiles ProfileItemRepository
}

func (b CurrentVsTargetBuilder) Build(ctx context.Context, orgID uuid.UUID, filters map[string]any) (map[string]any, error) {
	grouped, err := b.Profiles.ListGroupedByFunction(ctx, orgID)
	if err != nil {
		return nil, err
	}

	byFunction := map[string][]map[string]any{}
	for _, function := range profileFunctions() {
		rows := []map[string]any{}
		for _, item := range grouped[function] {
			rows = append(rows, map[string]any{
				"id":            item.ID,
				"function":      string(item.Function),
				"title":         item.Title,
				"category":      item.Category,
				"code":          item.Code,
				"current_level": item.CurrentLevel,
				"target_level":  item.TargetLevel,
			})
		}
		byFunction[string(function)] = rows
	}

	return map[string]any{
		"type":         string(reports.ReportTypeCurrentVsTarget),
		"by_function":  byFunction,
		"total_items":  countProfileItems(grouped),
		"function_set": []string{"govern", "map", "measure", "manage"},
	}, nil
}

type GapAnalysisBuilder struct {
	Profile ProfileGapService
}

func (b GapAnalysisBuilder) Build(ctx context.Context, orgID uuid.UUID, filters map[string]any) (map[string]any, error) {
	gaps, counts, err := b.Profile.ComputeGaps(ctx, orgID, organizational_profile.GapFilters{})
	if err != nil {
		return nil, err
	}
	return map[string]any{
		"type":   string(reports.ReportTypeGapAnalysis),
		"gaps":   gaps,
		"counts": counts,
	}, nil
}

type AIProjectBuilder struct {
	Projects       ProjectRepository
	MapAssessments MapAssessmentRepository
	Risks          RiskRepository
	Management     ManagementRepository
	Evidences      EvidenceRepository
	Snapshot       AIProjectSnapshotReader
}

func (b AIProjectBuilder) Build(ctx context.Context, orgID uuid.UUID, filters map[string]any) (map[string]any, error) {
	projectID, err := requiredFilterUUID(filters, "project_id")
	if err != nil {
		return nil, err
	}
	if b.Snapshot != nil {
		return b.Snapshot.Read(ctx, orgID, projectID)
	}

	project, err := b.Projects.GetByID(ctx, orgID, projectID)
	if err != nil {
		if errors.Is(err, projects.ErrNotFound) {
			return nil, reports.ErrNotFound
		}
		return nil, err
	}

	assessment, err := b.MapAssessments.GetActiveByProject(ctx, orgID, projectID)
	if err != nil && !errors.Is(err, map_assessments.ErrNotFound) {
		return nil, err
	}
	if errors.Is(err, map_assessments.ErrNotFound) {
		assessment = nil
	}

	projectRisks, err := collectRows(ctx, "project risks", func(page int) ([]*risks.Risk, int, error) {
		return b.Risks.List(ctx, orgID, risks.ListFilters{ProjectID: &projectID, Page: page, PageSize: reportPageSize})
	}, func(row *risks.Risk) uuid.UUID { return row.ID })
	if err != nil {
		return nil, err
	}

	riskRows := []map[string]any{}
	evidenceRows := []map[string]any{}
	projectEvidence, err := b.Evidences.ListByRelated(ctx, orgID, evidences.RelatedEntityTypeProject, projectID)
	if err != nil {
		return nil, err
	}
	evidenceRows = append(evidenceRows, evidenceGroup("project", projectID, projectEvidence))
	if assessment != nil {
		items, err := b.Evidences.ListByRelated(ctx, orgID, evidences.RelatedEntityTypeMapAssessment, assessment.ID)
		if err != nil {
			return nil, err
		}
		evidenceRows = append(evidenceRows, evidenceGroup("map_assessment", assessment.ID, items))
	}

	for _, risk := range projectRisks {
		actions, err := collectRows(ctx, "risk actions", func(page int) ([]*management.ManagementAction, int, error) {
			return b.Management.List(ctx, orgID, management.ListFilters{RiskID: &risk.ID, Page: page, PageSize: reportPageSize})
		}, func(row *management.ManagementAction) uuid.UUID { return row.ID })
		if err != nil {
			return nil, err
		}
		riskEvidence, err := b.Evidences.ListByRelated(ctx, orgID, evidences.RelatedEntityTypeRisk, risk.ID)
		if err != nil {
			return nil, err
		}
		evidenceRows = append(evidenceRows, evidenceGroup("risk", risk.ID, riskEvidence))

		actionRows := make([]map[string]any, 0, len(actions))
		for _, action := range actions {
			actionRows = append(actionRows, managementActionMap(action))
			actionEvidence, err := b.Evidences.ListByRelated(ctx, orgID, evidences.RelatedEntityTypeManagementAction, action.ID)
			if err != nil {
				return nil, err
			}
			evidenceRows = append(evidenceRows, evidenceGroup("management_action", action.ID, actionEvidence))
		}
		row := riskMap(risk)
		row["management_actions"] = actionRows
		riskRows = append(riskRows, row)
	}

	return map[string]any{
		"type":           string(reports.ReportTypeAIProject),
		"project":        projectMap(project),
		"map_assessment": mapAssessmentMap(assessment),
		"risks":          riskRows,
		"evidences":      evidenceRows,
	}, nil
}

type RiskRegisterBuilder struct {
	Risks        RiskRepository
	Measurements MeasurementRepository
	Snapshot     RiskRegisterSnapshotReader
}

func (b RiskRegisterBuilder) Build(ctx context.Context, orgID uuid.UUID, filters map[string]any) (map[string]any, error) {
	if b.Snapshot != nil {
		rows, err := b.Snapshot.Read(ctx, orgID)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"type":  string(reports.ReportTypeRiskRegister),
			"risks": rows,
			"total": len(rows),
		}, nil
	}
	items, err := collectRows(ctx, "risk register", func(page int) ([]*risks.Risk, int, error) {
		return b.Risks.List(ctx, orgID, risks.ListFilters{Page: page, PageSize: reportPageSize})
	}, func(row *risks.Risk) uuid.UUID { return row.ID })
	if err != nil {
		return nil, err
	}

	rows := make([]map[string]any, 0, len(items))
	riskIDs := make([]uuid.UUID, 0, len(items))
	for _, risk := range items {
		riskIDs = append(riskIDs, risk.ID)
	}
	latest, err := b.Measurements.LatestByRiskIDs(ctx, orgID, riskIDs)
	if err != nil {
		return nil, err
	}
	for _, risk := range items {
		row := riskMap(risk)
		row["latest_measurement"] = measurementMap(latest[risk.ID])
		rows = append(rows, row)
	}
	return map[string]any{
		"type":  string(reports.ReportTypeRiskRegister),
		"risks": rows,
		"total": len(rows),
	}, nil
}

type RiskTreatmentPlanBuilder struct {
	Risks      RiskRepository
	Management ManagementRepository
	Snapshot   RiskTreatmentSnapshotReader
}

func (b RiskTreatmentPlanBuilder) Build(ctx context.Context, orgID uuid.UUID, filters map[string]any) (map[string]any, error) {
	if b.Snapshot != nil {
		statuses := postMeasuredStatuses()
		values := make([]string, len(statuses))
		for i, status := range statuses {
			values[i] = string(status)
		}
		rows, err := b.Snapshot.Read(ctx, orgID, values)
		if err != nil {
			return nil, err
		}
		return map[string]any{
			"type":  string(reports.ReportTypeRiskTreatmentPlan),
			"risks": rows,
			"total": len(rows),
		}, nil
	}
	rows := []map[string]any{}
	for _, status := range postMeasuredStatuses() {
		statusValue := string(status)
		items, err := collectRows(ctx, "treatment risks", func(page int) ([]*risks.Risk, int, error) {
			return b.Risks.List(ctx, orgID, risks.ListFilters{Status: &statusValue, Page: page, PageSize: reportPageSize})
		}, func(row *risks.Risk) uuid.UUID { return row.ID })
		if err != nil {
			return nil, err
		}
		for _, risk := range items {
			actions, err := collectRows(ctx, "treatment actions", func(page int) ([]*management.ManagementAction, int, error) {
				return b.Management.List(ctx, orgID, management.ListFilters{RiskID: &risk.ID, Page: page, PageSize: reportPageSize})
			}, func(row *management.ManagementAction) uuid.UUID { return row.ID })
			if err != nil {
				return nil, err
			}
			row := riskMap(risk)
			row["management_actions"] = managementActionMaps(actions)
			rows = append(rows, row)
		}
	}
	return map[string]any{
		"type":  string(reports.ReportTypeRiskTreatmentPlan),
		"risks": rows,
		"total": len(rows),
	}, nil
}

type PendingEvidenceBuilder struct {
	Profiles  ProfileItemRepository
	Evidences EvidenceRepository
	Snapshot  PendingEvidenceSnapshotReader
}

func (b PendingEvidenceBuilder) Build(ctx context.Context, orgID uuid.UUID, filters map[string]any) (map[string]any, error) {
	if b.Snapshot != nil {
		rows, err := b.Snapshot.Read(ctx, orgID)
		if err != nil {
			return nil, err
		}
		return map[string]any{"type": string(reports.ReportTypePendingEvidence), "items": rows, "total": len(rows)}, nil
	}
	grouped, err := b.Profiles.ListGroupedByFunction(ctx, orgID)
	if err != nil {
		return nil, err
	}

	rows := []map[string]any{}
	for _, function := range profileFunctions() {
		for _, item := range grouped[function] {
			if !item.EvidenceRequired {
				continue
			}
			items, err := b.Evidences.ListByRelated(ctx, orgID, evidences.RelatedEntityTypeProfileItem, item.ID)
			if err != nil {
				return nil, err
			}
			if hasApprovedEvidence(items) {
				continue
			}
			rows = append(rows, map[string]any{
				"profile_item": profileItemMap(item),
				"evidences":    evidenceMaps(items),
			})
		}
	}

	return map[string]any{
		"type":  string(reports.ReportTypePendingEvidence),
		"items": rows,
		"total": len(rows),
	}, nil
}

func requiredFilterUUID(filters map[string]any, key string) (uuid.UUID, error) {
	value, ok := filters[key]
	if !ok {
		return uuid.Nil, reports.NewValidationError(map[string][]string{key: []string{key + " is required"}})
	}
	switch typed := value.(type) {
	case string:
		if err := validate.UUID(typed); err != nil {
			return uuid.Nil, reports.NewValidationError(map[string][]string{key: []string{key + " must be a valid UUID"}})
		}
		parsed, _ := uuid.Parse(typed)
		return parsed, nil
	case uuid.UUID:
		if typed == uuid.Nil {
			return uuid.Nil, reports.NewValidationError(map[string][]string{key: []string{key + " must be a valid UUID"}})
		}
		return typed, nil
	default:
		return uuid.Nil, reports.NewValidationError(map[string][]string{key: []string{fmt.Sprintf("%s must be a valid UUID", key)}})
	}
}

func profileFunctions() []organizational_profile.Function {
	return []organizational_profile.Function{
		organizational_profile.FunctionGovern,
		organizational_profile.FunctionMap,
		organizational_profile.FunctionMeasure,
		organizational_profile.FunctionManage,
	}
}

func countProfileItems(grouped map[organizational_profile.Function][]*organizational_profile.ProfileItem) int {
	total := 0
	for _, items := range grouped {
		total += len(items)
	}
	return total
}

func postMeasuredStatuses() []risks.Status {
	return []risks.Status{
		risks.StatusTreatmentPlanned,
		risks.StatusInTreatment,
		risks.StatusAccepted,
		risks.StatusMitigated,
		risks.StatusMonitoring,
		risks.StatusClosed,
	}
}
