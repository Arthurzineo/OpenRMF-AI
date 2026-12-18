import { SkeletonTable } from '../../components/feedback/Skeleton';

import {
  compactId,
  type ManagementAction,
  type Risk,
  valueOrDash,
} from './projectDetailTypes';

export function ProjectActionsTab({
  actions,
  actionsLoading,
  risks,
}: {
  actions: ManagementAction[];
  actionsLoading: boolean;
  risks: Risk[];
}) {
  if (actionsLoading) {
    return <SkeletonTable rows={3} />;
  }

  if (risks.length === 0) {
    return (
      <section className="card project-detail-empty">
        <p className="label">Actions</p>
        <h2 className="h2">
          No project risks available to resolve actions from.
        </h2>
        <p className="muted">
          The backend exposes risk-scoped management actions, so this tab lists
          actions by project risks.
        </p>
      </section>
    );
  }

  if (actions.length === 0) {
    return (
      <section className="card project-detail-empty">
        <p className="label">Actions</p>
        <h2 className="h2">
          No management actions linked to this project risks.
        </h2>
      </section>
    );
  }

  return (
    <section className="card project-detail-table-card">
      <table className="tbl">
        <thead>
          <tr>
            <th>ID</th>
            <th>Action</th>
            <th>Risk</th>
            <th>Priority</th>
            <th>Status</th>
            <th>Due</th>
          </tr>
        </thead>
        <tbody>
          {actions.map((action) => (
            <tr key={action.id}>
              <td className="mono dim">{compactId(action.id)}</td>
              <td>
                <div className="projects-title-cell">
                  <strong>{action.title}</strong>
                  {action.description ? (
                    <span className="muted">{action.description}</span>
                  ) : null}
                </div>
              </td>
              <td className="mono">{compactId(action.risk_id)}</td>
              <td>{valueOrDash(action.priority)}</td>
              <td>{action.status}</td>
              <td>{action.due_date || 'Not set'}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
}
