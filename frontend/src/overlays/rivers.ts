import * as THREE from 'three';
import { LineMaterial } from 'three/examples/jsm/lines/LineMaterial.js';
import { LineSegments2 } from 'three/examples/jsm/lines/LineSegments2.js';
import { LineSegmentsGeometry } from 'three/examples/jsm/lines/LineSegmentsGeometry.js';
import type { CityRow, CountryRow, PlateRow, River, Road } from '../api/client';
import { capitalRing } from '../countries';
import type { Projector } from './projector';

const RAD = Math.PI / 180;

function clear(group: THREE.Group): void {
  for (const child of [...group.children]) {
    group.remove(child);
    const mesh = child as LineSegments2;
    mesh.geometry?.dispose();
    (mesh.material as THREE.Material | undefined)?.dispose();
  }
}

function fatLines(positions: number[], color: string, width: number, proj: Projector, resolution: THREE.Vector2): LineSegments2 {
  const geometry = new LineSegmentsGeometry();
  geometry.setPositions(positions);
  const material = new LineMaterial({ color, linewidth: width, depthTest: proj.depth, depthWrite: false, transparent: true, opacity: 0.92 });
  material.resolution.copy(resolution);
  const lines = new LineSegments2(geometry, material);
  lines.frustumCulled = false;
  return lines;
}

/** Rivers as fat lines, width from Strahler order. */
export class RiverOverlay {
  readonly group = new THREE.Group();

  build(rivers: River[], proj: Projector, resolution: THREE.Vector2): void {
    clear(this.group);
    const byOrder = new Map<number, number[]>();
    const a = [0, 0, 0];
    const b = [0, 0, 0];
    for (const river of rivers) {
      let positions = byOrder.get(river.order);
      if (!positions) byOrder.set(river.order, (positions = []));
      for (let i = 1; i < river.points.length; i++) {
        const p = river.points[i - 1];
        const q = river.points[i];
        if (proj.jump(p[0] * RAD, q[0] * RAD)) continue; // split at the map's edge
        proj.place(p[0] * RAD, p[1] * RAD, 0.0025, a, 0);
        proj.place(q[0] * RAD, q[1] * RAD, 0.0025, b, 0);
        positions.push(a[0], a[1], a[2], b[0], b[1], b[2]);
      }
    }
    for (const [order, positions] of byOrder) {
      if (positions.length) this.group.add(fatLines(positions, '#2c6fb5', 0.7 + 0.75 * order, proj, resolution));
    }
  }

  clear(): void {
    clear(this.group);
  }

  setResolution(resolution: THREE.Vector2): void {
    for (const child of this.group.children) ((child as LineSegments2).material as LineMaterial).resolution.copy(resolution);
  }
}

/** Roads between towns: a dark casing under a pale line, so they read on any layer. */
export class RoadOverlay {
  readonly group = new THREE.Group();

  build(roads: Road[], proj: Projector, resolution: THREE.Vector2): void {
    clear(this.group);
    const positions: number[] = [];
    const tmp = [0, 0, 0, 0, 0, 0];
    for (const road of roads) {
      for (let i = 1; i < road.points.length; i++) {
        const p = road.points[i - 1];
        const q = road.points[i];
        if (proj.jump(p[0] * RAD, q[0] * RAD)) continue; // split at the map's edge
        proj.place(p[0] * RAD, p[1] * RAD, 0.0045, tmp, 0);
        proj.place(q[0] * RAD, q[1] * RAD, 0.0045, tmp, 3);
        positions.push(...tmp);
      }
    }
    if (!positions.length) return;
    this.group.add(fatLines(positions, '#24180f', 2.8, proj, resolution), fatLines(positions, '#ecc98e', 1.2, proj, resolution));
  }

  clear(): void {
    clear(this.group);
  }

  setResolution(resolution: THREE.Vector2): void {
    for (const child of this.group.children) ((child as LineSegments2).material as LineMaterial).resolution.copy(resolution);
  }
}

/** A ring at each country's capital and a smaller one at each city: a dark outline under a pale line, so they read on any layer. */
export class CapitalOverlay {
  readonly group = new THREE.Group();

  build(rows: CountryRow[], cities: CityRow[], proj: Projector, resolution: THREE.Vector2): void {
    clear(this.group);
    this.rings(rows, 0.5, 4.2, 2, proj, resolution);
    this.rings(cities, 0.22, 3, 1.3, proj, resolution);
  }

  private rings(places: { lon: number; lat: number }[], radiusDeg: number, outline: number, line: number, proj: Projector, resolution: THREE.Vector2): void {
    const positions: number[] = [];
    const tmp = [0, 0, 0, 0, 0, 0];
    for (const row of places) {
      const ring = capitalRing(row.lon, row.lat, radiusDeg);
      for (let i = 1; i < ring.length; i++) {
        const [lonA, latA] = ring[i - 1];
        const [lonB, latB] = ring[i];
        if (proj.jump(lonA, lonB)) continue; // split at the map's edge
        proj.place(lonA, latA, 0.012, tmp, 0);
        proj.place(lonB, latB, 0.012, tmp, 3);
        positions.push(...tmp);
      }
    }
    if (!positions.length) return;
    this.group.add(fatLines(positions, '#10131a', outline, proj, resolution), fatLines(positions, '#fff4d8', line, proj, resolution));
  }

  clear(): void {
    clear(this.group);
  }

  setResolution(resolution: THREE.Vector2): void {
    for (const child of this.group.children) ((child as LineSegments2).material as LineMaterial).resolution.copy(resolution);
  }
}

/** Plate debug: a velocity arrow at each plate's centroid. */
export class PlateOverlay {
  readonly group = new THREE.Group();

  build(plates: PlateRow[], proj: Projector, resolution: THREE.Vector2): void {
    clear(this.group);
    const positions: number[] = [];
    const tmp = [0, 0, 0, 0, 0, 0];
    const segment = (lonA: number, latA: number, lonB: number, latB: number) => {
      if (proj.jump(lonA, lonB)) return;
      proj.place(lonA, latA, 0.012, tmp, 0);
      proj.place(lonB, latB, 0.012, tmp, 3);
      positions.push(...tmp);
    };
    for (const plate of plates) {
      if (!plate.alive || plate.cells === 0) continue;
      const lon = plate.lon * RAD;
      const lat = Math.max(-80, Math.min(80, plate.lat)) * RAD;
      // 1 cm/yr draws as 1.6° of arc.
      const k = 1.6 * RAD;
      const de = (plate.velEast * k) / Math.cos(lat);
      const dn = plate.velNorth * k;
      const tipLon = lon + de;
      const tipLat = Math.max(-1.5, Math.min(1.5, lat + dn));
      segment(lon, lat, tipLon, tipLat);
      // Arrow head: two short strokes angled back from the tip.
      const heading = Math.atan2(dn, de * Math.cos(lat));
      const size = Math.min(0.06, 0.35 * Math.hypot(de * Math.cos(lat), dn));
      for (const side of [-1, 1]) {
        const angle = heading + Math.PI + side * 0.45;
        segment(tipLon, tipLat, tipLon + (size * Math.cos(angle)) / Math.cos(tipLat), tipLat + size * Math.sin(angle));
      }
    }
    if (positions.length) this.group.add(fatLines(positions, '#fff4d8', 2.2, proj, resolution));
  }

  clear(): void {
    clear(this.group);
  }

  setResolution(resolution: THREE.Vector2): void {
    for (const child of this.group.children) ((child as LineSegments2).material as LineMaterial).resolution.copy(resolution);
  }
}
