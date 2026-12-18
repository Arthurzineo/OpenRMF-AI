import { describe, expect, it } from 'vitest';

import {
  ACTIONS,
  ActionAuditRead,
  ActionEvidenceDelete,
  ActionEvidenceReview,
  ActionEvidenceUpload,
  ActionGovernanceEdit,
  ActionMeasurementCreate,
  ActionProjectCreate,
  ActionProjectEditOwn,
  ActionReportCreate,
  ActionRiskEdit,
  RoleAIGovernanceManager,
  RoleAdmin,
  RoleAuditor,
  RoleProjectOwner,
  RoleRiskAnalyst,
  can,
} from './rbac';

describe('rbac', () => {
  it('allows admin to perform every mirrored backend action', () => {
    for (const action of ACTIONS) {
      expect(can(RoleAdmin, action), action).toBe(true);
    }
  });

  it('denies auditors project creation and other write actions', () => {
    expect(can(RoleAuditor, ActionProjectCreate)).toBe(false);
    expect(can(RoleAuditor, ActionRiskEdit)).toBe(false);
    expect(can(RoleAuditor, ActionEvidenceUpload)).toBe(false);
  });

  it('allows auditors to read audit logs', () => {
    expect(can(RoleAuditor, ActionAuditRead)).toBe(true);
  });

  it('allows uploaders to attach evidence but reserves review and deletion for governance', () => {
    for (const role of [RoleRiskAnalyst, RoleProjectOwner] as const) {
      expect(can(role, ActionEvidenceUpload)).toBe(true);
      expect(can(role, ActionEvidenceReview)).toBe(false);
      expect(can(role, ActionEvidenceDelete)).toBe(false);
    }
    for (const role of [RoleAdmin, RoleAIGovernanceManager] as const) {
      expect(can(role, ActionEvidenceReview)).toBe(true);
      expect(can(role, ActionEvidenceDelete)).toBe(true);
    }
  });

  it('keeps one representative permission case aligned for each role', () => {
    expect(can(RoleAdmin, ActionGovernanceEdit)).toBe(true);
    expect(can(RoleAIGovernanceManager, ActionReportCreate)).toBe(true);
    expect(can(RoleRiskAnalyst, ActionMeasurementCreate)).toBe(true);
    expect(can(RoleProjectOwner, ActionProjectEditOwn)).toBe(true);
    expect(can(RoleAuditor, ActionAuditRead)).toBe(true);
  });
});
