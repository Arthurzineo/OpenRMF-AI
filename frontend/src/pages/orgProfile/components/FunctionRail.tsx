import {
  averageLevel,
  formatPercentValue,
  functions,
  toPercent,
  type GroupedProfileItems,
} from '../orgProfileModel';
import {
  overallTargetProgress,
  targetProgressByFunction,
} from '../orgProfileMetrics';

interface FunctionRailProps {
  groups: GroupedProfileItems;
}

export function FunctionRail({ groups }: FunctionRailProps) {
  const progressByFunction = targetProgressByFunction(groups);
  const overallProgress = overallTargetProgress(groups);

  return (
    <aside className="card org-profile-rail">
      <div className="org-profile-rail-head">
        <div className="label">Functions</div>
        <div className="org-profile-target-progress">
          <span>Overall to target</span>
          <strong>{formatPercentValue(overallProgress)}</strong>
        </div>
      </div>
      {functions.map(({ key, label, accent }) => {
        const average = averageLevel(groups[key], 'current_level');
        const percent = toPercent(average);
        const targetProgress = progressByFunction[key];

        return (
          <div className="org-profile-function" key={key}>
            <div className="org-profile-function-row">
              <span>{label}</span>
            </div>
            <div className="org-profile-function-bar">
              <div className="org-profile-function-bar-label">
                <span>Progress to target</span>
                <span className="mono" style={{ color: accent }}>
                  {formatPercentValue(targetProgress)}
                </span>
              </div>
              <div
                className="prg org-profile-function-progress"
                role="progressbar"
                aria-valuenow={targetProgress ?? 0}
                aria-valuemin={0}
                aria-valuemax={100}
                aria-label={`${label} progress to target`}
              >
                <div
                  className="f"
                  style={{
                    width: `${targetProgress ?? 0}%`,
                    background: accent,
                  }}
                />
              </div>
            </div>
            <div className="org-profile-function-bar">
              <div className="org-profile-function-bar-label org-profile-function-bar-label-secondary">
                <span>% to perfect (/5)</span>
                <span className="mono">{formatPercentValue(percent)}</span>
              </div>
              <div
                className="prg org-profile-bar-secondary"
                role="progressbar"
                aria-valuenow={percent}
                aria-valuemin={0}
                aria-valuemax={100}
                aria-label={`${label} percent to perfect`}
              >
                <div className="f" style={{ width: `${percent}%` }} />
              </div>
            </div>
          </div>
        );
      })}
    </aside>
  );
}
