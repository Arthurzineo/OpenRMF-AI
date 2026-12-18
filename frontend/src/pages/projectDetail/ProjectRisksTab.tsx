import { Link } from 'react-router-dom';

import {
  compactId,
  formatDate,
  riskSeverityBadgeClass,
  type Risk,
} from './projectDetailTypes';

interface ProjectRisksTabProps {
  canCreateRisk: boolean;
  risks: Risk[];
  onNewRisk: () => void;
}

export function ProjectRisksTab({
  canCreateRisk,
  risks,
  onNewRisk,
}: ProjectRisksTabProps) {
  if (risks.length === 0) {
    return (
      <section className="card project-detail-empty">
        <p className="label">Risks</p>
        <h2 className="h2">No risks linked to this project.</h2>
        {canCreateRisk ? (
          <button className="btn acc" type="button" onClick={onNewRisk}>
            New risk
          </button>
        ) : null}
      </section>
    );
  }

  return (
    <section className="card project-detail-table-card">
      <div className="project-detail-table-head">
        <div>
          <p className="label">Risks</p>
          <h2 className="h2">Project risks</h2>
        </div>
        {canCreateRisk ? (
          <button className="btn acc" type="button" onClick={onNewRisk}>
            New risk
          </button>
        ) : null}
      </div>
      <table className="tbl">
        <thead>
          <tr>
            <th>ID</th>
            <th>Title</th>
            <th>Source</th>
            <th>Category</th>
            <th>Severity</th>
            <th>Status</th>
            <th>Updated</th>
          </tr>
        </thead>
        <tbody>
          {risks.map((risk) => (
            <tr key={risk.id}>
              <td className="mono dim">{compactId(risk.id)}</td>
              <td>
                <div className="projects-title-cell">
                  <strong>
                    <Link to={`/risks/${risk.id}`}>{risk.title}</Link>
                  </strong>
                  {risk.description ? (
                    <span className="muted">{risk.description}</span>
                  ) : null}
                </div>
              </td>
              <td>
                <span className="bdg map">{risk.source}</span>
              </td>
              <td>{risk.category}</td>
              <td>
                {risk.severity_label ? (
                  <span className={`bdg ${riskSeverityBadgeClass(risk)}`}>
                    {risk.severity_label}
                  </span>
                ) : (
                  <span className="muted">Not measured</span>
                )}
              </td>
              <td>{risk.status}</td>
              <td className="mono dim">{formatDate(risk.updated_at)}</td>
            </tr>
          ))}
        </tbody>
      </table>
    </section>
  );
}
