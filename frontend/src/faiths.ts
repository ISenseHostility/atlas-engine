// What the Religion layer says: the colour of each faith, its key for a step
// of the history, and the lines the readout and the card give. Free of
// rendering, so it can be tested.

import type { CountryFaith, FaithRow, FaithsData } from './api/client';
import { hslToRGB, toHex, type RGB } from './countries';
import { yearsAgo } from './ui/timeline';

/**
 * A faith's colour: each founded faith its own hue, spaced by the golden
 * angle; a faith that broke away the hue of the teaching it goes back to,
 * lighter or darker by how many breaks lie between them.
 */
export function faithColor(id: number, faiths: FaithRow[]): RGB {
  const f = faiths[id - 1];
  if (!f) return [128, 128, 128];
  const roots = faiths.filter((x) => x.parent === 0).map((x) => x.id);
  const k = Math.max(0, roots.indexOf(f.root));
  const hue = (k * 0.61803398875 + 0.08) % 1;
  let depth = 0;
  for (let at = f; at.parent > 0 && depth < 6; at = faiths[at.parent - 1]) depth++;
  const lightness = depth === 0 ? 0.5 : depth % 2 ? 0.66 : 0.36;
  return hslToRGB(hue, depth === 0 ? 0.62 : 0.5, lightness);
}

/** The step of the faiths shown: the era picked on the timeline, else the present (the last). */
export const faithStep = (data: FaithsData, era: number | null): number => (era === null ? data.steps.length - 1 : Math.min(era, data.steps.length - 1));

/** The key for a step: the faiths that began by then and are still held today, or were, the oldest first. */
export function faithLegend(data: FaithsData, step: number): { id: number; name: string; color: string; note: string }[] {
  const now = data.steps.length - 1;
  return data.faiths
    .filter((f) => f.step <= step && (step < now || f.provinces > 0))
    .map((f) => {
      const since = f.parent ? `broke away ${yearsAgo(f.yearsAgo)}` : `since ${yearsAgo(f.yearsAgo)}`;
      return { id: f.id, name: f.name, color: toHex(faithColor(f.id, data.faiths)), note: since };
    });
}

/** "Church of Buhapu · 82% of its people · also the Robu Rite": the card's line of a country's faith. */
export function countryFaithText(c: CountryFaith | undefined, faiths: FaithRow[]): [string, string] | null {
  if (!c || !c.faith) return null;
  const name = faiths[c.faith - 1]?.name;
  if (!name) return null;
  const others = c.others.map((id) => faiths[id - 1]?.name).filter(Boolean);
  return [name, `${c.pct >= 10 ? c.pct.toFixed(0) : c.pct.toFixed(1)}% of its people${others.length ? ` · also ${others.join(', ')}` : ''}`];
}

/** Adds the faiths' events (foundings, schisms, states that turn) to the history's, era by era. */
export function withFaithEvents<E extends { kind: string; text: string; lon: number; lat: number }>(events: E[][], data: FaithsData | undefined): E[][] {
  if (!data) return events;
  return events.map((list, e) => [...list, ...((data.steps[e]?.events ?? []).map((ev) => ({ kind: ev.kind, text: ev.text, lon: ev.lon, lat: ev.lat })) as E[])]);
}

/** The name of a step's layer: "faith00", "faith01"… */
export const faithLayer = (step: number): string => `faith${String(step).padStart(2, '0')}`;
