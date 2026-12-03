import type { Projection } from '../map2d/projections';
import { project } from '../map2d/projections';

/** Places lon/lat points in a view's 3D space, so overlays work on both views. */
export interface Projector {
  /** Writes x, y, z at out[offset…]. lon/lat in radians; lift raises the point off the surface. */
  place(lon: number, lat: number, lift: number, out: Float32Array | number[], offset: number): void;
  /** True when a segment between two longitudes would cross the map's edge. */
  jump(lonA: number, lonB: number): boolean;
  /** Whether hidden-surface removal applies (the globe's far side). */
  depth: boolean;
}

const wrap = (lon: number) => ((((lon + Math.PI) % (2 * Math.PI)) + 2 * Math.PI) % (2 * Math.PI)) - Math.PI;

/** Whether the stretch between two longitudes crosses the edge of a flat map centred on lon0. Radians. */
export const crossesEdge = (lonA: number, lonB: number, lon0: number): boolean => Math.abs(wrap(lonA - lon0) - wrap(lonB - lon0)) > Math.PI;

/** elevation(lon, lat) is the displacement the globe shader applies, as a fraction of the radius. */
export function globeProjector(elevation: (lon: number, lat: number) => number): Projector {
  return {
    depth: true,
    jump: () => false,
    place(lon, lat, lift, out, offset) {
      const r = 1 + elevation(lon, lat) + lift;
      const c = Math.cos(lat);
      out[offset] = r * c * Math.sin(lon);
      out[offset + 1] = r * Math.sin(lat);
      out[offset + 2] = r * c * Math.cos(lon);
    },
  };
}

export function mapProjector(projection: Projection, lon0: number): Projector {
  return {
    depth: false,
    jump: (a, b) => crossesEdge(a, b, lon0),
    place(lon, lat, _lift, out, offset) {
      const [x, y] = project(projection, wrap(lon - lon0), lat);
      out[offset] = x;
      out[offset + 1] = y;
      out[offset + 2] = 0;
    },
  };
}
