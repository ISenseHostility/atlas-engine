// The Sculpt tool's drawing: a sketch of where the land should be, on a
// 180 × 90 grid of 2° cells, and brush strokes that raise ground, lower it or
// pile up mountains. Both are written into the recipe as the server reads
// them (see backend/internal/sculpt). Free of rendering, so it can be tested.

export const SKETCH_W = 180;
export const SKETCH_H = 90;
const CELL = 2;
const PREFIX = 's1:';

export type BrushKind = 'raise' | 'lower' | 'mountains';
export type Tool = 'land' | 'sea' | BrushKind;

/** One brush stroke: a kind, how far it reaches (degrees), how many metres, and its path (lon°, lat°). */
export interface Stroke {
  k: BrushKind;
  r: number;
  s: number;
  p: [number, number][];
}

/** The degrees of the middle of a cell. */
export const cellLon = (col: number): number => -180 + CELL * (col + 0.5);
export const cellLat = (row: number): number => 90 - CELL * (row + 0.5);

const RAD = Math.PI / 180;

/** The angle between two points, degrees. */
export function arcDeg(lonA: number, latA: number, lonB: number, latB: number): number {
  const a = Math.sin(((latB - latA) * RAD) / 2) ** 2 + Math.cos(latA * RAD) * Math.cos(latB * RAD) * Math.sin(((lonB - lonA) * RAD) / 2) ** 2;
  return (2 * Math.asin(Math.min(1, Math.sqrt(a)))) / RAD;
}

export class Sketch {
  land = new Uint8Array(SKETCH_W * SKETCH_H);

  /** Reads sketch text; anything that does not read as one is an empty sketch. */
  static parse(text: string): Sketch {
    const s = new Sketch();
    if (!text?.startsWith(PREFIX)) return s;
    let at = 0;
    let land = 0;
    for (const part of text.slice(PREFIX.length).split('.')) {
      if (!part) continue;
      const n = parseInt(part, 36);
      if (!Number.isFinite(n) || n < 0 || at + n > s.land.length) return new Sketch();
      s.land.fill(land, at, at + n);
      at += n;
      land ^= 1;
    }
    return s;
  }

  /** The sketch as the recipe holds it: runs of sea and land in base 36; '' for all sea. */
  text(): string {
    if (!this.land.some((v) => v)) return '';
    const runs: string[] = [];
    let run = 0;
    let land = 0;
    for (const v of this.land) {
      if (v !== land) {
        runs.push(run.toString(36));
        run = 0;
        land = v;
      }
      run++;
    }
    runs.push(run.toString(36));
    return PREFIX + runs.join('.');
  }

  get empty(): boolean {
    return !this.land.some((v) => v);
  }

  /** Sets every cell within radius degrees of a point to land or sea. Returns whether anything changed. */
  paint(lon: number, lat: number, radius: number, land: boolean): boolean {
    const v = land ? 1 : 0;
    let changed = false;
    const rows = Math.ceil(radius / CELL) + 1;
    const row0 = Math.floor((90 - lat) / CELL);
    for (let row = Math.max(0, row0 - rows); row <= Math.min(SKETCH_H - 1, row0 + rows); row++) {
      const la = cellLat(row);
      for (let col = 0; col < SKETCH_W; col++) {
        const i = row * SKETCH_W + col;
        if (this.land[i] === v) continue;
        if (arcDeg(lon, lat, cellLon(col), la) <= radius) {
          this.land[i] = v;
          changed = true;
        }
      }
    }
    return changed;
  }

  /** Fills the sketch from a world: land where isLand says so at the middle of each cell. */
  copy(isLand: (lon: number, lat: number) => boolean): void {
    for (let row = 0; row < SKETCH_H; row++) {
      for (let col = 0; col < SKETCH_W; col++) this.land[row * SKETCH_W + col] = isLand(cellLon(col), cellLat(row)) ? 1 : 0;
    }
  }

  /** The share of the globe's area it makes land. */
  landFrac(): number {
    let land = 0;
    let all = 0;
    for (let row = 0; row < SKETCH_H; row++) {
      const w = Math.cos(cellLat(row) * RAD);
      for (let col = 0; col < SKETCH_W; col++) {
        all += w;
        if (this.land[row * SKETCH_W + col]) land += w;
      }
    }
    return land / all;
  }

  /** The drawn coast: the cell edges between land and sea, as lon°/lat° segments. */
  coast(): [number, number, number, number][] {
    const out: [number, number, number, number][] = [];
    const at = (row: number, col: number) => this.land[row * SKETCH_W + (((col % SKETCH_W) + SKETCH_W) % SKETCH_W)];
    for (let row = 0; row < SKETCH_H; row++) {
      const top = 90 - CELL * row;
      for (let col = 0; col < SKETCH_W; col++) {
        const left = -180 + CELL * col;
        const v = at(row, col);
        if (v !== at(row, col + 1)) out.push([left + CELL, top, left + CELL, top - CELL]);
        if (row + 1 < SKETCH_H && v !== at(row + 1, col)) out.push([left, top - CELL, left + CELL, top - CELL]);
      }
    }
    return out;
  }
}

const round1 = (v: number) => Math.round(v * 10) / 10;

/** Reads the strokes of a recipe; [] for none or text that does not read. */
export function parseStrokes(text: string): Stroke[] {
  if (!text) return [];
  try {
    const raw = JSON.parse(text) as Stroke[];
    return Array.isArray(raw) ? raw.filter((s) => s && ['raise', 'lower', 'mountains'].includes(s.k) && Array.isArray(s.p) && s.p.length > 0) : [];
  } catch {
    return [];
  }
}

/** The strokes as the recipe holds them; '' for none. */
export function strokesText(strokes: Stroke[]): string {
  if (!strokes.length) return '';
  return JSON.stringify(strokes.map((s) => ({ k: s.k, r: round1(s.r), s: Math.round(s.s), p: s.p.map(([lon, lat]) => [round1(lon), round1(lat)]) })));
}

/** Adds a point to a stroke's path if it lies far enough from the last one. */
export function extend(stroke: Stroke, lon: number, lat: number): boolean {
  const last = stroke.p[stroke.p.length - 1];
  if (last && arcDeg(last[0], last[1], lon, lat) < Math.max(0.4, stroke.r / 4)) return false;
  stroke.p.push([lon, lat]);
  return true;
}

/** What each tool does by default: metres, for the brushes. */
export const STRENGTH: Record<BrushKind, number> = { raise: 900, lower: 900, mountains: 3200 };
export const STROKE_COLOR: Record<BrushKind, string> = { raise: '#f0c060', lower: '#4aa3ff', mountains: '#ff6f4f' };
