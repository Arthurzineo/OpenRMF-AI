import { ApiError } from '../../lib/apiClient';
import type { RiskCategory } from '../../lib/riskCategories';

export const MAP_STATUSES = [
  'draft',
  'in_progress',
  'completed',
  'under_review',
  'approved',
] as const;
export const TABS = ['Overview', 'Map', 'Risks', 'Actions'] as const;
export const AI_TYPES = [
  'llm_chatbot',
  'rag',
  'classical_ml',
  'computer_vision',
  'recommendation_system',
  'autonomous_agent',
  'third_party_ai',
  'security_ai',
  'other',
] as const;
export const PROJECT_STATUSES = [
  'draft',
  'under_assessment',
  'approved',
  'in_production',
  'suspended',
  'retired',
] as const;
export const CRITICALITIES = ['low', 'medium', 'high', 'critical'] as const;
export const ENVIRONMENTS = [
  'ideation',
  'development',
  'homologation',
  'production',
  'suspended',
  'retired',
] as const;

export type AIType = (typeof AI_TYPES)[number];
export type ProjectStatus = (typeof PROJECT_STATUSES)[number];
export type Criticality = (typeof CRITICALITIES)[number];
export type Environment = (typeof ENVIRONMENTS)[number];
export type MapStatus = (typeof MAP_STATUSES)[number];
export type ProjectDetailTab = (typeof TABS)[number];

export interface Project {
  id: string;
  organization_id: string;
  name: string;
  description: string | null;
  owner_user_id: string | null;
  department: string | null;
  ai_type: AIType;
  model_name: string | null;
  provider: string | null;
  purpose: string | null;
  input_data: string | null;
  output_data: string | null;
  affected_users: string | null;
  environment: Environment | null;
  status: ProjectStatus;
  criticality: Criticality | null;
  retirement_communication_plan?: string | null;
  retirement_rollback_plan?: string | null;
  retirement_retention_plan?: string | null;
  retirement_approved_by?: string | null;
  retirement_approved_at?: string | null;
  retirement_executed_by?: string | null;
  retirement_executed_at?: string | null;
  created_at: string;
  updated_at: string;
}

export interface MapAssessment {
  id: string;
  organization_id: string;
  project_id: string;
  purpose: string | null;
  context_of_use: string | null;
  expected_benefits: string | null;
  non_ai_alternatives: string | null;
  direct_users: string | null;
  indirectly_affected_users: string | null;
  internal_stakeholders: string | null;
  external_stakeholders: string | null;
  input_data_description: string | null;
  output_data_description: string | null;
  personal_data: boolean;
  sensitive_data: boolean;
  external_dependencies: string | null;
  vendors: string | null;
  integrations: string | null;
  known_limitations: string | null;
  misuse_scenarios: string | null;
  potential_impacts: string | null;
  human_oversight: string | null;
  documentation_status: string | null;
  status: MapStatus;
  created_at: string;
  updated_at: string;
}

export interface Risk {
  id: string;
  project_id: string | null;
  map_assessment_id: string | null;
  title: string;
  description: string | null;
  source: string;
  category: string;
  cause: string | null;
  consequence: string | null;
  impact: number | null;
  probability: number | null;
  severity?: number | null;
  severity_label?: string;
  owner_user_id: string | null;
  status: string;
  treatment_decision: string | null;
  created_at: string;
  updated_at: string;
}

export interface ManagementAction {
  id: string;
  risk_id: string | null;
  title: string;
  description: string | null;
  treatment_decision: string | null;
  owner_user_id: string | null;
  due_date: string | null;
  priority: string | null;
  status: string;
  expected_evidence: string | null;
  residual_risk_notes: string | null;
  created_at: string;
  updated_at: string;
}

export type MapFormState = Omit<
  MapAssessment,
  'id' | 'organization_id' | 'project_id' | 'created_at' | 'updated_at'
>;

export interface GenerateRiskForm {
  title: string;
  description: string;
  category: RiskCategory;
  cause: string;
  consequence: string;
}

export interface ProjectFormState {
  name: string;
  description: string;
  owner_user_id: string;
  department: string;
  ai_type: AIType;
  model_name: string;
  provider: string;
  purpose: string;
  input_data: string;
  output_data: string;
  affected_users: string;
  environment: Environment | '';
  status: ProjectStatus;
  criticality: Criticality | '';
  retirement_communication_plan: string;
  retirement_rollback_plan: string;
  retirement_retention_plan: string;
}

export const emptyMapForm: MapFormState = {
  purpose: '',
  context_of_use: '',
  expected_benefits: '',
  non_ai_alternatives: '',
  direct_users: '',
  indirectly_affected_users: '',
  internal_stakeholders: '',
  external_stakeholders: '',
  input_data_description: '',
  output_data_description: '',
  personal_data: false,
  sensitive_data: false,
  external_dependencies: '',
  vendors: '',
  integrations: '',
  known_limitations: '',
  misuse_scenarios: '',
  potential_impacts: '',
  human_oversight: '',
  documentation_status: '',
  status: 'draft',
};

export const emptyGenerateRiskForm: GenerateRiskForm = {
  title: '',
  description: '',
  category: 'privacy',
  cause: '',
  consequence: '',
};

export const emptyProjectForm: ProjectFormState = {
  name: '',
  description: '',
  owner_user_id: '',
  department: '',
  ai_type: 'llm_chatbot',
  model_name: '',
  provider: '',
  purpose: '',
  input_data: '',
  output_data: '',
  affected_users: '',
  environment: '',
  status: 'draft',
  criticality: '',
  retirement_communication_plan: '',
  retirement_rollback_plan: '',
  retirement_retention_plan: '',
};

export const aiTypeLabels: Record<AIType, string> = {
  llm_chatbot: 'LLM chatbot',
  rag: 'RAG',
  classical_ml: 'Classical ML',
  computer_vision: 'Computer vision',
  recommendation_system: 'Recommendation',
  autonomous_agent: 'Autonomous agent',
  third_party_ai: 'Third-party AI',
  security_ai: 'Security AI',
  other: 'Other',
};

export const projectStatusLabels: Record<ProjectStatus, string> = {
  draft: 'Draft',
  under_assessment: 'Under assessment',
  approved: 'Approved',
  in_production: 'In production',
  suspended: 'Suspended',
  retired: 'Retired',
};

export const criticalityLabels: Record<Criticality, string> = {
  low: 'Low',
  medium: 'Medium',
  high: 'High',
  critical: 'Critical',
};

export const environmentLabels: Record<Environment, string> = {
  ideation: 'Ideation',
  development: 'Development',
  homologation: 'Homologation',
  production: 'Production',
  suspended: 'Suspended',
  retired: 'Retired',
};

export const mapStatusLabels: Record<MapStatus, string> = {
  draft: 'Draft',
  in_progress: 'In progress',
  completed: 'Completed',
  under_review: 'Under review',
  approved: 'Approved',
};

export const statusBadgeClass: Record<ProjectStatus | MapStatus, string> = {
  draft: 'med',
  under_assessment: 'high',
  approved: 'gov',
  in_production: 'low',
  suspended: 'crit',
  retired: '',
  in_progress: 'high',
  completed: 'low',
  under_review: 'map',
};

export const criticalityBadgeClass: Record<Criticality, string> = {
  low: 'low',
  medium: 'med',
  high: 'high',
  critical: 'crit',
};

export const mapTextFields: Array<{
  name: keyof Pick<
    MapFormState,
    | 'purpose'
    | 'context_of_use'
    | 'expected_benefits'
    | 'non_ai_alternatives'
    | 'direct_users'
    | 'indirectly_affected_users'
    | 'internal_stakeholders'
    | 'external_stakeholders'
    | 'input_data_description'
    | 'output_data_description'
    | 'external_dependencies'
    | 'vendors'
    | 'integrations'
    | 'known_limitations'
    | 'misuse_scenarios'
    | 'potential_impacts'
    | 'human_oversight'
    | 'documentation_status'
  >;
  label: string;
  rows?: number;
}> = [
  { name: 'purpose', label: 'Purpose' },
  { name: 'context_of_use', label: 'Context of use' },
  { name: 'expected_benefits', label: 'Expected benefits (not yet proven)' },
  { name: 'non_ai_alternatives', label: 'Non-AI alternatives considered' },
  { name: 'direct_users', label: 'Direct users' },
  { name: 'indirectly_affected_users', label: 'Indirectly affected users' },
  { name: 'internal_stakeholders', label: 'Internal stakeholders' },
  { name: 'external_stakeholders', label: 'External stakeholders' },
  { name: 'input_data_description', label: 'Input data description' },
  { name: 'output_data_description', label: 'Output data description' },
  { name: 'external_dependencies', label: 'External dependencies' },
  { name: 'vendors', label: 'Vendors' },
  { name: 'integrations', label: 'Integrations' },
  { name: 'known_limitations', label: 'Known limitations' },
  { name: 'misuse_scenarios', label: 'Misuse scenarios' },
  { name: 'potential_impacts', label: 'Potential impacts' },
  { name: 'human_oversight', label: 'Human oversight' },
  { name: 'documentation_status', label: 'Documentation status' },
];

export function toApiError(error: unknown) {
  if (error instanceof ApiError) {
    return error;
  }

  return new ApiError({
    code: 'PROJECT_DETAIL_UNAVAILABLE',
    message:
      error instanceof Error ? error.message : 'Could not load the project.',
    status: 0,
  });
}

export function isNotFound(error: unknown) {
  return error instanceof ApiError && error.status === 404;
}

export function valueOrDash(value: string | null | undefined) {
  return value?.trim() || 'Not set';
}

export function compactId(value: string | null | undefined) {
  if (!value) {
    return 'Unassigned';
  }

  return value.length > 8 ? value.slice(0, 8) : value;
}

export function formatDate(value: string | null | undefined) {
  if (!value) {
    return 'Not set';
  }

  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return value;
  }

  return new Intl.DateTimeFormat('en', { dateStyle: 'medium' }).format(date);
}

export function mapToForm(map: MapAssessment): MapFormState {
  return {
    purpose: map.purpose ?? '',
    context_of_use: map.context_of_use ?? '',
    expected_benefits: map.expected_benefits ?? '',
    non_ai_alternatives: map.non_ai_alternatives ?? '',
    direct_users: map.direct_users ?? '',
    indirectly_affected_users: map.indirectly_affected_users ?? '',
    internal_stakeholders: map.internal_stakeholders ?? '',
    external_stakeholders: map.external_stakeholders ?? '',
    input_data_description: map.input_data_description ?? '',
    output_data_description: map.output_data_description ?? '',
    personal_data: map.personal_data,
    sensitive_data: map.sensitive_data,
    external_dependencies: map.external_dependencies ?? '',
    vendors: map.vendors ?? '',
    integrations: map.integrations ?? '',
    known_limitations: map.known_limitations ?? '',
    misuse_scenarios: map.misuse_scenarios ?? '',
    potential_impacts: map.potential_impacts ?? '',
    human_oversight: map.human_oversight ?? '',
    documentation_status: map.documentation_status ?? '',
    status: map.status,
  };
}

export function optionalText(value: string | null) {
  const trimmed = value?.trim() ?? '';
  return trimmed || null;
}

export function projectToForm(project: Project): ProjectFormState {
  return {
    name: project.name ?? '',
    description: project.description ?? '',
    owner_user_id: project.owner_user_id ?? '',
    department: project.department ?? '',
    ai_type: project.ai_type,
    model_name: project.model_name ?? '',
    provider: project.provider ?? '',
    purpose: project.purpose ?? '',
    input_data: project.input_data ?? '',
    output_data: project.output_data ?? '',
    affected_users: project.affected_users ?? '',
    environment: project.environment ?? '',
    status: project.status,
    criticality: project.criticality ?? '',
    retirement_communication_plan: project.retirement_communication_plan ?? '',
    retirement_rollback_plan: project.retirement_rollback_plan ?? '',
    retirement_retention_plan: project.retirement_retention_plan ?? '',
  };
}

export function projectFormToPayload(form: ProjectFormState) {
  return {
    name: form.name.trim(),
    description: optionalText(form.description),
    owner_user_id: optionalText(form.owner_user_id),
    department: optionalText(form.department),
    ai_type: form.ai_type,
    model_name: optionalText(form.model_name),
    provider: optionalText(form.provider),
    purpose: optionalText(form.purpose),
    input_data: optionalText(form.input_data),
    output_data: optionalText(form.output_data),
    affected_users: optionalText(form.affected_users),
    environment: form.environment || null,
    status: form.status,
    criticality: form.criticality || null,
    retirement_communication_plan: optionalText(
      form.retirement_communication_plan,
    ),
    retirement_rollback_plan: optionalText(form.retirement_rollback_plan),
    retirement_retention_plan: optionalText(form.retirement_retention_plan),
  };
}

export function mapFormToPayload(form: MapFormState) {
  return {
    purpose: optionalText(form.purpose),
    context_of_use: optionalText(form.context_of_use),
    expected_benefits: optionalText(form.expected_benefits),
    non_ai_alternatives: optionalText(form.non_ai_alternatives),
    direct_users: optionalText(form.direct_users),
    indirectly_affected_users: optionalText(form.indirectly_affected_users),
    internal_stakeholders: optionalText(form.internal_stakeholders),
    external_stakeholders: optionalText(form.external_stakeholders),
    input_data_description: optionalText(form.input_data_description),
    output_data_description: optionalText(form.output_data_description),
    personal_data: form.personal_data,
    sensitive_data: form.sensitive_data,
    external_dependencies: optionalText(form.external_dependencies),
    vendors: optionalText(form.vendors),
    integrations: optionalText(form.integrations),
    known_limitations: optionalText(form.known_limitations),
    misuse_scenarios: optionalText(form.misuse_scenarios),
    potential_impacts: optionalText(form.potential_impacts),
    human_oversight: optionalText(form.human_oversight),
    documentation_status: optionalText(form.documentation_status),
    status: form.status,
  };
}

export function riskSeverityBadgeClass(risk: Risk) {
  const severity = risk.severity ?? 0;
  if (severity >= 17 || risk.severity_label === 'Critical') {
    return 'crit';
  }
  if (severity >= 10 || risk.severity_label === 'High') {
    return 'high';
  }
  if (severity >= 5 || risk.severity_label === 'Medium') {
    return 'med';
  }
  return 'low';
}
