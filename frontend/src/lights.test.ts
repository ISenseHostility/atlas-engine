import { describe, expect, it } from 'vitest';
import { glow, speckle, townRadius } from './lights';

describe('lamplight from the people', () => {
  it('leaves empty and thinly peopled land dark', () => {
    expect(glow(0, 50, 0)).toBe(0);
    expect(glow(-1, 50, 0)).toBe(0);
    expect(glow(5, 50, 0)).toBe(0);
    expect(glow(10, 0, 0)).toBe(0);
  });

  it('lights a share of the spots, a share that grows with the crowd', () => {
    // Where people are few, a spot is lit only when the dice say so.
    expect(glow(15, 50, 0.01)).toBeGreaterThan(0.3);
    expect(glow(15, 50, 0.9)).toBeLessThan(0.01);
    // The most crowded land has a lamp on about one spot in five, and only a haze between them.
    expect(glow(50, 50, 0.1)).toBeGreaterThan(0.8);
    expect(glow(50, 50, 0.5)).toBeLessThan(0.1);
    expect(glow(500, 50, 0.5)).toBe(glow(50, 50, 0.5));
    let lit = 0;
    for (let k = 0; k < 1000; k++) lit += glow(50, 50, (k + 0.5) / 1000) > 0.5 ? 1 : 0;
    expect(lit).toBe(220);
  });

  it('grows with the crowd', () => {
    let last = 0;
    for (const density of [8, 15, 25, 40, 50]) {
      const now = glow(density, 50, 0);
      expect(now).toBeGreaterThan(last);
      last = now;
    }
    expect(last).toBeCloseTo(0.86);
  });

  it('draws larger towns larger, within bounds', () => {
    expect(townRadius(0)).toBeCloseTo(1.6);
    expect(townRadius(2e6)).toBeGreaterThan(townRadius(2e4));
    expect(townRadius(1e12)).toBe(9);
  });

  it('rolls the same dice for the same pixel', () => {
    const seen = new Set<number>();
    for (let x = 0; x < 40; x++) {
      for (let y = 0; y < 40; y++) {
        const n = speckle(x, y);
        expect(n).toBeGreaterThanOrEqual(0);
        expect(n).toBeLessThanOrEqual(1);
        expect(speckle(x, y)).toBe(n);
        seen.add(Math.floor(n * 10));
      }
    }
    expect(seen.size).toBe(10);
  });
});
