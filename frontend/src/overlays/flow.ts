import * as THREE from 'three';
import type { Layer } from '../textures';
import { sampleVector } from '../textures';
import type { Projector } from './projector';

const RAD = Math.PI / 180;
const TAIL = 7; // positions remembered per particle
const COUNT = 3200;

/**
 * Wind or current overlay. Two styles: a grid of arrow glyphs, or particles
 * advected through the velocity texture, each drawing a short fading streak.
 */
export class FlowOverlay {
  readonly group = new THREE.Group();
  private color: THREE.Color;
  private arrows: THREE.LineSegments | null = null;
  private streaks: THREE.LineSegments | null = null;
  private lon = new Float32Array(COUNT * TAIL);
  private lat = new Float32Array(COUNT * TAIL);
  private age = new Float32Array(COUNT);
  private layer: Layer | null = null;
  private proj: Projector | null = null;

  /** color tells wind from water when both are drawn. */
  constructor(color: string) {
    this.color = new THREE.Color(color);
  }

  clear(): void {
    for (const obj of [this.arrows, this.streaks]) {
      if (!obj) continue;
      this.group.remove(obj);
      obj.geometry.dispose();
      (obj.material as THREE.Material).dispose();
    }
    this.arrows = this.streaks = null;
    this.layer = null;
  }

  /** An arrow glyph every few degrees, spaced evenly on the sphere. */
  buildArrows(layer: Layer, proj: Projector): void {
    this.clear();
    const positions: number[] = [];
    const tmp = [0, 0, 0, 0, 0, 0];
    const segment = (lonA: number, latA: number, lonB: number, latB: number) => {
      if (proj.jump(lonA, lonB)) return;
      proj.place(lonA, latA, 0.006, tmp, 0);
      proj.place(lonB, latB, 0.006, tmp, 3);
      positions.push(...tmp);
    };
    const step = 5;
    for (let latD = -80; latD <= 80; latD += step) {
      const lat = latD * RAD;
      const n = Math.max(1, Math.round((360 / step) * Math.cos(lat)));
      for (let i = 0; i < n; i++) {
        const lon = (-180 + (360 * (i + 0.5)) / n) * RAD;
        const [e, nn] = sampleVector(layer, lon, lat);
        const speed = Math.hypot(e, nn);
        if (speed < 0.03) continue;
        const len = step * RAD * 0.85 * Math.min(1, 0.35 + speed * 1.6);
        const de = ((e / speed) * len) / Math.cos(lat);
        const dn = (nn / speed) * len;
        const tipLon = lon + de / 2;
        const tipLat = lat + dn / 2;
        segment(lon - de / 2, lat - dn / 2, tipLon, tipLat);
        const heading = Math.atan2(dn, de * Math.cos(lat));
        for (const side of [-1, 1]) {
          const a = heading + Math.PI + side * 0.5;
          segment(tipLon, tipLat, tipLon + (0.35 * len * Math.cos(a)) / Math.cos(tipLat), tipLat + 0.35 * len * Math.sin(a));
        }
      }
    }
    const geometry = new THREE.BufferGeometry();
    geometry.setAttribute('position', new THREE.Float32BufferAttribute(positions, 3));
    const material = new THREE.LineBasicMaterial({ color: this.color, transparent: true, opacity: 0.8, depthTest: proj.depth, depthWrite: false });
    this.arrows = new THREE.LineSegments(geometry, material);
    this.arrows.frustumCulled = false;
    this.group.add(this.arrows);
  }

  private respawn(p: number): void {
    const lon = (Math.random() * 2 - 1) * Math.PI;
    const lat = Math.asin(Math.random() * 2 - 1) * 0.98; // uniform on the sphere
    for (let k = 0; k < TAIL; k++) {
      this.lon[p * TAIL + k] = lon;
      this.lat[p * TAIL + k] = lat;
    }
    this.age[p] = Math.random() * 90;
  }

  buildParticles(layer: Layer, proj: Projector): void {
    this.clear();
    this.layer = layer;
    this.proj = proj;
    for (let p = 0; p < COUNT; p++) this.respawn(p);
    const segments = COUNT * (TAIL - 1);
    const geometry = new THREE.BufferGeometry();
    geometry.setAttribute('position', new THREE.BufferAttribute(new Float32Array(segments * 6), 3));
    const colors = new Float32Array(segments * 6);
    for (let p = 0; p < COUNT; p++) {
      for (let k = 0; k < TAIL - 1; k++) {
        // Newest end bright, oldest end dark: additive blending fades the tail.
        const head = 1 - k / (TAIL - 1);
        const tail = 1 - (k + 1) / (TAIL - 1);
        const i = (p * (TAIL - 1) + k) * 6;
        colors.fill(head * 0.9, i, i + 3);
        colors.fill(tail * 0.9, i + 3, i + 6);
      }
    }
    geometry.setAttribute('color', new THREE.BufferAttribute(colors, 3));
    const material = new THREE.LineBasicMaterial({ color: this.color, vertexColors: true, transparent: true, blending: THREE.AdditiveBlending, depthTest: proj.depth, depthWrite: false });
    this.streaks = new THREE.LineSegments(geometry, material);
    this.streaks.frustumCulled = false;
    this.group.add(this.streaks);
  }

  /** Advances the particles one frame. Call from the render loop. */
  update(): void {
    if (!this.streaks || !this.layer || !this.proj) return;
    const { lon, lat, age, layer, proj } = this;
    const positions = (this.streaks.geometry.getAttribute('position') as THREE.BufferAttribute).array as Float32Array;
    const step = 0.012;
    for (let p = 0; p < COUNT; p++) {
      const base = p * TAIL;
      const [e, n] = sampleVector(layer, lon[base], lat[base]);
      const speed = Math.hypot(e, n);
      if ((age[p] += 1) > 110 || speed < 0.02 || Math.abs(lat[base]) > 1.5) {
        this.respawn(p);
      } else {
        lon.copyWithin(base + 1, base, base + TAIL - 1);
        lat.copyWithin(base + 1, base, base + TAIL - 1);
        let next = lon[base] + (e * step) / Math.max(0.05, Math.cos(lat[base]));
        if (next > Math.PI) next -= 2 * Math.PI;
        if (next < -Math.PI) next += 2 * Math.PI;
        lon[base] = next;
        lat[base] += n * step;
      }
      for (let k = 0; k < TAIL - 1; k++) {
        const i = (p * (TAIL - 1) + k) * 6;
        const a = base + k;
        const b = base + k + 1;
        if (proj.jump(lon[a], lon[b]) || Math.abs(lon[a] - lon[b]) > Math.PI) {
          positions.fill(0, i, i + 6);
          continue;
        }
        proj.place(lon[a], lat[a], 0.005, positions, i);
        proj.place(lon[b], lat[b], 0.005, positions, i + 3);
      }
    }
    this.streaks.geometry.getAttribute('position').needsUpdate = true;
  }
}
