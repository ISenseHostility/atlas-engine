// Notes and pins: places the user marks on the planet, each with a title and
// a few lines. They travel as one text setting, "notes", which no stage
// reads: writing one draws nothing again. Free of rendering, so it can be
// tested.

import type { MapLabel } from './countries';
import { cleanName } from './edits';
import type { Found } from './search';

export const NOTE_ICONS = ['pin', 'star', 'flag', 'skull', 'question'] as const;
export type NoteIcon = (typeof NOTE_ICONS)[number];

/** The mark written before a note's title on the map. \uFE0E asks for the plain glyph. */
export const NOTE_MARK: Record<NoteIcon, string> = { pin: '◉', star: '★', flag: '\u2691\uFE0E', skull: '\u2620\uFE0E', question: '?' };
export const NOTE_ICON_WORD: Record<NoteIcon, string> = { pin: 'Pin', star: 'Star', flag: 'Flag', skull: 'Danger', question: 'Question' };

export const NOTE_LIMIT = 100;
export const NOTE_TEXT_LIMIT = 400;
/** The colour notes are ringed in. */
export const NOTE_COLOR = '#ff8fc7';

/** One pin. Degrees, three decimals. */
export interface Note {
  lon: number;
  lat: number;
  title: string;
  text?: string;
  icon?: NoteIcon;
}

const round3 = (v: number): number => Math.round(v * 1000) / 1000 || 0;

function place(lon: number, lat: number): [number, number] {
  let x = round3(((((lon + 180) % 360) + 360) % 360) - 180);
  if (x >= 180) x -= 360;
  return [x, round3(Math.max(-90, Math.min(90, lat)))];
}

/** A note's text as it is kept: lines trimmed, at most one empty line in a row, no longer than the limit. */
export function cleanNoteText(text: string): string {
  const lines: string[] = [];
  let blank = 0;
  for (const raw of text.replace(/\r\n/g, '\n').split('\n')) {
    // eslint-disable-next-line no-control-regex
    const line = raw.replace(/[\u0000-\u001f\u007f-\u009f\ufeff]/g, ' ').trim();
    if (line === '') {
      blank++;
      if (blank > 1 || lines.length === 0) continue;
    } else {
      blank = 0;
    }
    lines.push(line);
  }
  return [...lines.join('\n').trim()].slice(0, NOTE_TEXT_LIMIT).join('').trim();
}

function clean(n: { lon: unknown; lat: unknown; title?: unknown; text?: unknown; icon?: unknown }): Note | null {
  if (typeof n.lon !== 'number' || typeof n.lat !== 'number' || !Number.isFinite(n.lon) || !Number.isFinite(n.lat)) return null;
  const text = typeof n.text === 'string' ? cleanNoteText(n.text) : '';
  let title = typeof n.title === 'string' ? cleanName(n.title) : '';
  if (title === '') {
    if (text === '') return null;
    title = 'Note';
  }
  const [lon, lat] = place(n.lon, n.lat);
  const icon = NOTE_ICONS.slice(1).find((i) => i === n.icon);
  return { lon, lat, title, ...(text ? { text } : {}), ...(icon ? { icon } : {}) };
}

/** Reads the notes setting; what is not a note is left out, and text that cannot be read gives none. */
export function parseNotes(text: unknown): Note[] {
  if (typeof text !== 'string' || text.trim() === '') return [];
  let raw: unknown;
  try {
    raw = JSON.parse(text);
  } catch {
    return [];
  }
  if (!Array.isArray(raw)) return [];
  const out: Note[] = [];
  for (const item of raw) {
    if (out.length === NOTE_LIMIT) break;
    const note = item && typeof item === 'object' ? clean(item as never) : null;
    if (note) out.push(note);
  }
  return out;
}

/** Writes notes as the setting holds them; none is the empty text. */
export function serialiseNotes(notes: Note[]): string {
  if (notes.length === 0) return '';
  const parts = notes.map((n) => {
    let s = `{"lon":${n.lon},"lat":${n.lat},"title":${JSON.stringify(n.title)}`;
    if (n.text) s += `,"text":${JSON.stringify(n.text)}`;
    if (n.icon && n.icon !== 'pin') s += `,"icon":${JSON.stringify(n.icon)}`;
    return `${s}}`;
  });
  return `[${parts.join(',')}]`;
}

/** The notes with one more; unchanged when it says nothing or the list is full. */
export function addNote(notes: Note[], note: { lon: number; lat: number; title: string; text?: string; icon?: string }): Note[] {
  const made = clean(note);
  return made && notes.length < NOTE_LIMIT ? [...notes, made] : notes;
}

/** The notes with one rewritten in place; a note emptied of title and text stays as it was. */
export function updateNote(notes: Note[], index: number, patch: { title: string; text?: string; icon?: string }): Note[] {
  const old = notes[index];
  const made = old ? clean({ lon: old.lon, lat: old.lat, ...patch }) : null;
  return made ? notes.map((n, i) => (i === index ? made : n)) : notes;
}

export const removeNote = (notes: Note[], index: number): Note[] => notes.filter((_, i) => i !== index);

/** The note nearest a spot within reach, by its place in the list; -1 for none. Degrees. */
export function noteNear(notes: Note[], lonDeg: number, latDeg: number, withinDeg: number): number {
  const cosLat = Math.cos((latDeg * Math.PI) / 180);
  let best = -1;
  let reach = withinDeg;
  notes.forEach((n, i) => {
    const dLon = ((((n.lon - lonDeg + 180) % 360) + 360) % 360) - 180;
    const d = Math.hypot(dLon * cosLat, n.lat - latDeg);
    if (d <= reach) {
      reach = d;
      best = i;
    }
  });
  return best;
}

/** The notes' titles for the map, each after its mark. */
export const noteLabels = (notes: Note[]): MapLabel[] => notes.map((n) => ({ text: `${NOTE_MARK[n.icon ?? 'pin']} ${n.title}`, lon: n.lon, lat: n.lat, kind: 'sight', major: true }));

/** The notes as things the search finds, before everything else of the same name. */
export const notesFound = (notes: Note[]): Found[] =>
  notes.map((n) => ({ name: n.title, detail: `Your note${n.text ? ` · ${n.text.split('\n')[0]}` : ''}`, lon: n.lon, lat: n.lat, span: 0, rank: 0, size: 0 }));
