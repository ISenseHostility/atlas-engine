// Hand edits: names given by hand and capitals put or moved by hand. They
// travel as one setting, "edits", a line of JSON that is part of the recipe
// and the link. This reads and writes that line, changes it one edit at a
// time, and says what each edit is. Free of rendering, so it can be tested.

import { arc } from './measure';
import { formatPosition } from './ui/probe';

/** A capital put somewhere by hand. With from it moves the generated capital nearest that point; without, it is a new one. Degrees. */
export interface CapitalEdit {
  lon: number;
  lat: number;
  from?: [number, number];
}

export interface Edits {
  /** New names, by the key of the thing renamed. */
  names: Record<string, string>;
  capitals: CapitalEdit[];
}

/** The longest name the server keeps. */
export const NAME_LIMIT = 40;

/** How close, in degrees, a point must lie to count as the same spot: the server keeps three decimals. */
const SAME_SPOT = 0.002;
/** How far from where it was asked for a capital may have landed: the server puts it on the nearest land within a few cells. */
const PIN_REACH = 6;
/** The same for a capital the server does not mark as put by hand. */
const NEAR_REACH = 1;

const RAD = Math.PI / 180;
const real = (v: unknown): v is number => typeof v === 'number' && Number.isFinite(v);
/** Three decimals, and no negative zero. */
const round3 = (v: number) => Math.round(v * 1000) / 1000 || 0;
const wrapLon = (lon: number) => ((((lon + 180) % 360) + 360) % 360) - 180;
const clampLat = (lat: number) => Math.max(-90, Math.min(90, lat));
const spot = (lon: number, lat: number): [number, number] => [round3(wrapLon(lon)), round3(clampLat(lat))];
/** The angle between two points, in degrees. */
const apart = (lonA: number, latA: number, lonB: number, latB: number) => arc(lonA, latA, lonB, latB) / RAD;

export const noEdits = (): Edits => ({ names: {}, capitals: [] });

export const isEmpty = (edits: Edits): boolean => Object.keys(edits.names).length === 0 && edits.capitals.length === 0;

/** A name as it is kept: trimmed, and no longer than 40 characters. */
export function cleanName(typed: string): string {
  return Array.from(typed.replace(/\s+/g, ' ').trim()).slice(0, NAME_LIMIT).join('').trim();
}

/** Reads the setting. Anything that is not edits, in whole or in part, is left out; text that cannot be read gives no edits. */
export function parseEdits(text: unknown): Edits {
  const edits = noEdits();
  if (typeof text !== 'string' || text.trim() === '') return edits;
  let raw: unknown;
  try {
    raw = JSON.parse(text);
  } catch {
    return edits;
  }
  if (!raw || typeof raw !== 'object' || Array.isArray(raw)) return edits;
  const { names, capitals } = raw as { names?: unknown; capitals?: unknown };
  if (names && typeof names === 'object' && !Array.isArray(names)) {
    const kept: [string, string][] = [];
    for (const [key, value] of Object.entries(names)) {
      const name = typeof value === 'string' ? cleanName(value) : '';
      if (key !== '' && name !== '') kept.push([key, name]);
    }
    edits.names = Object.fromEntries(kept);
  }
  if (Array.isArray(capitals)) {
    for (const c of capitals as unknown[]) {
      if (!c || typeof c !== 'object') continue;
      const { lon, lat, from } = c as { lon?: unknown; lat?: unknown; from?: unknown };
      if (!real(lon) || !real(lat)) continue;
      const [x, y] = spot(lon, lat);
      const origin = Array.isArray(from) && from.length === 2 && real(from[0]) && real(from[1]) ? spot(from[0], from[1]) : null;
      edits.capitals.push(origin ? { lon: x, lat: y, from: origin } : { lon: x, lat: y });
    }
  }
  return edits;
}

/** Writes the setting: names by key in order, then the capitals in the order they were made. No edits is the empty text. */
export function serialiseEdits(edits: Edits): string {
  if (isEmpty(edits)) return '';
  const out: { names?: Record<string, string>; capitals?: CapitalEdit[] } = {};
  const keys = Object.keys(edits.names).sort();
  if (keys.length) out.names = Object.fromEntries(keys.map((key) => [key, edits.names[key]]));
  if (edits.capitals.length) out.capitals = edits.capitals.map((c) => (c.from ? { lon: c.lon, lat: c.lat, from: c.from } : { lon: c.lon, lat: c.lat }));
  return JSON.stringify(out);
}

/** Names a thing by hand. An empty name takes the hand-given one away again, back to the generated name. */
export function rename(edits: Edits, key: string, typed: string): Edits {
  const name = cleanName(typed);
  const names = Object.fromEntries(Object.entries(edits.names).filter(([k]) => k !== key));
  if (name !== '' && key !== '') names[key] = name;
  return { names, capitals: edits.capitals };
}

/** Puts a new capital at a point. Degrees. */
export function addCapital(edits: Edits, lon: number, lat: number): Edits {
  const [x, y] = spot(lon, lat);
  return { names: edits.names, capitals: [...edits.capitals, { lon: x, lat: y }] };
}

/** A capital as the manifest gives it: where it stands, and whether it was put there by hand. Degrees. */
export interface CapitalNow {
  lon: number;
  lat: number;
  pinned?: boolean;
}

/** The edit that put a capital where it stands, or that is still waiting to move it; -1 when it stands where it was generated. */
export function capitalEdit(edits: Edits, capital: CapitalNow): number {
  // A move that has not run yet, or that the server left out, still names the capital by where it stands.
  const waiting = edits.capitals.findIndex((c) => c.from && apart(c.from[0], c.from[1], capital.lon, capital.lat) <= SAME_SPOT);
  if (waiting >= 0) return waiting;
  let best = -1;
  let nearest = capital.pinned ? PIN_REACH : NEAR_REACH;
  edits.capitals.forEach((c, k) => {
    const d = apart(c.lon, c.lat, capital.lon, capital.lat);
    if (d <= nearest) {
      nearest = d;
      best = k;
    }
  });
  return best;
}

/**
 * Moves a capital to a point. There is one edit per capital: a capital that
 * was moved before keeps the place it came from, and one that was put by hand
 * is simply put somewhere else.
 */
export function moveCapital(edits: Edits, capital: CapitalNow, lon: number, lat: number): Edits {
  const [x, y] = spot(lon, lat);
  const k = capitalEdit(edits, capital);
  if (k < 0) return { names: edits.names, capitals: [...edits.capitals, { lon: x, lat: y, from: spot(capital.lon, capital.lat) }] };
  const old = edits.capitals[k];
  const moved: CapitalEdit = old.from ? { lon: x, lat: y, from: old.from } : { lon: x, lat: y };
  return { names: edits.names, capitals: edits.capitals.map((c, i) => (i === k ? moved : c)) };
}

/** Takes one capital edit away, by its place in the list. */
export function removeCapital(edits: Edits, index: number): Edits {
  return { names: edits.names, capitals: edits.capitals.filter((_, k) => k !== index) };
}

/** Something on the planet that has a name: what it is and what it is called now. */
export interface Thing {
  /** "Country", "Capital of Monora", "River". */
  kind: string;
  name: string;
}

/** What is known of the planet when the edits are described. Anything may be missing. */
export interface EditWorld {
  /** Everything with a name, by its key. */
  things?: Map<string, Thing>;
  /** The countries, for their capitals. */
  capitals?: (CapitalNow & { name: string })[];
  /** The names things had before they were renamed here, by key. */
  before?: Record<string, string>;
}

/** One line of the list of edits, and what undoing it leaves. */
export interface EditLine {
  text: string;
  /** For the undo button: "Undo the rename of Monora". */
  undo: string;
  without: Edits;
}

/** The list of edits in plain words: the renames by key, then the capitals in the order they were made. */
export function describeEdits(edits: Edits, world: EditWorld = {}): EditLine[] {
  const lines: EditLine[] = [];
  for (const key of Object.keys(edits.names).sort()) {
    const name = edits.names[key];
    const thing = world.things?.get(key);
    const before = world.before?.[key] ?? (thing && thing.name !== name ? thing.name : '');
    let text: string;
    if (before && before !== name) text = `${before} → ${name}`;
    else if (thing) text = `${thing.kind} renamed to ${name}`;
    else text = `${name} · not on this world`;
    lines.push({ text, undo: `Undo the rename to ${name}`, without: rename(edits, key, '') });
  }
  edits.capitals.forEach((c, k) => {
    const where = formatPosition(c.lon * RAD, c.lat * RAD);
    let text = `New capital at ${where}`;
    if (c.from) {
      const country = movedCountry(c, world.capitals ?? []);
      text = country ? `Capital of ${country} moved` : `Capital moved to ${where}`;
    }
    lines.push({ text, undo: c.from ? 'Undo this move' : 'Take this capital away', without: removeCapital(edits, k) });
  });
  return lines;
}

/** The name of the country whose capital a move is about, or '' when no capital answers to it. */
function movedCountry(move: CapitalEdit, capitals: (CapitalNow & { name: string })[]): string {
  const from = move.from!;
  const waiting = capitals.find((c) => apart(from[0], from[1], c.lon, c.lat) <= SAME_SPOT);
  if (waiting) return waiting.name;
  let best = '';
  let nearest = Infinity;
  for (const c of capitals) {
    const d = apart(move.lon, move.lat, c.lon, c.lat);
    if (d <= (c.pinned ? PIN_REACH : NEAR_REACH) && d < nearest) {
      nearest = d;
      best = c.name;
    }
  }
  return best;
}
