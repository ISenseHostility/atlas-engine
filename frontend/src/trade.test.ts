import { describe, expect, it } from 'vitest';
import { tradeWidth } from './overlays/trade';
import { barredRow, barredSummary, goodsText, hubs, ordinal, townTradeNear, tradeRows, wealthLegend, wealthRow, wealthText } from './trade';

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

describe('wealth', () => {
  const countries = [
    { id: 1, exports: [], imports: [], partners: [], balance: 0, wealth: 240, transit: 12 },
    { id: 2, exports: [], imports: [], partners: [], balance: 0, wealth: 60, transit: 0 },
    { id: 3, exports: [], imports: [], partners: [], balance: 0, wealth: 100, transit: 1 },
  ];
  const towns = [
    { site: 0, country: 1, name: 'Kinod', lon: 10, lat: 5, capital: true, traffic: 29.1, good: 'salt', wealth: 300, hub: true },
    { site: 1, country: 2, name: 'Runon', lon: 40, lat: -5, capital: true, traffic: 2, good: 'ore', wealth: 70 },
    { site: 3, country: 1, name: 'Nonost', lon: 12, lat: 6, traffic: 33, good: 'grain', wealth: 310, hub: true },
    { site: 4, country: 2, name: 'Quiet', lon: 80, lat: 0, traffic: 0, wealth: 60 },
  ];
  const goods = [
    { key: 'salt', name: 'Salt', color: '#fff' },
    { key: 'ore', name: 'Metal ore', color: '#000' },
  ];

  it('puts an index in words', () => {
    expect(wealthText(240.4)).toBe('240 · rich');
    expect(wealthText(140)).toBe('140 · well off');
    expect(wealthText(100)).toBe('100 · middling');
    expect(wealthText(60)).toBe('60 · poor');
    expect(wealthText(20)).toBe('20 · very poor');
  });
  it('gives the card a row with the country’s place in the world', () => {
    expect(wealthRow(countries[0], countries)).toEqual([['Wealth', '240 · rich', 'World mean 100 · 1st of 3 · much trade passes through']]);
    expect(wealthRow(countries[1], countries)).toEqual([['Wealth', '60 · poor', 'World mean 100 · 3rd of 3']]);
    // An older server reckons no wealth.
    expect(wealthRow({ id: 1, exports: [], imports: [], partners: [], balance: 0 }, countries)).toEqual([]);
    expect(wealthRow(undefined, countries)).toEqual([]);
  });
  it('counts in ordinals', () => {
    expect([1, 2, 3, 4, 11, 12, 13, 21, 22, 103, 111].map(ordinal)).toEqual(['1st', '2nd', '3rd', '4th', '11th', '12th', '13th', '21st', '22nd', '103rd', '111th']);
  });
  it('lists the hubs, the busiest first', () => {
    expect(hubs(towns).map((t) => t.name)).toEqual(['Nonost', 'Kinod']);
    expect(hubs(undefined)).toEqual([]);
  });
  it('says what the trade means to the town under the pointer', () => {
    expect(townTradeNear(10.1, 5.1, towns, goods)).toBe('Kinod · market hub for salt · wealth 300 · rich');
    expect(townTradeNear(40, -5, towns, goods)).toBe('Runon · trades in metal ore · wealth 70 · poor');
    expect(townTradeNear(80, 0, towns, goods)).toBe('Quiet · wealth 60 · poor');
    expect(townTradeNear(-120, 40, towns, goods)).toBeNull();
    expect(townTradeNear(0, 0, undefined, goods)).toBeNull();
  });
  it('writes the key of the Wealth layer', () => {
    const name = (id: number) => ['', 'Vel', 'Orsa', 'Tamin'][id];
    expect(wealthLegend({ countries, towns }, name)).toEqual(['Richest: Vel (240)', 'Poorest: Orsa (60)', 'Ringed: the 2 market hubs · Nonost, Kinod']);
    expect(wealthLegend({ countries: [] }, name)).toEqual([]);
    // The key says what the diplomacy does to the trade, or that it has not been read yet.
    expect(wealthLegend({ countries: [], diplomatic: true, stats: { rivalries: 2, closedRoads: 1, detourPct: 6.3 } }, name)).toEqual(['Diplomacy: 2 pairs of rivals trade little · 1 road is closed · 6% of the goods go round']);
    expect(wealthLegend({ countries: [], diplomatic: false, stats: {} }, name)).toEqual(['With every border open: the trade of today follows the chronicle']);
    expect(wealthLegend({ countries: [], diplomatic: true, stats: { rivalries: 0, closedRoads: 0 } }, name)).toEqual([]);
  });
});

describe('trade under diplomacy', () => {
  const name = (id: number) => ({ 1: 'Vel', 2: 'Orsa', 3: 'Thi', 4: 'Senar' })[id] ?? '';
  const base = { exports: [], imports: [], partners: [], balance: 0 };
  const closed = [
    { ends: [1, 2] as [number, number], points: [], over: 'Old Ford' },
    { ends: [1, 4] as [number, number], points: [], over: '' },
    { ends: [2, 3] as [number, number], points: [], over: 'the Ash Mines' },
  ];

  it('names the rivals a country trades little with and the roads that are closed', () => {
    expect(barredRow({ id: 1, ...base, shunned: [2, 3] }, closed, name)).toEqual([
      ['Trade barred', 'Little with Orsa and Thi', 'its rivals: its goods go round their land · the roads to Orsa (over Old Ford) and Senar are closed'],
    ]);
    expect(barredRow({ id: 3, ...base, shunned: [1] }, [], name)).toEqual([['Trade barred', 'Little with Vel', 'its rival: its goods go round their land']]);
    // A road can be closed between two that are not rivals.
    expect(barredRow({ id: 3, ...base }, closed, name)).toEqual([['Trade barred', 'The road to Orsa is closed', 'a quarrel over the Ash Mines']]);
    expect(barredRow({ id: 4, ...base }, closed, name)).toEqual([['Trade barred', 'The road to Vel is closed', '']]);
  });

  it('says nothing where no one stands in the way', () => {
    expect(barredRow({ id: 3, ...base }, [closed[0]], name)).toEqual([]);
    expect(barredRow({ id: 3, ...base, shunned: [] }, undefined, name)).toEqual([]);
    expect(barredRow(undefined, closed, name)).toEqual([]);
    // A rival the world no longer names is left out.
    expect(barredRow({ id: 3, ...base, shunned: [9] }, [], name)).toEqual([]);
  });

  it('sums the world up in a line', () => {
    expect(barredSummary({ diplomatic: true, stats: { rivalries: 1, closedRoads: 3, detourPct: 0 } })).toBe('1 pair of rivals trades little · 3 roads are closed');
    expect(barredSummary({ diplomatic: false, stats: { rivalries: 1 } })).toBe('');
    expect(barredSummary(undefined)).toBe('');
  });
});
