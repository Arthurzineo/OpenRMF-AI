package auth

import "testing"

func TestCanDoMatchesPermissionsMatrix(t *testing.T) {
	roles := []Role{
		RoleAdmin,
		RoleAIGovernanceManager,
		RoleRiskAnalyst,
		RoleProjectOwner,
		RoleAuditor,
	}
	actions := []Action{
		ActionProfileRead,
		ActionProfileEdit,
		ActionGovernanceRead,
		ActionGovernanceEdit,
		ActionProjectCreate,
		ActionProjectEditOwn,
		ActionProjectRead,
		ActionRiskCreate,
		ActionRiskEdit,
		ActionRiskRead,
		ActionMeasurementCreate,
		ActionManagementEdit,
		ActionManagementRead,
		ActionEvidenceUpload,
		ActionEvidenceReview,
		ActionEvidenceDelete,
		ActionEvidenceRead,
		ActionReportCreate,
		ActionReportExport,
		ActionReportRead,
		ActionReportGenerate,
		ActionAuditRead,
		ActionDashboardRead,
		ActionOrgMembersRead,
		ActionOrgMembersManage,
	}
	want := map[Role]map[Action]bool{
		RoleAdmin: {
			ActionProfileRead:       true,
			ActionProfileEdit:       true,
			ActionGovernanceRead:    true,
			ActionGovernanceEdit:    true,
			ActionProjectCreate:     true,
			ActionProjectEditOwn:    true,
			ActionProjectRead:       true,
			ActionRiskCreate:        true,
			ActionRiskEdit:          true,
			ActionRiskRead:          true,
			ActionMeasurementCreate: true,
			ActionManagementEdit:    true,
			ActionManagementRead:    true,
			ActionEvidenceUpload:    true,
			ActionEvidenceReview:    true,
			ActionEvidenceDelete:    true,
			ActionEvidenceRead:      true,
			ActionReportCreate:      true,
			ActionReportExport:      true,
			ActionReportRead:        true,
			ActionReportGenerate:    true,
			ActionAuditRead:         true,
			ActionDashboardRead:     true,
			ActionOrgMembersRead:    true,
			ActionOrgMembersManage:  true,
		},
		RoleAIGovernanceManager: {
			ActionProfileRead:       true,
			ActionProfileEdit:       true,
			ActionGovernanceRead:    true,
			ActionGovernanceEdit:    true,
			ActionProjectCreate:     true,
			ActionProjectEditOwn:    true,
			ActionProjectRead:       true,
			ActionRiskCreate:        true,
			ActionRiskEdit:          true,
			ActionRiskRead:          true,
			ActionMeasurementCreate: true,
			ActionManagementEdit:    true,
			ActionManagementRead:    true,
			ActionEvidenceUpload:    true,
			ActionEvidenceReview:    true,
			ActionEvidenceDelete:    true,
			ActionEvidenceRead:      true,
			ActionReportCreate:      true,
			ActionReportExport:      true,
			ActionReportRead:        true,
			ActionReportGenerate:    true,
			ActionAuditRead:         true,
			ActionDashboardRead:     true,
			ActionOrgMembersRead:    true,
		},
		RoleRiskAnalyst: {
			ActionProfileRead:       true,
			ActionGovernanceRead:    true,
			ActionProjectRead:       true,
			ActionRiskCreate:        true,
			ActionRiskEdit:          true,
			ActionRiskRead:          true,
			ActionMeasurementCreate: true,
			ActionManagementEdit:    true,
			ActionManagementRead:    true,
			ActionEvidenceUpload:    true,
			ActionEvidenceRead:      true,
			ActionReportExport:      true,
			ActionReportRead:        true,
			ActionReportGenerate:    true,
			ActionDashboardRead:     true,
		},
		RoleProjectOwner: {
			ActionProfileRead:    true,
			ActionGovernanceRead: true,
			ActionProjectEditOwn: true,
			ActionProjectRead:    true,
			ActionRiskRead:       true,
			ActionManagementRead: true,
			ActionEvidenceUpload: true,
			ActionEvidenceRead:   true,
			ActionReportExport:   true,
			ActionReportRead:     true,
			ActionDashboardRead:  true,
		},
		RoleAuditor: {
			ActionProfileRead:    true,
			ActionGovernanceRead: true,
			ActionProjectRead:    true,
			ActionRiskRead:       true,
			ActionManagementRead: true,
			ActionEvidenceRead:   true,
			ActionReportExport:   true,
			ActionReportRead:     true,
			ActionAuditRead:      true,
			ActionDashboardRead:  true,
		},
	}

	for _, role := range roles {
		for _, action := range actions {
			got := CanDo(role, action)
			if got != want[role][action] {
				t.Fatalf("CanDo(%q, %q) = %v, want %v", role, action, got, want[role][action])
			}
		}
	}
}

func TestEvidenceMutationCapabilitiesAreLeastPrivilege(t *testing.T) {
	for _, role := range []Role{RoleAdmin, RoleAIGovernanceManager, RoleRiskAnalyst, RoleProjectOwner, RoleAuditor} {
		wantReviewAndDelete := role == RoleAdmin || role == RoleAIGovernanceManager
		for _, action := range []Action{"evidence.review", "evidence.delete"} {
			if got := CanDo(role, action); got != wantReviewAndDelete {
				t.Errorf("CanDo(%q, %q) = %v, want %v", role, action, got, wantReviewAndDelete)
			}
		}
	}
	for _, role := range []Role{RoleRiskAnalyst, RoleProjectOwner} {
		if !CanDo(role, ActionEvidenceUpload) {
			t.Errorf("%s should retain evidence upload permission", role)
		}
	}
}

func TestAuditorCannotMutateProjectsRisksOrEvidence(t *testing.T) {
	blockedActions := []Action{
		ActionProjectCreate,
		ActionRiskEdit,
		ActionEvidenceUpload,
	}

	for _, action := range blockedActions {
		if CanDo(RoleAuditor, action) {
			t.Fatalf("CanDo(%q, %q) = true, want false", RoleAuditor, action)
		}
	}
}

func TestAdminCanDoEverythingInTable(t *testing.T) {
	actions := []Action{
		ActionProfileRead,
		ActionProfileEdit,
		ActionGovernanceRead,
		ActionGovernanceEdit,
		ActionProjectCreate,
		ActionProjectEditOwn,
		ActionProjectRead,
		ActionRiskCreate,
		ActionRiskEdit,
		ActionRiskRead,
		ActionMeasurementCreate,
		ActionManagementEdit,
		ActionManagementRead,
		ActionEvidenceUpload,
		ActionEvidenceReview,
		ActionEvidenceDelete,
		ActionEvidenceRead,
		ActionReportCreate,
		ActionReportExport,
		ActionReportRead,
		ActionReportGenerate,
		ActionAuditRead,
		ActionDashboardRead,
		ActionOrgMembersRead,
		ActionOrgMembersManage,
	}

	for _, action := range actions {
		if !CanDo(RoleAdmin, action) {
			t.Fatalf("CanDo(%q, %q) = false, want true", RoleAdmin, action)
		}
	}
}
