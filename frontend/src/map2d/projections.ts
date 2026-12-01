// Map projections for the 2D view. The same maths lives in
// shaders/projections.glsl (inverse only); this copy also projects forward,
// for overlays such as rivers and arrows. Angles are radians; the map plane
// uses radians at the equator of the equirectangular projection.

export type Projection = 'equirect' | 'mollweide' | 'robinson';

export const PROJECTION_ID: Record<Projection, number> = { equirect: 0, mollweide: 1, robinson: 2 };

const SQRT2 = Math.SQRT2;
const ROBINSON_X = [1, 0.9986, 0.9954, 0.99, 0.9822, 0.973, 0.96, 0.9427, 0.9216, 0.8962, 0.8679, 0.835, 0.7986, 0.7597, 0.7186, 0.6732, 0.6213, 0.5722, 0.5322];
const ROBINSON_Y = [0, 0.062, 0.124, 0.186, 0.248, 0.31, 0.372, 0.434, 0.4958, 0.5571, 0.6176, 0.6769, 0.7346, 0.7903, 0.8435, 0.8936, 0.9394, 0.9761, 1];
const ROBINSON_SX = 0.8487;
const ROBINSON_SY = 1.3523;

/** Half width and half height of the whole world in map-plane units. */
export function extent(p: Projection): [number, number] {
  if (p === 'mollweide') return [2 * SQRT2, SQRT2];
  if (p === 'robinson') return [ROBINSON_SX * Math.PI, ROBINSON_SY];
  return [Math.PI, Math.PI / 2];
}

export function project(p: Projection, lon: number, lat: number): [number, number] {
  if (p === 'mollweide') {
    let theta = lat;
    const target = Math.PI * Math.sin(lat);
    for (let i = 0; i < 12; i++) {
      const d = 2 + 2 * Math.cos(2 * theta);
      if (Math.abs(d) < 1e-9) break;
      theta -= (2 * theta + Math.sin(2 * theta) - target) / d;
    }
    return [((2 * SQRT2) / Math.PI) * lon * Math.cos(theta), SQRT2 * Math.sin(theta)];
  }
  if (p === 'robinson') {
    const a = Math.min((Math.abs(lat) * (180 / Math.PI)) / 5, 18);
    const i = Math.min(Math.floor(a), 17);
    const t = a - i;
    const x = ROBINSON_X[i] + (ROBINSON_X[i + 1] - ROBINSON_X[i]) * t;
    const y = ROBINSON_Y[i] + (ROBINSON_Y[i + 1] - ROBINSON_Y[i]) * t;
    return [ROBINSON_SX * x * lon, ROBINSON_SY * y * Math.sign(lat)];
  }
  return [lon, lat];
}

/** Inverse projection; null when the point lies off the map. */
export function unproject(p: Projection, x: number, y: number): [number, number] | null {
  let lon: number;
  let lat: number;
  if (p === 'mollweide') {
    const s = y / SQRT2;
    if (Math.abs(s) > 1) return null;
    const theta = Math.asin(s);
    lat = Math.asin(Math.max(-1, Math.min(1, (2 * theta + Math.sin(2 * theta)) / Math.PI)));
    const c = Math.cos(theta);
    lon = c < 1e-9 ? 0 : (Math.PI * x) / (2 * SQRT2 * c);
  } else if (p === 'robinson') {
    const v = Math.abs(y) / ROBINSON_SY;
    if (v > 1) return null;
    let i = 0;
    while (i < 17 && ROBINSON_Y[i + 1] < v) i++;
    const t = (v - ROBINSON_Y[i]) / (ROBINSON_Y[i + 1] - ROBINSON_Y[i]);
    lat = (((i + t) * 5 * Math.PI) / 180) * Math.sign(y);
    lon = x / (ROBINSON_SX * (ROBINSON_X[i] + (ROBINSON_X[i + 1] - ROBINSON_X[i]) * t));
  } else {
    lon = x;
    lat = y;
    if (Math.abs(lat) > Math.PI / 2) return null;
  }
  if (Math.abs(lon) > Math.PI + 1e-9) return null;
  return [lon, lat];
}
