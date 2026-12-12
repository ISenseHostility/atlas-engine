import { describe, expect, it } from 'vitest';
import type { LoreEntry } from './api/client';
import { countText, entryCountries, entryText, filterEntries, foldLine, loreKey, sectionSize } from './lore';

const entries: LoreEntry[] = [
  { title: 'The breaking of Varn', sub: 'some 900 years ago', lines: ['Varn fell apart after the plague.'], country: 2 },
  { title: 'The wars of Tel and Osk', facts: [['Fought', 'four times']], lines: ['Tel took the mines.'], country: 1 },
  { title: 'A saga of no country', lines: ['Nothing is left of it.'] },
];

describe('the lore', () => {
  it('is asked by the key of the last stage the world has', () => {
    const keys = { history: 'h1', faiths: 'f1', chronicle: 'c1', trade: 't1' };
    expect(loreKey(keys, () => true)).toBe('t1');
    expect(loreKey(keys, (s) => s === 'history' || s === 'faiths')).toBe('f1');
    expect(loreKey({ countries: 'x' }, () => true)).toBeNull();
    expect(loreKey(keys, () => false)).toBeNull();
  });

  it('finds entries by every word typed, in titles, facts and lines', () => {
    expect(filterEntries(entries, '')).toHaveLength(3);
    expect(filterEntries(entries, 'PLAGUE varn').map((e) => e.title)).toEqual(['The breaking of Varn']);
    expect(filterEntries(entries, 'four').map((e) => e.title)).toEqual(['The wars of Tel and Osk']);
    expect(filterEntries(entries, 'varn mines')).toHaveLength(0);
    expect(entryText(entries[1])).toContain('fought four times');
  });

  it('keeps to a country when one is picked', () => {
    expect(filterEntries(entries, '', 1).map((e) => e.title)).toEqual(['The wars of Tel and Osk']);
    expect(filterEntries(entries, 'plague', 1)).toHaveLength(0);
    expect(entryCountries(entries)).toEqual([1, 2]);
  });

  it('folds a long line away under its first sentence', () => {
    expect(foldLine('Short and whole.')).toEqual({ head: 'Short and whole.', rest: '' });
    const long = `The breaking of Varn. ${'It went on and on. '.repeat(20)}`;
    const folded = foldLine(long);
    expect(folded.head).toBe('The breaking of Varn.');
    expect(folded.rest.startsWith('It went on')).toBe(true);
    const run = 'word '.repeat(80);
    expect(foldLine(run).head.endsWith('…')).toBe(true);
    expect(foldLine(run).rest).toBe(run);
  });

  it('counts what is shown', () => {
    expect(countText(1, 1)).toBe('1 entry');
    expect(countText(12, 12)).toBe('12 entries');
    expect(countText(3, 12)).toBe('3 of 12 entries');
    expect(sectionSize({ key: 'a', title: 'A', facts: [['x', 'y']], lines: ['z', 'w'] })).toBe(3);
    expect(sectionSize({ key: 'a', title: 'A' })).toBe(0);
  });
});
