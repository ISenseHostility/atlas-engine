// What the Hazards and Ecosystems layers say: their keys, their glyphs, their
// safe colours, and the line that reads out the dangers under the pointer.
// Free of rendering, so it can be tested.

import type { NatureDef } from './api/client';
import { OKABE_ITO } from './palettes';
import { GLYPH } from './patterns';

/** The four hazards, each with a 0 to 1 layer of this name. */
export const HAZARD_KEYS = ['volcano', 'earthquake', 'cyclone', 'flood'] as const;
export type HazardKey = (typeof HAZARD_KEYS)[number];

export const HAZARD_PATTERNS: Record<string, number> = { volcano: GLYPH.mountain, earthquake: GLYPH.crosshatch, cyclone: GLYPH.rings, flood: GLYPH.waves };
export const ECO_PATTERNS: Record<string, number> = { reef: GLYPH.dots, kelp: GLYPH.grass, mangrove: GLYPH.palm, permafrost: GLYPH.snow, tidalflat: GLYPH.waves };

export const CVD_HAZARDS: Record<string, string> = { volcano: OKABE_ITO.vermillion, earthquake: OKABE_ITO.purple, cyclone: OKABE_ITO.sky, flood: OKABE_ITO.blue };
export const CVD_ECOSYSTEMS: Record<string, string> = { reef: OKABE_ITO.orange, kelp: OKABE_ITO.yellow, mangrove: OKABE_ITO.green, permafrost: '#d9d9d9', tidalflat: OKABE_ITO.vermillion };

/** A word for a risk, or '' for too little to mention. */
export function riskWord(value: number): '' | 'low' | 'moderate' | 'high' | 'severe' {
  if (!(value >= 0.15)) return '';
  if (value < 0.4) return 'low';
  if (value < 0.65) return 'moderate';
  return value < 0.85 ? 'high' : 'severe';
}

const NOUN: Record<HazardKey, string> = { volcano: 'volcanoes', earthquake: 'earthquakes', cyclone: 'cyclones', flood: 'floods' };

/** "severe earthquakes, low floods": every hazard worth a mention, the worst first; "none" when there is nothing. */
export function hazardReadout(values: Partial<Record<HazardKey, number>>): string {
  const found = HAZARD_KEYS.map((key) => ({ key, value: values[key] ?? 0 }))
    .filter((r) => riskWord(r.value) !== '')
    .sort((a, b) => b.value - a.value);
  return found.length ? found.map((r) => `${riskWord(r.value)} ${NOUN[r.key]}`).join(', ') : 'none';
}

/** The key: one entry per class, with its share and what it stands for. */
export function natureLegend(defs: NatureDef[], sharePct: Record<string, number>, safe: Record<string, string> | null): { id: number; name: string; color: string; note?: string }[] {
  return defs.map((d) => {
    const share = sharePct[d.key];
    return { id: d.id, name: d.name, color: safe?.[d.key] ?? d.color, ...(typeof share === 'number' ? { note: `${share.toFixed(1)}%` } : {}) };
  });
}
