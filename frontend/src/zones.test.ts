import { describe, expect, it } from 'vitest';
import { landShares } from './zones';

describe('land shares of a category layer', () => {
  // 4 × 2 pixels: the top row is land, the bottom row sea.
  const heights = { width: 4, height: 2, values: new Float32Array([10, 10, 10, 10, -5, -5, -5, -5]) };

  it('counts each id as a share of the land, leaving the sea out', () => {
    const cats = { width: 4, height: 2, bytes: new Uint8Array([7, 7, 7, 3, 9, 9, 9, 9]) };
    const shares = landShares(cats, heights, 0);
    expect(shares.get(7)).toBeCloseTo(75, 6);
    expect(shares.get(3)).toBeCloseTo(25, 6);
    expect(shares.has(9)).toBe(false);
  });

  it('weighs a row by how much of the planet it covers', () => {
    // Four rows of land: the two middle rows cover more ground than the two at the poles.
    const tall = { width: 1, height: 4, values: new Float32Array([1, 1, 1, 1]) };
    const cats = { width: 1, height: 4, bytes: new Uint8Array([1, 2, 2, 1]) };
    const shares = landShares(cats, tall, 0);
    expect(shares.get(2)!).toBeGreaterThan(shares.get(1)!);
    expect(shares.get(1)! + shares.get(2)!).toBeCloseTo(100, 6);
  });

  it('reads a height layer of another size', () => {
    const small = { width: 2, height: 1, values: new Float32Array([5, -5]) };
    const cats = { width: 4, height: 2, bytes: new Uint8Array([1, 1, 2, 2, 1, 1, 2, 2]) };
    expect([...landShares(cats, small, 0)]).toEqual([[1, 100]]);
  });

  it('gives nothing without data or without land', () => {
    expect(landShares({ width: 1, height: 1 }, heights, 0).size).toBe(0);
    expect(landShares({ width: 4, height: 2, bytes: new Uint8Array(8) }, heights, 100).size).toBe(0);
  });
});
