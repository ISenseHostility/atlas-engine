// What the Languages layer says: which language, and which dialect of it,
// is spoken where; the minorities of each country. The colours of the
// layer, its key, the readout's line and a country's card row. Free of
// rendering, so it can be tested.

import type { CultureRow, Dialect, TonguesData } from './api/client';
import { cultureColor, formatPeople, toHex, type RGB } from './countries';

/** The mark before the name of a minority region on the map. */
export const MINORITY_MARK = '◍';

/**
 * A dialect's colour: its language's, lighter or darker by which of the
 * language's dialects it is, so a language reads as one hue across borders
 * and its dialects as shades of it. The standard has the language's colour.
 */
export function dialectColor(d: Dialect, all: Dialect[]): RGB {
  const base = cultureColor(d.culture);
  if (d.standard) return base;
  const k = all.filter((x) => x.culture === d.culture && !x.standard && x.id < d.id).length;
  // Shades step away from the base on both sides: lighter, darker, lighter still…
  const step = (Math.floor(k / 2) + 1) * 0.16 * (k % 2 ? -1 : 1);
  const mix = (v: number) => Math.round(step > 0 ? v + (255 - v) * Math.min(step, 0.6) : v * (1 + Math.max(step, -0.5)));
  return [mix(base[0]), mix(base[1]), mix(base[2])];
}

/** The colour of every value of the layer. */
export const tonguesPalette = (data: TonguesData): Map<number, RGB> => new Map(data.dialects.map((d) => [d.id, dialectColor(d, data.dialects)]));

/** The key: the languages, each with how many dialects it has and how many speak it. */
export function tonguesLegend(data: TonguesData, cultures: CultureRow[]): { id: number; name: string; color: string; note: string }[] {
  return cultures
    .map((c) => {
      const own = data.dialects.filter((d) => d.culture === c.id);
      const speakers = own.reduce((sum, d) => sum + d.speakers, 0);
      const n = own.length;
      return { id: c.id, name: c.name, color: toHex(cultureColor(c.id)), note: `${n === 1 ? 'one speech' : `${n} dialects`} · ${formatPeople(speakers)}`, speakers, n };
    })
    .filter((c) => c.n > 0)
    .sort((a, b) => b.speakers - a.speakers)
    .map(({ id, name, color, note }) => ({ id, name, color, note }));
}

/** The readout's line for a value of the layer: the dialect, and a word it says its own way. Null on water and where nothing is spoken. */
export function dialectReadout(data: TonguesData, id: number): string | null {
  const d = data.dialects[id - 1];
  if (!d || id === 255) return null;
  const word = d.words[0];
  return `${d.name} · ${formatPeople(d.speakers)} speakers${word ? ` · “${word.local}” for ${word.means}, not “${word.standard}”` : ''}`;
}

/** A card row for the languages of a country: their shares, and where its minorities live. Nothing for a country of one language. */
export function languagesRow(data: TonguesData | undefined, country: number, cultures: CultureRow[]): [string, string, string][] {
  const c = data?.countries[country - 1];
  if (!data || !c || c.languages.length < 2) return [];
  const name = (id: number) => cultures.find((u) => u.id === id)?.name ?? '';
  const pct = (v: number) => (v >= 10 ? v.toFixed(0) : v.toFixed(1));
  const shares = c.languages.map((l) => `${name(l.culture)} ${pct(l.pct)}%`).join(' · ');
  const regions = data.minorities.filter((m) => m.country === country).map((m) => `${m.name} (${name(m.culture)}, ${formatPeople(m.people)})`);
  return [['Languages', shares, regions.length ? `Minorities in ${regions.join(', ')}` : '']];
}

/** A card row for the dialect a country speaks of its own language; nothing where it speaks the standard. */
export function dialectRow(data: TonguesData | undefined, country: number, culture: number): [string, string, string][] {
  const d = data?.dialects.find((x) => x.country === country && x.culture === culture);
  if (!d || d.standard || !d.words.length) return [];
  return [['Dialect', d.name, d.words.map((w) => `“${w.local}” for ${w.means}, not “${w.standard}”`).join(' · ')]];
}
