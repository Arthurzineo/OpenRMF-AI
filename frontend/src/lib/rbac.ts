import { Fragment, createElement, type ReactNode } from 'react';

import { useOrganization } from '../context/OrganizationContext';

export const RoleAdmin = 'admin';
export const RoleAIGovernanceManager = 'ai_governance_manager';
export const RoleRiskAnalyst = 'risk_analyst';
export const RoleProjectOwner = 'project_owner';
export const RoleAuditor = 'auditor';

export const ROLES = [
  RoleAdmin,
  RoleAIGovernanceManager,
  RoleRiskAnalyst,
  RoleProjectOwner,
  RoleAuditor,
] as const;

export type Role = (typeof ROLES)[number];

export const ActionProfileRead = 'profile.read';
export const ActionProfileEdit = 'profile.edit';
export const ActionGovernanceRead = 'governance.read';
export const ActionGovernanceEdit = 'governance.edit';
export const ActionProjectCreate = 'project.create';
export const ActionProjectEditOwn = 'project.edit-own';
export const ActionProjectRead = 'project.read';
export const ActionRiskCreate = 'risk.create';
export const ActionRiskEdit = 'risk.edit';
export const ActionRiskRead = 'risk.read';
export const ActionMeasurementCreate = 'measurement.create';
export const ActionManagementEdit = 'management.edit';
export const ActionManagementRead = 'management.read';
export const ActionEvidenceUpload = 'evidence.upload';
export const ActionEvidenceReview = 'evidence.review';
export const ActionEvidenceDelete = 'evidence.delete';
export const ActionEvidenceRead = 'evidence.read';
export const ActionReportCreate = 'report.create';
export const ActionReportExport = 'report.export';
export const ActionReportRead = 'report.read';
export const ActionReportGenerate = 'report.generate';
export const ActionAuditRead = 'audit.read';
export const ActionDashboardRead = 'dashboard.read';

export const ACTIONS = [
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
] as const;

export type Action = (typeof ACTIONS)[number];

export const ROLE_PERMISSIONS: Record<Role, readonly Action[]> = {
  [RoleAdmin]: [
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
  ],
  [RoleAIGovernanceManager]: [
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
  ],
  [RoleRiskAnalyst]: [
    ActionProfileRead,
    ActionGovernanceRead,
    ActionProjectRead,
    ActionRiskCreate,
    ActionRiskEdit,
    ActionRiskRead,
    ActionMeasurementCreate,
    ActionManagementEdit,
    ActionManagementRead,
    ActionEvidenceUpload,
    ActionEvidenceRead,
    ActionReportExport,
    ActionReportRead,
    ActionReportGenerate,
    ActionDashboardRead,
  ],
  [RoleProjectOwner]: [
    ActionProfileRead,
    ActionGovernanceRead,
    ActionProjectEditOwn,
    ActionProjectRead,
    ActionRiskRead,
    ActionManagementRead,
    ActionEvidenceUpload,
    ActionEvidenceRead,
    ActionReportExport,
    ActionReportRead,
    ActionDashboardRead,
  ],
  [RoleAuditor]: [
    ActionProfileRead,
    ActionGovernanceRead,
    ActionProjectRead,
    ActionRiskRead,
    ActionManagementRead,
    ActionEvidenceRead,
    ActionReportExport,
    ActionReportRead,
    ActionAuditRead,
    ActionDashboardRead,
  ],
};

function isRole(role: string | null | undefined): role is Role {
  return ROLES.some((knownRole) => knownRole === role);
}

export function can(role: Role, action: Action): boolean {
  return ROLE_PERMISSIONS[role].includes(action);
}

export function useCan(action: Action): boolean {
  const { activeOrg } = useOrganization();

  if (!isRole(activeOrg?.role)) {
    return false;
  }

  return can(activeOrg.role, action);
}

interface CanProps {
  action: Action;
  children: ReactNode;
  fallback?: ReactNode;
}

export function Can({
  action,
  children,
  fallback = null,
}: CanProps): ReactNode {
  return useCan(action) ? createElement(Fragment, null, children) : fallback;
}
