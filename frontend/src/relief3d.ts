// The region as a relief model: the arithmetic of its 3D view, without the
// page and without WebGL. The model is a block one unit wide: x runs east
// and z south, each from −0.5 to 0.5, and y is up. A raster pixel (px, py)
// stands at x = px / size − 0.5, z = py / size − 0.5.

/** The reliefs on offer: how many times higher than true the ground is drawn. */
export const RELIEF_STEPS = [1, 1.5, 2, 3, 4, 5, 6, 8, 10, 12, 15, 20, 25, 30, 40];

/** The most points the mesh has along a side. */
export const MESH_SIDE = 513;

/** How high the highest ground of a region stands in the model at the relief first picked, in widths of the block. */
const PEAK_AIMED = 0.085;

/**
 * The relief a region opens with: the step that lifts its highest ground to
 * about a twelfth of its width. A wide region needs much (its mountains are
 * a few km on a thousand), a narrow one little or none.
 */
export function defaultRelief(sizeKm: number, highestM: number): number {
  const want = (PEAK_AIMED * sizeKm * 1000) / Math.max(250, highestM);
  let best = RELIEF_STEPS[0];
  for (const step of RELIEF_STEPS) {
    if (Math.abs(Math.log(step / want)) < Math.abs(Math.log(best / want))) best = step;
  }
  return best;
}

/** A relief in words: "true to scale", or "4 times true". */
export function reliefText(relief: number): string {
  return relief === 1 ? 'True to scale' : `${relief} times true`;
}

/** The server's 16-bit surface as metres against sea level: 0 is −12,000 m, 65,535 is +12,000 m. */
export function surfaceMetres(data: Uint16Array): Float32Array {
  const out = new Float32Array(data.length);
  for (let i = 0; i < data.length; i++) out[i] = (data[i] / 65535) * 24000 - 12000;
  return out;
}

/**
 * The ground of a region as the sky sees it: its surface in metres, size ×
 * size, row by row from the north-west. The sea lies flat at 0 and a lake at
 * the level of its water, as the server's surface map has them.
 */
export interface Ground {
  size: number;
  metres: Float32Array;
}

/** The height at a raster position, between the four pixels about it; the edge's height beyond the edge. */
export function heightAt(g: Ground, px: number, py: number): number {
  const top = g.size - 1;
  const x = Math.max(0, Math.min(top, px - 0.5));
  const y = Math.max(0, Math.min(top, py - 0.5));
  const x0 = Math.min(top - 1, Math.floor(x));
  const y0 = Math.min(top - 1, Math.floor(y));
  const fx = x - x0;
  const fy = y - y0;
  const m = g.metres;
  const a = m[y0 * g.size + x0];
  const b = m[y0 * g.size + x0 + 1];
  const c = m[(y0 + 1) * g.size + x0];
  const d = m[(y0 + 1) * g.size + x0 + 1];
  return a * (1 - fx) * (1 - fy) + b * fx * (1 - fy) + c * (1 - fx) * fy + d * fx * fy;
}

/** How many points the mesh of a raster has along a side: one a pixel, up to MESH_SIDE. */
export function meshSide(size: number): number {
  return Math.max(2, Math.min(MESH_SIDE, size));
}

/** Model units a metre of height stands for: the block is sizeKm wide and the ground relief times higher than true. */
export function metreScale(sizeKm: number, relief: number): number {
  return relief / (sizeKm * 1000);
}

/**
 * The heights of the mesh's points in metres, side × side, row by row from
 * the north-west corner: point (i, j) stands at the raster position
 * (i, j) · size / (side − 1).
 */
export function meshHeights(g: Ground, side: number): Float32Array {
  const out = new Float32Array(side * side);
  const step = g.size / (side - 1);
  for (let j = 0; j < side; j++) {
    for (let i = 0; i < side; i++) out[j * side + i] = heightAt(g, i * step, j * step);
  }
  return out;
}

/** The triangles of a side × side grid of points, two to a square, as indices into its points. */
export function gridIndices(side: number): Uint32Array {
  const out = new Uint32Array((side - 1) * (side - 1) * 6);
  let k = 0;
  for (let j = 0; j < side - 1; j++) {
    for (let i = 0; i < side - 1; i++) {
      const a = j * side + i;
      const b = a + 1;
      const c = a + side;
      const d = c + 1;
      out[k++] = a;
      out[k++] = c;
      out[k++] = b;
      out[k++] = b;
      out[k++] = c;
      out[k++] = d;
    }
  }
  return out;
}

export type Vec3 = [number, number, number];

/** Where a raster position stands in the model, on the ground. */
export function modelPoint(g: Ground, px: number, py: number, scale: number): Vec3 {
  return [px / g.size - 0.5, heightAt(g, px, py) * scale, py / g.size - 0.5];
}

/**
 * Where a ray from the eye meets the ground: the raster position, or null
 * when it misses the block. The ray is walked a third of a pixel at a time
 * from where it enters the block, and the crossing is then closed in on.
 */
export function rayGround(g: Ground, scale: number, origin: Vec3, dir: Vec3): [number, number] | null {
  // The part of the ray over the block: |x|, |z| ≤ 0.5.
  let t0 = 0;
  let t1 = Infinity;
  for (const axis of [0, 2]) {
    const o = origin[axis];
    const d = dir[axis];
    if (Math.abs(d) < 1e-12) {
      if (Math.abs(o) > 0.5) return null;
      continue;
    }
    const a = (-0.5 - o) / d;
    const b = (0.5 - o) / d;
    t0 = Math.max(t0, Math.min(a, b));
    t1 = Math.min(t1, Math.max(a, b));
  }
  if (!(t1 > t0)) return null;
  const over = (t: number) => {
    const px = (origin[0] + dir[0] * t + 0.5) * g.size;
    const py = (origin[2] + dir[2] * t + 0.5) * g.size;
    return origin[1] + dir[1] * t - heightAt(g, px, py) * scale;
  };
  const flat = Math.hypot(dir[0], dir[2]);
  if (flat < 1e-9) {
    // Straight up or straight down: the ground under the eye, or the sky.
    return dir[1] < 0 && over(0) >= 0 ? [(origin[0] + 0.5) * g.size, (origin[2] + 0.5) * g.size] : null;
  }
  const step = 1 / (3 * g.size * flat);
  let before = t0;
  if (over(before) < 0) return null; // The eye is under the ground, or the ray comes in through a side.
  for (let t = t0 + step; ; t += step) {
    const at = Math.min(t, t1);
    if (over(at) <= 0) {
      let lo = before;
      let hi = at;
      for (let k = 0; k < 20; k++) {
        const mid = (lo + hi) / 2;
        if (over(mid) > 0) lo = mid;
        else hi = mid;
      }
      const hit = (lo + hi) / 2;
      return [(origin[0] + dir[0] * hit + 0.5) * g.size, (origin[2] + dir[2] * hit + 0.5) * g.size];
    }
    if (at >= t1) return null;
    before = at;
  }
}

/**
 * Whether a point just over the ground can be seen from the eye: no ground
 * between the two stands in the way. The line is looked at in 48 places,
 * which is enough to hide a town behind a range and cheap for a few hundred.
 */
export function seenFrom(g: Ground, scale: number, eye: Vec3, point: Vec3): boolean {
  const lift = 0.004;
  const steps = 48;
  for (let k = 1; k < steps; k++) {
    const t = k / steps;
    const x = point[0] + (eye[0] - point[0]) * t;
    const z = point[2] + (eye[2] - point[2]) * t;
    if (Math.abs(x) > 0.5 || Math.abs(z) > 0.5) return true;
    const y = point[1] + lift + (eye[1] - point[1] - lift) * t;
    if (heightAt(g, (x + 0.5) * g.size, (z + 0.5) * g.size) * scale > y) return false;
  }
  return true;
}
