import * as THREE from 'three';
import { LineMaterial } from 'three/examples/jsm/lines/LineMaterial.js';
import type { LineSegments2 } from 'three/examples/jsm/lines/LineSegments2.js';
import type { RouteLeg } from '../api/client';
import { capitalRing } from '../countries';
import { densify } from '../measure';
import type { Projector } from './projector';
import { clear, fatLines, setDashScale } from './rivers';

const RAD = Math.PI / 180;

/** A sea leg's dash and the gap after it, in screen pixels. */
const SEA_DASH: [number, number] = [9, 6];

/** What the measure tool draws: a ring at each end, the line as the crow flies, and the way by road and by sea. */
export class MeasureOverlay {
  readonly group = new THREE.Group();

  /** Positions in degrees. crow and legs may be empty. A road leg is drawn as a solid amber line, a sea leg as a dashed blue one. */
  build(ends: { lon: number; lat: number }[], crow: [number, number][], legs: Pick<RouteLeg, 'mode' | 'points'>[], proj: Projector, resolution: THREE.Vector2): void {
    clear(this.group);
    const tmp = [0, 0, 0, 0, 0, 0];
    const path = (points: [number, number][], lift: number, radians = false) => {
      const k = radians ? 1 : RAD;
      const positions: number[] = [];
      for (let i = 1; i < points.length; i++) {
        const p = points[i - 1];
        const q = points[i];
        if (proj.jump(p[0] * k, q[0] * k)) continue; // split at the map's edge
        proj.place(p[0] * k, p[1] * k, lift, tmp, 0);
        proj.place(q[0] * k, q[1] * k, lift, tmp, 3);
        positions.push(...tmp);
      }
      return positions;
    };
    const add = (positions: number[], color: string, width: number, opacity = 0.92, dash?: [number, number]) => {
      if (!positions.length) return;
      const line = fatLines(positions, color, width, proj, resolution, dash);
      (line.material as LineMaterial).opacity = opacity;
      this.group.add(line);
    };
    // Over open sea a leg may run far between two points.
    const way = (mode: RouteLeg['mode']) => legs.filter((leg) => leg.mode === mode).flatMap((leg) => path(mode === 'sea' ? densify(leg.points) : leg.points, 0.0075));
    const road = way('road');
    const sea = way('sea');
    // The casings first, so one leg's casing never covers the end of the next leg.
    add(road, '#1c1304', 6.4);
    add(sea, '#04121f', 6.4, 0.8);
    add(road, '#f3a73b', 3.4, 1);
    add(sea, '#6cc7ff', 3.4, 1, SEA_DASH);
    const straight = path(crow, 0.014);
    add(straight, '#05080d', 3.6, 0.7);
    add(straight, '#f4f7fb', 1.6, 1);
    const rings: number[] = [];
    for (const end of ends) rings.push(...path(capitalRing(end.lon, end.lat, 0.85, 20), 0.015, true));
    add(rings, '#05080d', 5.6);
    add(rings, '#f3a73b', 2.8, 1);
  }

  clear(): void {
    clear(this.group);
  }

  /** pixelsPerDegree: how large the planet is drawn right now. It keeps the dashes of a sea leg the same length on screen. */
  setScale(pixelsPerDegree: number): void {
    setDashScale(this.group, pixelsPerDegree);
  }

  setResolution(resolution: THREE.Vector2): void {
    for (const child of this.group.children) ((child as LineSegments2).material as LineMaterial).resolution.copy(resolution);
  }
}
