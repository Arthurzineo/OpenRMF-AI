import type { RiskCategory } from './riskCategories';

export const RISK_STATUSES = [
  'new',
  'under_review',
  'measured',
  'treatment_planned',
  'in_treatment',
  'accepted',
  'mitigated',
  'monitoring',
  'closed',
] as const;

export const RISK_TREATMENT_DECISIONS = [
  'mitigate',
  'accept',
  'transfer',
  'avoid',
  'monitor',
] as const;

export type RiskStatus = (typeof RISK_STATUSES)[number];
export type TreatmentDecision = (typeof RISK_TREATMENT_DECISIONS)[number];
export type RiskFormCategory = RiskCategory;

export interface RiskFormState {
  title: string;
  description: string;
  project_id: string;
  category: RiskFormCategory;
  cause: string;
  consequence: string;
  impact: string;
  probability: string;
  owner_user_id: string;
  status: RiskStatus;
  treatment_decision: TreatmentDecision | '';
}

export const emptyRiskForm: RiskFormState = {
  title: '',
  description: '',
  project_id: '',
  category: 'privacy',
  cause: '',
  consequence: '',
  impact: '',
  probability: '',
  owner_user_id: '',
  status: 'new',
  treatment_decision: '',
};

export const riskStatusLabels: Record<RiskStatus, string> = {
  new: 'New',
  under_review: 'Under review',
  measured: 'Measured',
  treatment_planned: 'Treatment planned',
  in_treatment: 'In treatment',
  accepted: 'Accepted',
  mitigated: 'Mitigated',
  monitoring: 'Monitoring',
  closed: 'Closed',
};

export const treatmentDecisionLabels: Record<TreatmentDecision, string> = {
  mitigate: 'Mitigate',
  accept: 'Accept',
  transfer: 'Transfer',
  avoid: 'Avoid',
  monitor: 'Monitor',
};

function optionalString(value: string) {
  return value.trim() || null;
}

function optionalInt(value: string) {
  const trimmed = value.trim();
  return trimmed ? Number(trimmed) : null;
}

export function riskFormToPayload(form: RiskFormState) {
  return {
    project_id: optionalString(form.project_id),
    title: form.title.trim(),
    description: optionalString(form.description),
    source: 'manual',
    category: form.category,
    cause: optionalString(form.cause),
    consequence: optionalString(form.consequence),
    impact: optionalInt(form.impact),
    probability: optionalInt(form.probability),
    owner_user_id: optionalString(form.owner_user_id),
    status: form.status,
    treatment_decision: form.treatment_decision || null,
  };
}
