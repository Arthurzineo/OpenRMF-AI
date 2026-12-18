package builders

import (
	"github.com/google/uuid"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/evidences"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/management"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/map_assessments"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/measurements"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/organizational_profile"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/projects"
	"github.com/openrmf-ai/openrmf-ai-backend/internal/risks"
)

func projectMap(item *projects.AIProject) map[string]any {
	if item == nil {
		return nil
	}
	return map[string]any{
		"id":                            item.ID,
		"organization_id":               item.OrganizationID,
		"name":                          item.Name,
		"description":                   item.Description,
		"owner_user_id":                 item.OwnerUserID,
		"department":                    item.Department,
		"ai_type":                       string(item.AIType),
		"model_name":                    item.ModelName,
		"provider":                      item.Provider,
		"purpose":                       item.Purpose,
		"input_data":                    item.InputData,
		"output_data":                   item.OutputData,
		"affected_users":                item.AffectedUsers,
		"environment":                   stringPointer(item.Environment),
		"status":                        string(item.Status),
		"criticality":                   stringPointer(item.Criticality),
		"retirement_communication_plan": item.RetirementCommunicationPlan,
		"retirement_rollback_plan":      item.RetirementRollbackPlan,
		"retirement_retention_plan":     item.RetirementRetentionPlan,
		"retirement_approved_by":        item.RetirementApprovedBy,
		"retirement_approved_at":        item.RetirementApprovedAt,
		"retirement_executed_by":        item.RetirementExecutedBy,
		"retirement_executed_at":        item.RetirementExecutedAt,
		"created_at":                    item.CreatedAt,
		"updated_at":                    item.UpdatedAt,
	}
}

func mapAssessmentMap(item *map_assessments.MapAssessment) map[string]any {
	if item == nil {
		return nil
	}
	return map[string]any{
		"id":                        item.ID,
		"organization_id":           item.OrganizationID,
		"project_id":                item.ProjectID,
		"purpose":                   item.Purpose,
		"context_of_use":            item.ContextOfUse,
		"expected_benefits":         item.ExpectedBenefits,
		"non_ai_alternatives":       item.NonAIAlternatives,
		"direct_users":              item.DirectUsers,
		"indirectly_affected_users": item.IndirectlyAffectedUsers,
		"internal_stakeholders":     item.InternalStakeholders,
		"external_stakeholders":     item.ExternalStakeholders,
		"input_data_description":    item.InputDataDescription,
		"output_data_description":   item.OutputDataDescription,
		"personal_data":             item.PersonalData,
		"sensitive_data":            item.SensitiveData,
		"external_dependencies":     item.ExternalDependencies,
		"vendors":                   item.Vendors,
		"integrations":              item.Integrations,
		"known_limitations":         item.KnownLimitations,
		"misuse_scenarios":          item.MisuseScenarios,
		"potential_impacts":         item.PotentialImpacts,
		"human_oversight":           item.HumanOversight,
		"documentation_status":      item.DocumentationStatus,
		"status":                    string(item.Status),
		"created_at":                item.CreatedAt,
		"updated_at":                item.UpdatedAt,
	}
}

func riskMap(item *risks.Risk) map[string]any {
	if item == nil {
		return nil
	}
	var severityLabel *string
	if item.Severity != nil {
		label := item.Severity.Label()
		severityLabel = &label
	}
	return map[string]any{
		"id":                 item.ID,
		"organization_id":    item.OrganizationID,
		"project_id":         item.ProjectID,
		"map_assessment_id":  item.MapAssessmentID,
		"title":              item.Title,
		"description":        item.Description,
		"source":             string(item.Source),
		"category":           string(item.Category),
		"cause":              item.Cause,
		"consequence":        item.Consequence,
		"impact":             item.Impact,
		"probability":        item.Probability,
		"severity":           item.Severity,
		"severity_label":     severityLabel,
		"owner_user_id":      item.OwnerUserID,
		"status":             string(item.Status),
		"treatment_decision": stringPointer(item.TreatmentDecision),
		"created_at":         item.CreatedAt,
		"updated_at":         item.UpdatedAt,
	}
}

func measurementMap(item *measurements.Measurement) map[string]any {
	if item == nil {
		return nil
	}
	return map[string]any{
		"id":                   item.ID,
		"organization_id":      item.OrganizationID,
		"risk_id":              item.RiskID,
		"inherent_impact":      item.InherentImpact,
		"inherent_probability": item.InherentProbability,
		"inherent_score":       item.InherentScore,
		"residual_impact":      item.ResidualImpact,
		"residual_probability": item.ResidualProbability,
		"residual_score":       item.ResidualScore,
		"confidence_level":     stringPointer(item.ConfidenceLevel),
		"detectability":        stringPointer(item.Detectability),
		"existing_controls":    item.ExistingControls,
		"notes":                item.Notes,
		"measured_by":          item.MeasuredBy,
		"created_at":           item.CreatedAt,
		"updated_at":           item.UpdatedAt,
	}
}

func managementActionMaps(items []*management.ManagementAction) []map[string]any {
	rows := make([]map[string]any, 0, len(items))
	for _, item := range items {
		rows = append(rows, managementActionMap(item))
	}
	return rows
}

func managementActionMap(item *management.ManagementAction) map[string]any {
	if item == nil {
		return nil
	}
	return map[string]any{
		"id":                  item.ID,
		"organization_id":     item.OrganizationID,
		"risk_id":             item.RiskID,
		"profile_item_id":     item.ProfileItemID,
		"title":               item.Title,
		"description":         item.Description,
		"treatment_decision":  stringPointer(item.TreatmentDecision),
		"owner_user_id":       item.OwnerUserID,
		"due_date":            item.DueDate,
		"priority":            stringPointer(item.Priority),
		"status":              string(item.Status),
		"expected_evidence":   item.ExpectedEvidence,
		"residual_risk_notes": item.ResidualRiskNotes,
		"created_at":          item.CreatedAt,
		"updated_at":          item.UpdatedAt,
	}
}

func profileItemMap(item *organizational_profile.ProfileItem) map[string]any {
	if item == nil {
		return nil
	}
	return map[string]any{
		"id":                item.ID,
		"organization_id":   item.OrganizationID,
		"function":          string(item.Function),
		"category":          item.Category,
		"code":              item.Code,
		"title":             item.Title,
		"description":       item.Description,
		"current_level":     item.CurrentLevel,
		"target_level":      item.TargetLevel,
		"priority":          stringPointer(item.Priority),
		"plan_notes":        item.PlanNotes,
		"owner_user_id":     item.OwnerUserID,
		"due_date":          item.DueDate,
		"status":            stringPointer(item.Status),
		"evidence_required": item.EvidenceRequired,
		"created_at":        item.CreatedAt,
		"updated_at":        item.UpdatedAt,
	}
}

func evidenceGroup(entityType string, entityID uuid.UUID, items []*evidences.Evidence) map[string]any {
	return map[string]any{
		"related_entity_type": entityType,
		"related_entity_id":   entityID,
		"items":               evidenceMaps(items),
	}
}

func evidenceMaps(items []*evidences.Evidence) []map[string]any {
	rows := make([]map[string]any, 0, len(items))
	for _, item := range items {
		rows = append(rows, evidenceMap(item))
	}
	return rows
}

func evidenceMap(item *evidences.Evidence) map[string]any {
	if item == nil {
		return nil
	}
	return map[string]any{
		"id":                  item.ID,
		"organization_id":     item.OrganizationID,
		"related_entity_type": string(item.RelatedEntityType),
		"related_entity_id":   item.RelatedEntityID,
		"evidence_type":       string(item.EvidenceType),
		"file_path":           item.FilePath,
		"file_name":           item.FileName,
		"mime_type":           item.MimeType,
		"file_size_bytes":     item.FileSizeBytes,
		"url":                 item.URL,
		"description":         item.Description,
		"review_status":       string(item.ReviewStatus),
		"uploaded_by":         item.UploadedBy,
		"reviewed_by":         item.ReviewedBy,
		"reviewed_at":         item.ReviewedAt,
		"created_at":          item.CreatedAt,
		"updated_at":          item.UpdatedAt,
	}
}

func hasApprovedEvidence(items []*evidences.Evidence) bool {
	for _, item := range items {
		if item != nil && item.ReviewStatus == evidences.ReviewStatusApproved {
			return true
		}
	}
	return false
}

func stringPointer[T ~string](value *T) *string {
	if value == nil {
		return nil
	}
	stringValue := string(*value)
	return &stringValue
}
