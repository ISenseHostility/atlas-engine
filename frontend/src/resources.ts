// What the Resources layer says: its key, and the line that reads out what
// lies under the pointer. And what is said of the deposits, the named places
// where a resource is dug, and of a country's share of each resource. Free of
// rendering, so it can be tested.

import type { DepositKind, DepositRow, ResourceDef, ResourceShares } from './api/client';

/** The four resources, in the order they are read out when equally rich. Each has a 0 to 1 layer of this name. */
export const RESOURCE_KEYS = ['ore', 'coal', 'salt', 'soil'] as const;
export type ResourceKey = (typeof RESOURCE_KEYS)[number];

/** A word for how much there is, or '' for too little to mention. */
export function amountWord(value: number): '' | 'some' | 'good' | 'rich' {
  if (!(value >= 0.25)) return '';
  if (value < 0.5) return 'some';
  return value < 0.75 ? 'good' : 'rich';
}

/** "rich ore, some coal": every resource worth a mention, the richest first; "none" when there is nothing. */
export function resourceReadout(values: Partial<Record<ResourceKey, number>>): string {
  const found = RESOURCE_KEYS.map((key) => ({ key, value: values[key] ?? 0 }))
    .filter((r) => amountWord(r.value) !== '')
    .sort((a, b) => b.value - a.value);
  return found.length ? found.map((r) => `${amountWord(r.value)} ${r.key}`).join(', ') : 'none';
}

/** The map key: one entry per kind, with the share of the land where that kind is the one drawn. */
export function resourceLegend(defs: ResourceDef[], sharePct: Record<string, number> = {}): { id: number; name: string; color: string; note?: string }[] {
  return defs
    .filter((d) => d.id > 0)
    .map((d) => {
      const share = sharePct[d.key];
      return { id: d.id, name: d.name, color: d.color, ...(typeof share === 'number' ? { note: `${share.toFixed(1)}%` } : {}) };
    });
}

/** The mark that stands for each kind of deposit, written before its name. \uFE0E asks for the plain glyph, not a coloured picture. */
export const DEPOSIT_MARK: Record<DepositKind, string> = {
  ore: '\u2692\uFE0E',
  coal: '■',
  salt: '◇',
};

/** From this richness up a deposit is one of the great ones: pinned from far out. */
export const RICH_DEPOSIT = 0.75;

/**
 * One line about a deposit: the server's own note, else what is dug there and
 * how much, "iron · rich", with ", disputed between A and B" when two
 * countries are within reach of it. countries gives the names for the ids.
 */
export function depositNote(deposit: DepositRow, countries: { id: number; name: string }[] = []): string {
  if (deposit.note) return deposit.note;
  const amount = amountWord(deposit.richness);
  let text = `${deposit.what || deposit.kind}${amount ? ` · ${amount}` : ''}`;
  if (deposit.contested) {
    const names = deposit.contested.map((id) => countries.find((c) => c.id === id)?.name ?? '').filter((name) => name !== '');
    text += names.length === 2 ? `, disputed between ${names[0]} and ${names[1]}` : ', disputed';
  }
  return text;
}

/** The deposit within a short way of a point (degrees), for the readout: its name and its note; null when there is none. */
export function depositNear(lonDeg: number, latDeg: number, deposits: DepositRow[], countries: { id: number; name: string }[] = [], withinDeg = 0.8): string | null {
  const cosLat = Math.cos((latDeg * Math.PI) / 180);
  let best: DepositRow | null = null;
  let nearest = withinDeg;
  for (const d of deposits) {
    const dLon = ((((d.lon - lonDeg + 180) % 360) + 360) % 360) - 180;
    const dist = Math.hypot(dLon * cosLat, d.lat - latDeg);
    if (dist <= nearest) {
      nearest = dist;
      best = d;
    }
  }
  return best ? `${best.name} · ${depositNote(best, countries)}` : null;
}

/** A country's shares of the world's resources worth a mention: those of at least 1%, the largest first. */
export function resourceShares(shares: Partial<ResourceShares>): { key: ResourceKey; pct: number }[] {
  return RESOURCE_KEYS.map((key) => ({ key, pct: shares[key] ?? 0 }))
    .filter((r) => r.pct >= 1)
    .sort((a, b) => b.pct - a.pct);
}

/** "Ore 12% of the world’s, salt 4%"; '' when there is no share worth a mention. */
export function sharesText(shares: { key: string; pct: number }[]): string {
  return shares
    .map((r, k) => (k === 0 ? `${r.key[0].toUpperCase()}${r.key.slice(1)} ${Math.round(r.pct)}% of the world’s` : `${r.key} ${Math.round(r.pct)}%`))
    .join(', ');
}
