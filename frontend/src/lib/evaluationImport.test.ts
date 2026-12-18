import { describe, it, expect } from 'vitest';
import { parseObservation } from './evaluationImport';
const sample = {
  schema: 'openrmf.observation.v1',
  source: 'Validation job',
  run: 'run-12',
  version: 'v4',
  dimension: 'robustness',
  metric: 'Accuracy (%)',
  result: 0,
};
describe('imported observation', () => {
  it('keeps zero and the source identifier', () =>
    expect(parseObservation(JSON.stringify(sample))).toEqual(sample));
  it.each([
    { kind: 'approve' },
    { exception: true },
    { target: 1 },
    { project_id: 'other' },
    { version: '' },
    { dimension: 'other' },
    { run: '\n' },
    { source: 'a'.repeat(101) },
    { metric: 'x\ny' },
    { result: '1' },
    { result: null },
  ])('rejects non-observational or invalid fields: %o', (change) => {
    expect(() =>
      parseObservation(JSON.stringify({ ...sample, ...change })),
    ).toThrow();
  });
  it('rejects invalid formats, oversize input, and overflow', () => {
    for (const s of [
      '',
      'null',
      '[]',
      '{',
      ' '.repeat(8193),
      JSON.stringify(sample).replace('"result":0', '"result":1e999'),
    ])
      expect(() => parseObservation(s)).toThrow();
  });
});
