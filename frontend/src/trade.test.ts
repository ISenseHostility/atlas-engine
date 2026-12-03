import { describe, expect, it } from 'vitest';
import { tradeWidth } from './overlays/trade';
import { goodsText, tradeRows } from './trade';

const goods = [
  { key: 'grain', name: 'Grain', color: '#e3b448' },
  { key: 'timber', name: 'Timber', color: '#5d8a3a' },
  { key: 'fish', name: 'Fish', color: '#4aa3c9' },
];

describe('trade on the card', () => {
  it('names the goods, the most first', () => {
    expect(goodsText([{ good: 'timber', amount: 12.4 }, { good: 'fish', amount: 4.52 }], goods)).toBe('Timber 12%, fish 4.5%');
    expect(goodsText([], goods)).toBe('');
  });

  it('says what a country sells, buys and with whom', () => {
    const rows = tradeRows({ id: 1, exports: [{ good: 'grain', amount: 3 }], imports: [], partners: [2, 3], balance: 3 }, goods, (id) => `Land ${id}`);
    expect(rows.map((r) => r[0])).toEqual(['Exports', 'Imports', 'Trades most with']);
    expect(rows[1][1]).toBe('Nothing to speak of');
    expect(rows[2][1]).toBe('Land 2, Land 3');
    expect(tradeRows(undefined, goods, String)).toEqual([]);
  });

  it('draws the great routes wider, within reason', () => {
    expect(tradeWidth(10)).toBeGreaterThan(tradeWidth(1));
    expect(tradeWidth(1000)).toBe(7);
  });
});
