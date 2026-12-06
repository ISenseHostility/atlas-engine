import { describe, expect, it } from 'vitest';
import { defaultRelief, gridIndices, heightAt, meshHeights, meshSide, metreScale, modelPoint, rayGround, reliefText, RELIEF_STEPS, seenFrom, surfaceMetres, type Ground } from './relief3d';

/** A ground of size × size pixels whose height is f of the pixel's middle. */
function ground(size: number, f: (x: number, y: number) => number): Ground {
  const metres = new Float32Array(size * size);
  for (let y = 0; y < size; y++) for (let x = 0; x < size; x++) metres[y * size + x] = f(x + 0.5, y + 0.5);
  return { size, metres };
}

describe('the relief a region opens with', () => {
  it('is one of the steps on offer', () => {
    for (const km of [150, 300, 600, 1200, 2400]) {
      for (const top of [0, 400, 2500, 7000]) expect(RELIEF_STEPS).toContain(defaultRelief(km, top));
    }
  });

  it('grows with the width of the region and shrinks with the height of its ground', () => {
    expect(defaultRelief(2400, 3000)).toBeGreaterThan(defaultRelief(150, 3000));
    expect(defaultRelief(600, 500)).toBeGreaterThan(defaultRelief(600, 6000));
  });

  it('lifts the highest ground to about a twelfth of the width', () => {
    const relief = defaultRelief(600, 4000);
    const top = 4000 * metreScale(600, relief);
    expect(top).toBeGreaterThan(0.06);
    expect(top).toBeLessThan(0.11);
  });

  it('says what it is', () => {
    expect(reliefText(1)).toBe('True to scale');
    expect(reliefText(1.5)).toBe('1.5 times true');
  });
});

describe('the ground', () => {
  it('reads the 16-bit surface as metres', () => {
    const m = surfaceMetres(new Uint16Array([0, 32768, 65535]));
    expect(m[0]).toBe(-12000);
    expect(Math.abs(m[1])).toBeLessThan(0.4);
    expect(m[2]).toBe(12000);
  });

  it('is read between the middles of its pixels', () => {
    const g = ground(8, (x) => 100 * x);
    expect(heightAt(g, 2.5, 3.5)).toBeCloseTo(250, 3);
    expect(heightAt(g, 3, 1)).toBeCloseTo(300, 3);
    // Beyond the middle of the last pixel the height stays what it is there.
    expect(heightAt(g, 0, 4)).toBeCloseTo(50, 3);
    expect(heightAt(g, 8, 4)).toBeCloseTo(750, 3);
    expect(heightAt(g, -3, 99)).toBeCloseTo(50, 3);
  });

  it('gives the mesh a point a pixel, up to a limit', () => {
    expect(meshSide(256)).toBe(256);
    expect(meshSide(1024)).toBe(513);
    const g = ground(16, (x, y) => x + 10 * y);
    const h = meshHeights(g, 5);
    expect(h).toHaveLength(25);
    expect(h[12]).toBeCloseTo(8 + 80, 3); // the middle of the square
  });

  it('covers a grid with two triangles to a square, each facing up', () => {
    const side = 4;
    const idx = gridIndices(side);
    expect(idx).toHaveLength(3 * 3 * 6);
    expect(Math.max(...idx)).toBe(side * side - 1);
    for (let t = 0; t < idx.length; t += 3) {
      const [a, b, c] = [idx[t], idx[t + 1], idx[t + 2]].map((k) => [k % side, Math.floor(k / side)]);
      // x east and z south: a triangle that faces up runs anticlockwise seen from above, which in (x, z) is a negative area.
      const area = (b[0] - a[0]) * (c[1] - a[1]) - (c[0] - a[0]) * (b[1] - a[1]);
      expect(area).toBeLessThan(0);
    }
  });
});

describe('looking at the block', () => {
  const flat = ground(64, () => 1000);
  const scale = metreScale(100, 5); // 1,000 m stands 0.05 high

  it('puts a raster position on the block', () => {
    expect(modelPoint(flat, 32, 32, scale)).toEqual([0, expect.closeTo(0.05, 6), 0]);
    const corner = modelPoint(flat, 0, 64, scale);
    expect(corner[0]).toBe(-0.5);
    expect(corner[2]).toBe(0.5);
  });

  it('finds the ground under a ray straight down', () => {
    const hit = rayGround(flat, scale, [0.25, 2, -0.125], [0, -1, 0]);
    expect(hit).not.toBeNull();
    expect(hit![0]).toBeCloseTo(48, 3);
    expect(hit![1]).toBeCloseTo(24, 3);
  });

  it('finds the ground under a slanted ray where it meets the height of the ground, not the sea', () => {
    // From 0.55 up at the south edge, falling 1 for every 1 north: down to the ground's 0.05 half way across.
    const d = Math.SQRT1_2;
    const hit = rayGround(flat, scale, [0, 0.55, 0.5], [0, -d, -d]);
    expect(hit).not.toBeNull();
    expect(hit![0]).toBeCloseTo(32, 2);
    expect(hit![1]).toBeCloseTo(32, 1);
  });

  it('misses over the sky and beside the block', () => {
    expect(rayGround(flat, scale, [0, 1, 0], [0, 1, 0])).toBeNull();
    expect(rayGround(flat, scale, [2, 1, 0], [0, -1, 0])).toBeNull();
    expect(rayGround(flat, scale, [0, 1, 2], [0, 0, 1])).toBeNull();
  });

  it('stops at a ridge in the way', () => {
    // A wall across the middle, 4,000 m high, on ground at the sea's level.
    const ridge = ground(64, (_, y) => (Math.abs(y - 32) < 2 ? 4000 : 0));
    const s = metreScale(100, 5); // the wall stands 0.2 high
    const eye: [number, number, number] = [0, 0.1, 0.9];
    const behind = modelPoint(ridge, 32, 8, s);
    const before = modelPoint(ridge, 32, 56, s);
    expect(seenFrom(ridge, s, eye, behind)).toBe(false);
    expect(seenFrom(ridge, s, eye, before)).toBe(true);
    // From high above, both.
    expect(seenFrom(ridge, s, [0, 3, 0.9], behind)).toBe(true);
    // And a ray toward what lies behind ends on the wall.
    const dir = [behind[0] - eye[0], behind[1] - eye[1], behind[2] - eye[2]];
    const l = Math.hypot(dir[0], dir[1], dir[2]);
    const hit = rayGround(ridge, s, eye, [dir[0] / l, dir[1] / l, dir[2] / l]);
    expect(hit).not.toBeNull();
    expect(hit![1]).toBeGreaterThan(30);
    expect(hit![1]).toBeLessThan(36);
  });
});
