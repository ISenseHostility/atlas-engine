// What the card says of a country's trade. Free of rendering, so it can be tested.

import type { CountryTrade, TownTrade, TradeGood } from './api/client';

const pct = (v: number) => (v >= 10 ? v.toFixed(0) : v.toFixed(1));

/** "Timber 12%, fish 4.5%": the goods, the most first, at most three; '' for none. */
export function goodsText(list: { good: string; amount: number }[], goods: TradeGood[], most = 3): string {
  const name = new Map(goods.map((g) => [g.key, g.name]));
  return list
    .slice(0, most)
    .map((g, k) => {
      const n = name.get(g.good) ?? g.good;
      return `${k === 0 ? n : n.toLowerCase()} ${pct(g.amount)}%`;
    })
    .join(', ');
}

/** The card's rows of a country's trade: what it sells, what it buys, and with whom. */
export function tradeRows(t: CountryTrade | undefined, goods: TradeGood[], countryName: (id: number) => string): [string, string, string][] {
  if (!t) return [];
  const rows: [string, string, string][] = [];
  const partners = t.partners.slice(0, 3).map(countryName).filter(Boolean);
  rows.push(['Exports', goodsText(t.exports, goods) || 'Nothing to speak of', 'of the world’s output of each']);
  rows.push(['Imports', goodsText(t.imports, goods) || 'Nothing to speak of', '']);
  if (partners.length) rows.push(['Trades most with', partners.join(', '), t.balance >= 0 ? 'Sells more than it buys' : 'Buys more than it sells']);
  return rows;
}

/** The ends of the Wealth layer's scale: a quarter of the world's mean, and four times it. */
export const WEALTH_RANGE: [number, number] = [25, 400];

/** A wealth index in words: "well off", for the readout and the card. */
export function wealthWord(index: number): string {
  if (index >= 220) return 'rich';
  if (index >= 135) return 'well off';
  if (index >= 75) return 'middling';
  if (index >= 45) return 'poor';
  return 'very poor';
}

/** "164 · well off": an index beside what it means. The world's mean is 100. */
export const wealthText = (index: number): string => `${Math.round(index)} · ${wealthWord(index)}`;

/** The card's row on a country's wealth; nothing on a server that does not reckon it. */
export function wealthRow(t: CountryTrade | undefined, all: CountryTrade[]): [string, string, string][] {
  if (!t || !t.wealth) return [];
  const ranked = all.filter((c) => c.wealth).sort((a, b) => b.wealth! - a.wealth!);
  const place = ranked.findIndex((c) => c.id === t.id) + 1;
  const carries = (t.transit ?? 0) >= 5 ? ' · much trade passes through' : '';
  return [['Wealth', wealthText(t.wealth), `World mean 100 · ${ordinal(place)} of ${ranked.length}${carries}`]];
}

/** "1st", "2nd", "23rd". */
export function ordinal(n: number): string {
  const tens = n % 100;
  const suffix = tens >= 11 && tens <= 13 ? 'th' : (['th', 'st', 'nd', 'rd'][n % 10] ?? 'th');
  return `${n}${suffix}`;
}

/** The market hubs, the busiest first. */
export function hubs(towns: TownTrade[] | undefined): TownTrade[] {
  return (towns ?? []).filter((t) => t.hub).sort((a, b) => b.traffic - a.traffic);
}

/** What the trade means to the town within a short way of a point (degrees): "hub for salt · wealth 240"; null when there is none. */
export function townTradeNear(lonDeg: number, latDeg: number, towns: TownTrade[] | undefined, goods: TradeGood[], withinDeg = 0.8): string | null {
  const cosLat = Math.cos((latDeg * Math.PI) / 180);
  let best: TownTrade | null = null;
  let nearest = withinDeg;
  for (const t of towns ?? []) {
    const dLon = ((((t.lon - lonDeg + 180) % 360) + 360) % 360) - 180;
    const d = Math.hypot(dLon * cosLat, t.lat - latDeg);
    if (d <= nearest) {
      nearest = d;
      best = t;
    }
  }
  if (!best) return null;
  const good = goods.find((g) => g.key === best!.good)?.name.toLowerCase();
  const role = best.hub ? `market hub${good ? ` for ${good}` : ''} · ` : best.traffic >= 1 && good ? `trades in ${good} · ` : '';
  return `${best.name} · ${role}wealth ${wealthText(best.wealth)}`;
}

/** The Wealth layer's key: the richest and the poorest country, and the hubs by name. */
export function wealthLegend(trade: { countries: CountryTrade[]; towns?: TownTrade[] }, countryName: (id: number) => string): string[] {
  const ranked = trade.countries.filter((c) => c.wealth).sort((a, b) => b.wealth! - a.wealth!);
  const lines: string[] = [];
  if (ranked.length) {
    const top = ranked[0];
    const bottom = ranked[ranked.length - 1];
    lines.push(`Richest: ${countryName(top.id)} (${Math.round(top.wealth!)})`);
    if (bottom.id !== top.id) lines.push(`Poorest: ${countryName(bottom.id)} (${Math.round(bottom.wealth!)})`);
  }
  const named = hubs(trade.towns);
  if (named.length) {
    const shown = named.slice(0, 5).map((t) => t.name);
    lines.push(`Ringed: the ${named.length} market hubs · ${shown.join(', ')}${named.length > shown.length ? '…' : ''}`);
  }
  return lines;
}
