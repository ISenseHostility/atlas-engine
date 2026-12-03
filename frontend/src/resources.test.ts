import { describe, expect, it } from 'vitest';
import type { DepositRow, ResourceDef } from './api/client';
import { amountWord, DEPOSIT_MARK, depositNear, depositNote, resourceLegend, resourceReadout, resourceShares, sharesText } from './resources';

describe('how much of a resource there is', () => {
  it('has a word from a quarter up', () => {
    expect(amountWord(0)).toBe('');
    expect(amountWord(0.24)).toBe('');
    expect(amountWord(0.25)).toBe('some');
    expect(amountWord(0.49)).toBe('some');
    expect(amountWord(0.5)).toBe('good');
    expect(amountWord(0.74)).toBe('good');
    expect(amountWord(0.75)).toBe('rich');
    expect(amountWord(1)).toBe('rich');
  });

  it('has none for a value that is no number', () => {
    expect(amountWord(Number.NaN)).toBe('');
  });
});

describe('the readout of what lies under the pointer', () => {
  it('lists what is worth a mention, the richest first', () => {
    expect(resourceReadout({ ore: 0.8, coal: 0.3, salt: 0.1, soil: 0 })).toBe('rich ore, some coal');
    expect(resourceReadout({ ore: 0.3, coal: 0.1, salt: 0, soil: 0.6 })).toBe('good soil, some ore');
  });

  it('keeps the order ore, coal, salt, soil among equals', () => {
    expect(resourceReadout({ ore: 0.5, coal: 0.5, salt: 0.5, soil: 0.5 })).toBe('good ore, good coal, good salt, good soil');
  });

  it('says none when there is nothing', () => {
    expect(resourceReadout({ ore: 0.2, coal: 0, salt: 0.1, soil: 0.24 })).toBe('none');
    expect(resourceReadout({})).toBe('none');
  });
});

describe('the key of the Resources layer', () => {
  const defs: ResourceDef[] = [
    { id: 1, key: 'ore', name: 'Ore', color: '#b5653a' },
    { id: 2, key: 'coal', name: 'Coal', color: '#3b3b44' },
    { id: 4, key: 'soil', name: 'Good soil', color: '#6fae4e' },
  ];

  it('gives each kind its colour and its share of the land', () => {
    expect(resourceLegend(defs, { ore: 3.21, coal: 1, soil: 12.06 })).toEqual([
      { id: 1, name: 'Ore', color: '#b5653a', note: '3.2%' },
      { id: 2, name: 'Coal', color: '#3b3b44', note: '1.0%' },
      { id: 4, name: 'Good soil', color: '#6fae4e', note: '12.1%' },
    ]);
  });

  it('leaves the share out when the server gave none', () => {
    expect(resourceLegend(defs, { ore: 3 })[1]).toEqual({ id: 2, name: 'Coal', color: '#3b3b44' });
    expect(resourceLegend(defs)[0]).toEqual({ id: 1, name: 'Ore', color: '#b5653a' });
  });

  it('has no entry for "nothing here"', () => {
    expect(resourceLegend([{ id: 0, key: 'none', name: 'None', color: '#000000' }, ...defs])).toHaveLength(3);
  });
});

describe('what is said of a deposit', () => {
  const countries = [
    { id: 1, name: 'Veloria' },
    { id: 2, name: 'Orsa' },
  ];
  const deposit = (extra: Partial<DepositRow> = {}): DepositRow => ({ key: 'd7', kind: 'ore', what: 'iron', name: 'Karth Mines', lon: 10, lat: 20, richness: 0.8, country: 1, note: '', ...extra });

  it('is the line the server wrote, when it wrote one', () => {
    expect(depositNote(deposit({ note: 'iron, the richest of the north', contested: [1, 2] }), countries)).toBe('iron, the richest of the north');
  });

  it('is else what is dug there and how much', () => {
    expect(depositNote(deposit())).toBe('iron · rich');
    expect(depositNote(deposit({ richness: 0.55, kind: 'coal', what: 'coal' }))).toBe('coal · good');
    // No word for a poor one, and the kind when the server does not say what.
    expect(depositNote(deposit({ richness: 0.1, kind: 'salt', what: '' }))).toBe('salt');
  });

  it('says who disputes it', () => {
    expect(depositNote(deposit({ contested: [1, 2] }), countries)).toBe('iron · rich, disputed between Veloria and Orsa');
    expect(depositNote(deposit({ contested: [1, 9] }), countries)).toBe('iron · rich, disputed');
  });

  it('is read out with its name near the deposit, and only there', () => {
    const deposits = [deposit(), deposit({ key: 'd9', kind: 'salt', what: 'salt', name: 'Tam Saltworks', lon: -179.8, lat: 0, richness: 0.3 })];
    expect(depositNear(10.3, 20.2, deposits, countries)).toBe('Karth Mines · iron · rich');
    expect(depositNear(179.9, 0.1, deposits)).toBe('Tam Saltworks · salt · some'); // across the antimeridian
    expect(depositNear(50, 50, deposits)).toBeNull();
    expect(depositNear(0, 0, [])).toBeNull();
  });

  it('has a mark for every kind', () => {
    for (const kind of ['ore', 'coal', 'salt'] as const) expect(DEPOSIT_MARK[kind]).not.toBe('');
  });
});

describe('a country\'s share of the world\'s resources', () => {
  it('lists the shares of at least one percent, the largest first', () => {
    expect(resourceShares({ ore: 4.2, coal: 0.6, salt: 12.4, soil: 1 })).toEqual([
      { key: 'salt', pct: 12.4 },
      { key: 'ore', pct: 4.2 },
      { key: 'soil', pct: 1 },
    ]);
    expect(resourceShares({ ore: 0.9, coal: 0, salt: 0, soil: 0 })).toEqual([]);
    expect(resourceShares({})).toEqual([]);
  });

  it('writes them as one line', () => {
    expect(sharesText(resourceShares({ ore: 12.4, coal: 0, salt: 4.2, soil: 0.5 }))).toBe('Ore 12% of the world’s, salt 4%');
    expect(sharesText(resourceShares({ ore: 0, coal: 31, salt: 0, soil: 0 }))).toBe('Coal 31% of the world’s');
    expect(sharesText([])).toBe('');
  });
});
