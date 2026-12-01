import { describe, expect, it } from 'vitest';
import { decodeHash, encodeHash } from './state';

const defaults = { seed: 'terra', landPct: 29, cratonCount: 4, axialTilt: 23.5 };

describe('URL hash state', () => {
  it('stores only what differs from the defaults', () => {
    expect(encodeHash({ ...defaults }, defaults)).toBe('');
    expect(encodeHash({ ...defaults, landPct: 40 }, defaults)).toBe('landPct=40');
  });

  it('round-trips seeds with awkward characters', () => {
    const p = { ...defaults, seed: 'héllo wörld & co=1', axialTilt: 31.5 };
    expect(decodeHash('#' + encodeHash(p, defaults), defaults)).toEqual(p);
  });

  it('ignores unknown keys and keeps number types', () => {
    const p = decodeHash('#landPct=55&bogus=1&cratonCount=abc', defaults);
    expect(p).toEqual({ ...defaults, landPct: 55 });
    expect(typeof p.landPct).toBe('number');
  });
});
