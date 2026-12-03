// Lettering a name along a line: a river's along its course, a range's along
// its crest. The line is put on screen, the name is centred on the middle of
// it, and every letter gets its place and its turn. Free of rendering, so it
// can be tested.

import { arc } from './measure';

const RAD = Math.PI / 180;

type Point = [number, number];

/** One letter: the middle of it in canvas pixels, and how far it is turned, in radians, clockwise on screen. */
export interface Glyph {
  x: number;
  y: number;
  angle: number;
}

export interface Box {
  x: number;
  y: number;
  w: number;
  h: number;
}

/** A name laid along its line. */
export interface NameLine {
  /** One per letter, in reading order. */
  glyphs: Glyph[];
  /** The box around the whole name. */
  box: Box;
  /** Smaller boxes that follow the name, a few letters each: a slanted name covers far less than its whole box. */
  parts: Box[];
  /** True when the name reads against the direction the line was given in. */
  reversed: boolean;
}

export interface NameOptions {
  /** The height of a line of this text, in pixels. */
  height?: number;
  /** Which way the name read last time. A line that stands nearly upright keeps that, so the name does not flip back and forth as the view turns. */
  was?: boolean;
}

/** How much shorter than the name the straight line between its ends may be: a line that winds more is not lettered. */
const MIN_CHORD = 0.6;
/** How far one letter may be turned against the one before it, in radians. */
const MAX_TURN = 0.9;
/** Below this share of sideways run the line counts as upright, and the name keeps the way it read. */
const UPRIGHT = 0.2;
/** How many letters share one of the smaller boxes. */
const PART = 3;

/**
 * The point half way along a line over the planet, as a place in its list of
 * vertices: 2.5 lies midway between the third vertex and the fourth. The line
 * is [lon, lat] in degrees.
 */
export function pathMiddle(path: Point[]): number {
  const lengths: number[] = [];
  let total = 0;
  for (let i = 1; i < path.length; i++) {
    const d = arc(path[i - 1][0], path[i - 1][1], path[i][0], path[i][1]);
    lengths.push(d);
    total += d;
  }
  if (!(total > 0)) return Math.max(0, (path.length - 1) / 2);
  let run = 0;
  for (let i = 0; i < lengths.length; i++) {
    if (run + lengths[i] >= total / 2) return i + (lengths[i] > 0 ? (total / 2 - run) / lengths[i] : 0);
    run += lengths[i];
  }
  return path.length - 1;
}

/**
 * Letters a name along a line.
 *
 * path is the line as [lon, lat] in degrees and middle the place of its
 * middle, from pathMiddle(). advances are the widths of the letters, in
 * pixels. project gives a point's place in canvas pixels (lon/lat in
 * radians), or null when it is out of sight; jump says whether the stretch
 * between two longitudes would cross the edge of a flat map.
 *
 * The name is centred on the middle of the line and reads left to right, so
 * it is never upside down. Null when it does not fit: when the part of the
 * line it needs is out of sight or cut by the map's edge, when the line is
 * too short on screen, or when it winds too much to read along.
 */
export function nameAlong(
  path: Point[],
  middle: number,
  advances: number[],
  project: (lon: number, lat: number) => Point | null,
  jump: (lonA: number, lonB: number) => boolean = () => false,
  options: NameOptions = {},
): NameLine | null {
  const n = path.length;
  const need = advances.reduce((sum, a) => sum + a, 0);
  if (n < 2 || !(need > 0)) return null;
  const at = (i: number) => project(path[i][0] * RAD, path[i][1] * RAD);
  const cut = (i: number, j: number) => jump(path[i][0] * RAD, path[j][0] * RAD);

  const i0 = Math.min(Math.max(Math.floor(middle), 0), n - 2);
  const f = Math.min(Math.max(middle - i0, 0), 1);
  const a = at(i0);
  const b = at(i0 + 1);
  if (!a || !b || cut(i0, i0 + 1)) return null;
  const mid: Point = [a[0] + (b[0] - a[0]) * f, a[1] + (b[1] - a[1]) * f];

  // From the middle outward, one way and then the other, only as far as the name reaches.
  const walk = (first: Point, start: number, step: 1 | -1): { points: Point[]; length: number } | null => {
    const points = [first];
    let length = Math.hypot(first[0] - mid[0], first[1] - mid[1]);
    let last = first;
    for (let i = start + step; length < need / 2; i += step) {
      if (i < 0 || i >= n || cut(i - step, i)) return null;
      const p = at(i);
      if (!p) return null;
      length += Math.hypot(p[0] - last[0], p[1] - last[1]);
      points.push(p);
      last = p;
    }
    return { points, length };
  };
  const ahead = walk(b, i0 + 1, 1);
  const behind = ahead && walk(a, i0, -1);
  if (!ahead || !behind) return null;

  let line: Point[] = [...behind.points.reverse(), mid, ...ahead.points];
  let start = behind.length - need / 2;
  const run = measured(line);
  const from = run.at(start);
  const to = run.at(start + need);
  const chord = Math.hypot(to[0] - from[0], to[1] - from[1]);
  if (chord < MIN_CHORD * need) return null;
  let reversed = to[0] < from[0];
  if (options.was !== undefined && Math.abs(to[0] - from[0]) < UPRIGHT * chord) reversed = options.was;
  if (reversed) {
    line = line.reverse();
    start = ahead.length - need / 2;
  }

  const along = reversed ? measured(line) : run;
  const glyphs: Glyph[] = [];
  let s = start;
  for (const width of advances) {
    const p = along.at(s);
    const q = along.at(s + width);
    const before = glyphs[glyphs.length - 1];
    const angle = q[0] !== p[0] || q[1] !== p[1] ? Math.atan2(q[1] - p[1], q[0] - p[0]) : (before?.angle ?? 0);
    if (before) {
      const turn = Math.abs(Math.atan2(Math.sin(angle - before.angle), Math.cos(angle - before.angle)));
      if (turn > MAX_TURN) return null;
    }
    glyphs.push({ x: (p[0] + q[0]) / 2, y: (p[1] + q[1]) / 2, angle });
    s += width;
  }

  const pad = (options.height ?? 14) / 2;
  const around = (some: Glyph[]): Box => {
    let x0 = Infinity;
    let y0 = Infinity;
    let x1 = -Infinity;
    let y1 = -Infinity;
    for (const g of some) {
      x0 = Math.min(x0, g.x);
      y0 = Math.min(y0, g.y);
      x1 = Math.max(x1, g.x);
      y1 = Math.max(y1, g.y);
    }
    return { x: x0 - pad, y: y0 - pad, w: x1 - x0 + 2 * pad, h: y1 - y0 + 2 * pad };
  };
  const parts: Box[] = [];
  for (let k = 0; k < glyphs.length; k += PART) parts.push(around(glyphs.slice(k, k + PART)));
  return { glyphs, box: around(glyphs), parts, reversed };
}

/** A line on screen that can be asked for the point a given length along it. Asked for lengths in rising order it does not start over. */
function measured(line: Point[]): { at(s: number): Point } {
  const sums = [0];
  for (let i = 1; i < line.length; i++) sums.push(sums[i - 1] + Math.hypot(line[i][0] - line[i - 1][0], line[i][1] - line[i - 1][1]));
  const last = line.length - 1;
  let i = 1;
  return {
    at(s) {
      if (s <= 0) return line[0];
      if (s >= sums[last]) return line[last];
      if (sums[i - 1] > s) i = 1;
      while (i < last && sums[i] < s) i++;
      const span = sums[i] - sums[i - 1];
      const t = span > 0 ? (s - sums[i - 1]) / span : 0;
      return [line[i - 1][0] + (line[i][0] - line[i - 1][0]) * t, line[i - 1][1] + (line[i][1] - line[i - 1][1]) * t];
    },
  };
}
