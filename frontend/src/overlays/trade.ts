import * as THREE from 'three';
import type { LineMaterial } from 'three/examples/jsm/lines/LineMaterial.js';
import type { LineSegments2 } from 'three/examples/jsm/lines/LineSegments2.js';
import type { ClosedRoad, TradeGood, TradeLink } from '../api/client';
import { densify } from '../measure';
import type { Projector } from './projector';
import { clear, fatLines } from './rivers';

const RAD = Math.PI / 180;

/** How wide a leg is drawn, in pixels, for its volume (percent of a good's world output). */
export function tradeWidth(volume: number): number {
  return Math.min(7, 1.4 + 1.5 * Math.sqrt(Math.max(0, volume) / 2));
}

/** The colour of a road that a quarrel has closed. */
export const CLOSED_ROAD_COLOR = '#ff5d5d';

/**
 * The trade network: each leg in the colour of the good it carries most of,
 * wider for more, over a dark outline; and the roads a quarrel over land has
 * closed, broken into dashes in red.
 */
export class TradeOverlay {
  readonly group = new THREE.Group();

  build(links: TradeLink[], goods: TradeGood[], proj: Projector, resolution: THREE.Vector2, closed: ClosedRoad[] = []): void {
    clear(this.group);
    const colour = new Map(goods.map((g) => [g.key, g.color]));
    // One batch per good and width step, so a few draw calls carry them all.
    const batches = new Map<string, { color: string; width: number; positions: number[] }>();
    const tmp = [0, 0, 0, 0, 0, 0];
    // The smallest first, so the great routes are drawn over them.
    for (const link of [...links].sort((a, b) => a.volume - b.volume)) {
      const width = Math.round(tradeWidth(link.volume) * 2) / 2;
      const color = colour.get(link.good) ?? '#ffffff';
      const id = `${color}:${width}`;
      let batch = batches.get(id);
      if (!batch) batches.set(id, (batch = { color, width, positions: [] }));
      const points = densify(link.points);
      for (let i = 1; i < points.length; i++) {
        const p = points[i - 1];
        const q = points[i];
        if (proj.jump(p[0] * RAD, q[0] * RAD)) continue;
        proj.place(p[0] * RAD, p[1] * RAD, 0.005, tmp, 0);
        proj.place(q[0] * RAD, q[1] * RAD, 0.005, tmp, 3);
        batch.positions.push(...tmp);
      }
    }
    const all = [...batches.values()].filter((b) => b.positions.length);
    for (const b of all) this.group.add(fatLines(b.positions, '#10141c', b.width + 2, proj, resolution));
    for (const b of all) this.group.add(fatLines(b.positions, b.color, b.width, proj, resolution));
    // The closed roads: every other step of the line, so it reads as broken.
    const dashes: number[] = [];
    for (const road of closed) {
      const points = densify(road.points);
      for (let i = 1; i < points.length; i += 2) {
        const p = points[i - 1];
        const q = points[i];
        if (proj.jump(p[0] * RAD, q[0] * RAD)) continue;
        proj.place(p[0] * RAD, p[1] * RAD, 0.0055, tmp, 0);
        proj.place(q[0] * RAD, q[1] * RAD, 0.0055, tmp, 3);
        dashes.push(...tmp);
      }
    }
    if (dashes.length) {
      this.group.add(fatLines(dashes, '#10141c', 4.5, proj, resolution));
      this.group.add(fatLines(dashes, CLOSED_ROAD_COLOR, 2.5, proj, resolution));
    }
  }

  clear(): void {
    clear(this.group);
  }

  setResolution(resolution: THREE.Vector2): void {
    for (const child of this.group.children) ((child as LineSegments2).material as LineMaterial).resolution.copy(resolution);
  }
}
