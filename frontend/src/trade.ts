// What the card says of a country's trade. Free of rendering, so it can be tested.

import type { CountryTrade, TradeGood } from './api/client';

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
