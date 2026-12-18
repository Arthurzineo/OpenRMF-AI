import { useCallback, useEffect, useState } from 'react';
import { Link } from 'react-router-dom';

import { ErrorPanel } from '../../components/feedback/ErrorPanel';
import { SkeletonTable } from '../../components/feedback/Skeleton';
import { apiClient, type ApiError } from '../../lib/apiClient';
import { ProfileTabs } from './ProfileTabs';
import {
  formatFunction,
  functions,
  gapClass,
  type GapItem,
  type GapLabel,
} from './orgProfileModel';

export function OrgProfileGapView() {
  const [items, setItems] = useState<GapItem[]>([]);
  const [counts, setCounts] = useState<Record<GapLabel, number>>({
    none: 0,
    low: 0,
    medium: 0,
    high: 0,
  });
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<ApiError | Error | null>(null);

  const fetchGaps = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const response = await apiClient.withMeta.get<GapItem[]>('/profile/gaps');
      setItems(response?.data ?? []);
      const meta = response?.meta as
        | { counts?: Record<GapLabel, number> }
        | undefined;
      setCounts(meta?.counts ?? { none: 0, low: 0, medium: 0, high: 0 });
    } catch (incomingError) {
      setError(incomingError as ApiError | Error);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    const timeoutId = window.setTimeout(() => {
      void fetchGaps();
    }, 0);

    return () => window.clearTimeout(timeoutId);
  }, [fetchGaps]);

  return (
    <section className="org-profile-page">
      <ProfileTabs
        subtitle="Review target minus current maturity by NIST function."
        title="Gap Analysis"
      />
      {loading ? <SkeletonTable rows={6} /> : null}
      {!loading && error ? (
        <ErrorPanel error={error} onRetry={fetchGaps} />
      ) : null}
      {!loading && !error && items.length === 0 ? (
        <section className="card org-profile-empty">
          <p className="label">No gaps</p>
          <h2 className="h2">No current-to-target gaps are available.</h2>
        </section>
      ) : null}
      {!loading && !error && items.length > 0 ? (
        <div tabIndex={0} className="card org-profile-table-card">
          <div className="org-profile-table-summary">
            <span className="mono dim">
              {items.length} GAPS · {counts.high} HIGH · {counts.medium} MEDIUM
              · {counts.low} LOW
            </span>
          </div>
          <table className="tbl">
            <thead>
              <tr>
                <th>Fn</th>
                <th>Subcategory</th>
                <th>Current</th>
                <th>Target</th>
                <th>Gap</th>
                <th>Label</th>
                <th>Action</th>
              </tr>
            </thead>
            <tbody>
              {items.map((item) => (
                <tr key={item.id}>
                  <td>
                    <span
                      className={`bdg ${functions.find(({ key }) => key === item.function)?.badge ?? ''}`}
                    >
                      {formatFunction(item.function)}
                    </span>
                  </td>
                  <td>{item.title}</td>
                  <td className="mono">{item.current_level}</td>
                  <td className="mono">{item.target_level}</td>
                  <td>
                    <strong>{item.gap > 0 ? `+${item.gap}` : item.gap}</strong>
                  </td>
                  <td>
                    <span className={`bdg ${gapClass(item.gap_label)}`}>
                      {item.gap_label}
                    </span>
                  </td>
                  <td>
                    {item.gap > 0 ? (
                      <Link
                        aria-label={`Plan roadmap item for ${item.title}`}
                        className="btn sm gh"
                        to={`/profile/roadmap?item=${item.id}`}
                      >
                        Plan
                      </Link>
                    ) : null}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      ) : null}
    </section>
  );
}
