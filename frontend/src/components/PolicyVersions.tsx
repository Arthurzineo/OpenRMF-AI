import { useState } from 'react';
import { apiClient } from '../lib/apiClient';

interface Version {
  revision: number;
  recorded_at: string;
  operation: string;
  document: Record<string, unknown>;
}
export function PolicyVersions({ id }: { id: string }) {
  const [versions, setVersions] = useState<Version[]>([]);
  const [error, setError] = useState(false);
  async function load() {
    setError(false);
    try {
      setVersions(
        (await apiClient.get<Version[]>(
          '/governance/items/' + id + '/versions',
        )) ?? [],
      );
    } catch {
      setError(true);
    }
  }
  return (
    <details
      onToggle={(e) => {
        if (e.currentTarget.open) void load();
      }}
    >
      <summary>Policy history · latest 50 revisions</summary>
      {error && <p role="alert">Could not load policy revisions.</p>}
      {versions.map((v) => (
        <details key={v.revision}>
          <summary>
            #{v.revision} · {v.operation} ·{' '}
            {new Date(v.recorded_at).toLocaleString()}
          </summary>
          <pre style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>
            {JSON.stringify(v.document, null, 2)}
          </pre>
        </details>
      ))}
    </details>
  );
}
