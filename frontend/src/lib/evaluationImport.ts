const dimensions = ['bias', 'robustness', 'privacy', 'security', 'performance'];
const fields = [
  'schema',
  'source',
  'run',
  'version',
  'dimension',
  'metric',
  'result',
];

interface Observation {
  schema: 'openrmf.observation.v1';
  source: string;
  run: string;
  version: string;
  dimension: string;
  metric: string;
  result: number;
}

// The export supplies an observation, not an acceptance target, a project
// identifier, a URL to fetch, or an instruction to take an action.
export function parseObservation(text: string): Observation {
  const invalid = new Error(
    'Expected one openrmf.observation.v1 JSON record (maximum 8 KiB).',
  );
  if (new TextEncoder().encode(text).length > 8192) throw invalid;
  let value: unknown;
  try {
    value = JSON.parse(text);
  } catch {
    throw invalid;
  }
  if (
    !value ||
    typeof value !== 'object' ||
    Array.isArray(value) ||
    Object.keys(value).some((k) => !fields.includes(k))
  )
    throw invalid;
  const row = value as Record<string, unknown>;
  function field(name: string, limit: number) {
    const item = row[name];
    if (
      typeof item !== 'string' ||
      !item.trim() ||
      new TextEncoder().encode(item).length > limit ||
      Array.from(item).some((c) => c.charCodeAt(0) < 32)
    )
      throw invalid;
    return item.trim();
  }
  const dimension = field('dimension', 32);
  if (
    row.schema !== 'openrmf.observation.v1' ||
    !dimensions.includes(dimension) ||
    typeof row.result !== 'number' ||
    !Number.isFinite(row.result)
  )
    throw invalid;
  return {
    schema: row.schema,
    source: field('source', 100),
    run: field('run', 100),
    version: field('version', 120),
    dimension,
    metric: field('metric', 240),
    result: row.result,
  };
}
