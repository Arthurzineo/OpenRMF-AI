import { describe, expect, it } from 'vitest';

import { formatOwnerName } from './owners';

describe('formatOwnerName', () => {
  it('returns a stable label when the owner is no longer an organization member', () => {
    const namesById = new Map([
      ['11111111-1111-1111-1111-111111111111', 'Ana Owner'],
    ]);

    expect(
      formatOwnerName('22222222-2222-2222-2222-222222222222', namesById),
    ).toBe('Former member');
  });
});
