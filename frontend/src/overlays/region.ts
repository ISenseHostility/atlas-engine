import * as THREE from 'three';
import { LineMaterial } from 'three/examples/jsm/lines/LineMaterial.js';
import type { LineSegments2 } from 'three/examples/jsm/lines/LineSegments2.js';
import type { Projector } from './projector';
import { clear, fatLines } from './rivers';

const RAD = Math.PI / 180;

/** The square the regional zoom will work out, outlined on the planet. */
export class RegionOverlay {
  readonly group = new THREE.Group();

  /** loop: a closed outline, lon/lat in degrees. */
  build(loop: [number, number][], proj: Projector, resolution: THREE.Vector2): void {
    clear(this.group);
    const tmp = [0, 0, 0, 0, 0, 0];
    const positions: number[] = [];
    for (let i = 1; i < loop.length; i++) {
      const p = loop[i - 1];
      const q = loop[i];
      if (proj.jump(p[0] * RAD, q[0] * RAD)) continue; // split at the map's edge
      proj.place(p[0] * RAD, p[1] * RAD, 0.012, tmp, 0);
      proj.place(q[0] * RAD, q[1] * RAD, 0.012, tmp, 3);
      positions.push(...tmp);
    }
    if (!positions.length) return;
    const casing = fatLines(positions, '#05080d', 5, proj, resolution);
    (casing.material as LineMaterial).opacity = 0.7;
    const line = fatLines(positions, '#f3a73b', 2.2, proj, resolution);
    (line.material as LineMaterial).opacity = 1;
    this.group.add(casing, line);
  }

  clear(): void {
    clear(this.group);
  }

  setResolution(resolution: THREE.Vector2): void {
    for (const child of this.group.children) ((child as LineSegments2).material as LineMaterial).resolution.copy(resolution);
  }
}
