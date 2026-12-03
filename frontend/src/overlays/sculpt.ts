import * as THREE from 'three';
import type { LineMaterial } from 'three/examples/jsm/lines/LineMaterial.js';
import type { LineSegments2 } from 'three/examples/jsm/lines/LineSegments2.js';
import { densify } from '../measure';
import { STROKE_COLOR, type Sketch, type Stroke } from '../sculpt';
import type { Projector } from './projector';
import { clear, fatLines } from './rivers';

const RAD = Math.PI / 180;

/** What the Sculpt tool has drawn: the sketch's coast, and the strokes in the colour of their brush. */
export class SculptOverlay {
  readonly group = new THREE.Group();

  build(sketch: Sketch, strokes: Stroke[], proj: Projector, resolution: THREE.Vector2): void {
    clear(this.group);
    const tmp = [0, 0, 0, 0, 0, 0];
    const coast: number[] = [];
    for (const [lonA, latA, lonB, latB] of sketch.coast()) {
      if (proj.jump(lonA * RAD, lonB * RAD)) continue;
      proj.place(lonA * RAD, latA * RAD, 0.006, tmp, 0);
      proj.place(lonB * RAD, latB * RAD, 0.006, tmp, 3);
      coast.push(...tmp);
    }
    if (coast.length) this.group.add(fatLines(coast, '#0b0f16', 4, proj, resolution), fatLines(coast, '#ffffff', 2, proj, resolution));
    const byKind = new Map<string, number[]>();
    for (const s of strokes) {
      const points = s.p.length === 1 ? [s.p[0], [s.p[0][0] + 0.3, s.p[0][1]] as [number, number]] : densify(s.p);
      const out = byKind.get(s.k) ?? [];
      for (let i = 1; i < points.length; i++) {
        const p = points[i - 1];
        const q = points[i];
        if (proj.jump(p[0] * RAD, q[0] * RAD)) continue;
        proj.place(p[0] * RAD, p[1] * RAD, 0.008, tmp, 0);
        proj.place(q[0] * RAD, q[1] * RAD, 0.008, tmp, 3);
        out.push(...tmp);
      }
      byKind.set(s.k, out);
    }
    for (const [kind, positions] of byKind) {
      if (!positions.length) continue;
      this.group.add(fatLines(positions, '#0b0f16', 6, proj, resolution), fatLines(positions, STROKE_COLOR[kind as keyof typeof STROKE_COLOR], 3.5, proj, resolution));
    }
  }

  clear(): void {
    clear(this.group);
  }

  setResolution(resolution: THREE.Vector2): void {
    for (const child of this.group.children) ((child as LineSegments2).material as LineMaterial).resolution.copy(resolution);
  }
}
