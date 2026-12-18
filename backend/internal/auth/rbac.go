package auth

type Role string
type Action string

const (
	RoleAdmin               = Role("admin")
	RoleAIGovernanceManager = Role("ai_governance_manager")
	RoleRiskAnalyst         = Role("risk_analyst")
	RoleProjectOwner        = Role("project_owner")
	RoleAuditor             = Role("auditor")
)

const (
	ActionProfileRead       Action = "profile.read"
	ActionProfileEdit       Action = "profile.edit"
	ActionGovernanceRead    Action = "governance.read"
	ActionGovernanceEdit    Action = "governance.edit"
	ActionProjectCreate     Action = "project.create"
	ActionProjectEditOwn    Action = "project.edit-own"
	ActionProjectRead       Action = "project.read"
	ActionRiskCreate        Action = "risk.create"
	ActionRiskEdit          Action = "risk.edit"
	ActionRiskRead          Action = "risk.read"
	ActionMeasurementCreate Action = "measurement.create"
	ActionManagementEdit    Action = "management.edit"
	ActionManagementRead    Action = "management.read"
	ActionEvidenceUpload    Action = "evidence.upload"
	ActionEvidenceReview    Action = "evidence.review"
	ActionEvidenceDelete    Action = "evidence.delete"
	ActionEvidenceRead      Action = "evidence.read"
	ActionReportCreate      Action = "report.create"
	ActionReportExport      Action = "report.export"
	ActionReportRead        Action = "report.read"
	ActionReportGenerate    Action = "report.generate"
	ActionAuditRead         Action = "audit.read"
	ActionDashboardRead     Action = "dashboard.read"
	ActionOrgMembersRead    Action = "organization_members.read"
	ActionOrgMembersManage  Action = "organization_members.manage"
)

var permissions = map[Role]map[Action]bool{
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

func CanDo(role Role, action Action) bool {
	rolePermissions, ok := permissions[role]
	if !ok {
		return false
	}
	return rolePermissions[action]
}
