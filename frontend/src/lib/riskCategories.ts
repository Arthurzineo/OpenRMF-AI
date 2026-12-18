export const RISK_CATEGORIES = [
  'privacy',
  'security',
  'bias',
  'robustness',
  'hallucination',
  'transparency',
  'human_oversight',
  'vendor_dependency',
  'misuse',
  'data_quality',
  'monitoring_failure',
  'compliance',
  'reputation',
  'operational',
  'other',
] as const;

export type RiskCategory = (typeof RISK_CATEGORIES)[number];

export const riskCategoryLabels: Record<RiskCategory, string> = {
  privacy: 'Privacy',
  security: 'Security',
  bias: 'Bias',
  robustness: 'Robustness',
  hallucination: 'Hallucination',
  transparency: 'Transparency',
  human_oversight: 'Human oversight',
  vendor_dependency: 'Vendor dependency',
  misuse: 'Misuse',
  data_quality: 'Data quality',
  monitoring_failure: 'Monitoring failure',
  compliance: 'Compliance',
  reputation: 'Reputation',
  operational: 'Operational',
  other: 'Other',
};
