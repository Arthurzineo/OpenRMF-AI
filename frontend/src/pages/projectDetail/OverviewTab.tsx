import {
  aiTypeLabels,
  environmentLabels,
  formatDate,
  type Project,
  valueOrDash,
} from './projectDetailTypes';

export function OverviewTab({
  project,
  canRetire,
  retirementSaving,
  onApproveRetirement,
  onExecuteRetirement,
}: {
  project: Project;
  canRetire: boolean;
  retirementSaving: boolean;
  onApproveRetirement: () => void;
  onExecuteRetirement: () => void;
}) {
  const hasRetirementPlan = Boolean(
    project.retirement_communication_plan?.trim() &&
    project.retirement_rollback_plan?.trim() &&
    project.retirement_retention_plan?.trim(),
  );
  const canTransition =
    project.status === 'in_production' || project.status === 'suspended';
  const rows: Array<[string, string]> = [
    ['Organization ID', project.organization_id],
    ['Owner user ID', valueOrDash(project.owner_user_id)],
    ['Department', valueOrDash(project.department)],
    ['AI type', aiTypeLabels[project.ai_type]],
    ['Model name', valueOrDash(project.model_name)],
    ['Provider', valueOrDash(project.provider)],
    ['Purpose', valueOrDash(project.purpose)],
    ['Input data', valueOrDash(project.input_data)],
    ['Output data', valueOrDash(project.output_data)],
    ['Affected users', valueOrDash(project.affected_users)],
    ...(project.status === 'retired' ||
    project.retirement_communication_plan ||
    project.retirement_rollback_plan ||
    project.retirement_retention_plan
      ? ([
          [
            'Retirement communication',
            valueOrDash(project.retirement_communication_plan),
          ],
          [
            'Retirement rollback',
            valueOrDash(project.retirement_rollback_plan),
          ],
          [
            'Retirement retention',
            valueOrDash(project.retirement_retention_plan),
          ],
        ] as Array<[string, string]>)
      : []),
    [
      'Retirement approval',
      project.retirement_approved_at
        ? formatDate(project.retirement_approved_at)
        : 'Not approved',
    ],
    ['Approved by', valueOrDash(project.retirement_approved_by)],
    [
      'Retirement execution',
      project.retirement_executed_at
        ? formatDate(project.retirement_executed_at)
        : 'Not executed',
    ],
    ['Executed by', valueOrDash(project.retirement_executed_by)],
    [
      'Environment',
      project.environment ? environmentLabels[project.environment] : 'Not set',
    ],
    ['Created', formatDate(project.created_at)],
    ['Updated', formatDate(project.updated_at)],
  ];

  return (
    <section tabIndex={0} className="card project-detail-panel">
      <div className="project-detail-kv">
        {rows.map(([label, value]) => (
          <div className="project-detail-kv-row" key={label}>
            <span className="muted">{label}</span>
            <strong>{value}</strong>
          </div>
        ))}
      </div>
      {project.status === 'retired' && !project.retirement_executed_at ? (
        <p className="muted" role="status">
          Legacy retirement is unverified: no approval or execution attestation
          is recorded.
        </p>
      ) : null}
      {canRetire && canTransition ? (
        <div className="project-detail-retirement-actions">
          {!project.retirement_approved_at ? (
            <button
              className="btn acc"
              disabled={!hasRetirementPlan || retirementSaving}
              onClick={onApproveRetirement}
              type="button"
            >
              Approve retirement plan
            </button>
          ) : (
            <button
              className="btn acc"
              disabled={retirementSaving}
              onClick={onExecuteRetirement}
              type="button"
            >
              Confirm retirement execution
            </button>
          )}
          {!hasRetirementPlan ? (
            <p className="muted">
              Complete and save the retirement plan before approval.
            </p>
          ) : null}
        </div>
      ) : null}
    </section>
  );
}
