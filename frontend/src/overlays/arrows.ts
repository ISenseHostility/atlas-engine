import * as THREE from 'three';
import type { LineMaterial } from 'three/examples/jsm/lines/LineMaterial.js';
import type { LineSegments2 } from 'three/examples/jsm/lines/LineSegments2.js';
import { capitalRing } from '../countries';
import { arc, greatCircle } from '../measure';
import type { Projector } from './projector';
import { clear, fatLines } from './rivers';

const RAD = Math.PI / 180;

/** A ring around a place, in a colour. Degrees. */
export interface Ring {
  lon: number;
  lat: number;
  color: string;
  /** Its radius in degrees of arc; 0.7 when left out. */
  radius?: number;
}

/** Rings around places, each over a dark outline: market hubs, holy places, ruins. */
export class RingOverlay {
  readonly group = new THREE.Group();

  build(rings: Ring[], proj: Projector, resolution: THREE.Vector2): void {
    clear(this.group);
    const batches = new Map<string, number[]>();
    const tmp = [0, 0, 0, 0, 0, 0];
    for (const r of rings) {
      let positions = batches.get(r.color);
      if (!positions) batches.set(r.color, (positions = []));
      const ring = capitalRing(r.lon, r.lat, r.radius ?? 0.7, 16);
      for (let i = 1; i < ring.length; i++) {
        const [lonA, latA] = ring[i - 1];
        const [lonB, latB] = ring[i];
        if (proj.jump(lonA, lonB)) continue;
        proj.place(lonA, latA, 0.013, tmp, 0);
        proj.place(lonB, latB, 0.013, tmp, 3);
        positions.push(...tmp);
      }
    }
    const all = [...batches].filter(([, positions]) => positions.length);
    for (const [, positions] of all) this.group.add(fatLines(positions, '#10141c', 4.4, proj, resolution));
    for (const [color, positions] of all) this.group.add(fatLines(positions, color, 2.2, proj, resolution));
  }

  clear(): void {
    clear(this.group);
  }

  setResolution(resolution: THREE.Vector2): void {
    for (const child of this.group.children) ((child as LineSegments2).material as LineMaterial).resolution.copy(resolution);
  }
}

/** A line along a run of points, in a colour. Degrees. */
export interface Path {
  points: [number, number][];
  color: string;
  width?: number;
}

/** Lines along given points, each over a dark outline: the ways the pilgrims take. */
export class PathOverlay {
  readonly group = new THREE.Group();

  build(paths: Path[], proj: Projector, resolution: THREE.Vector2): void {
    clear(this.group);
    const batches = new Map<string, { color: string; width: number; positions: number[] }>();
    const tmp = [0, 0, 0, 0, 0, 0];
    for (const p of paths) {
      const width = p.width ?? 2;
      const id = `${p.color}:${width}`;
      let batch = batches.get(id);
      if (!batch) batches.set(id, (batch = { color: p.color, width, positions: [] }));
      for (let i = 1; i < p.points.length; i++) {
        const [lonA, latA] = p.points[i - 1];
        const [lonB, latB] = p.points[i];
        if (proj.jump(lonA * RAD, lonB * RAD)) continue;
        proj.place(lonA * RAD, latA * RAD, 0.0125, tmp, 0);
        proj.place(lonB * RAD, latB * RAD, 0.0125, tmp, 3);
        batch.positions.push(...tmp);
      }
    }
    const all = [...batches.values()].filter((b) => b.positions.length);
    for (const b of all) this.group.add(fatLines(b.positions, '#10141c', b.width + 2, proj, resolution));
    for (const b of all) this.group.add(fatLines(b.positions, b.color, b.width, proj, resolution));
  }

  clear(): void {
    clear(this.group);
  }

  setResolution(resolution: THREE.Vector2): void {
    for (const child of this.group.children) ((child as LineSegments2).material as LineMaterial).resolution.copy(resolution);
  }
}

/** One arrow: from a point to a point along the great circle, in a colour. Degrees. */
export interface Arrow {
  from: { lon: number; lat: number };
  to: { lon: number; lat: number };
  color: string;
  width?: number;
}

/** Arrows along great circles, each over a dark outline: peoples on the move, pilgrims on their way. */
export class ArrowOverlay {
  readonly group = new THREE.Group();

  build(arrows: Arrow[], proj: Projector, resolution: THREE.Vector2): void {
    clear(this.group);
    const batches = new Map<string, { color: string; width: number; positions: number[] }>();
    const tmp = [0, 0, 0, 0, 0, 0];
    for (const a of arrows) {
      const width = a.width ?? 2.6;
      const id = `${a.color}:${width}`;
      let batch = batches.get(id);
      if (!batch) batches.set(id, (batch = { color: a.color, width, positions: [] }));
      const segment = (lonA: number, latA: number, lonB: number, latB: number) => {
        if (proj.jump(lonA * RAD, lonB * RAD)) return;
        proj.place(lonA * RAD, latA * RAD, 0.012, tmp, 0);
        proj.place(lonB * RAD, latB * RAD, 0.012, tmp, 3);
        batch!.positions.push(...tmp);
      };
      const line = greatCircle(a.from, a.to);
      for (let i = 1; i < line.length; i++) segment(line[i - 1][0], line[i - 1][1], line[i][0], line[i][1]);
      // The head: two short strokes angled back from the tip, along the last stretch of the way.
      if (line.length >= 2) {
        const [tipLon, tipLat] = line[line.length - 1];
        const [backLon, backLat] = line[line.length - 2];
        const cos = Math.max(0.05, Math.cos(tipLat * RAD));
        const dLon = ((((tipLon - backLon + 180) % 360) + 360) % 360) - 180;
        const heading = Math.atan2(tipLat - backLat, dLon * cos);
        const size = Math.min(3, 0.25 * (arc(a.from.lon, a.from.lat, a.to.lon, a.to.lat) / RAD));
        for (const side of [-1, 1]) {
          const angle = heading + Math.PI + side * 0.45;
          segment(tipLon, tipLat, tipLon + (size * Math.cos(angle)) / cos, Math.max(-89, Math.min(89, tipLat + size * Math.sin(angle))));
        }
      }
    }
    const all = [...batches.values()].filter((b) => b.positions.length);
    for (const b of all) this.group.add(fatLines(b.positions, '#10141c', b.width + 2, proj, resolution));
    for (const b of all) this.group.add(fatLines(b.positions, b.color, b.width, proj, resolution));
  }

  clear(): void {
    clear(this.group);
  }

  setResolution(resolution: THREE.Vector2): void {
    for (const child of this.group.children) ((child as LineSegments2).material as LineMaterial).resolution.copy(resolution);
  }
}
