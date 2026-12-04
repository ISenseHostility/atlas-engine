import { describe, expect, it } from 'vitest';
import type { CultureRow, FamilyRow } from './api/client';
import { andMeaning, byFamily, cognates, glossaryLines, languageOrigin, meaningText, migrations } from './peoples';

const culture = (id: number, family: number, parent = 0, splitYearsAgo = 0): CultureRow => ({
  id,
  name: `C${id}`,
  areaKm2: 1,
  speakers: 1,
  lon: id * 10,
  lat: id,
  family,
  parent,
  splitYearsAgo,
});

const cultures = [culture(1, 1), culture(2, 2), culture(3, 1, 1, 2200), culture(4, 1, 3, 1600)];
const families: FamilyRow[] = [
  { id: 1, name: 'Arnic', homeland: 1, cultures: [1, 3, 4] },
  { id: 2, name: 'Sethic', homeland: 2, cultures: [2] },
];

describe('meanings', () => {
  it('quotes a meaning and leaves a mere sound alone', () => {
    expect(meaningText('black water')).toBe('“black water”');
    expect(meaningText(undefined)).toBe('');
    expect(andMeaning('new town')).toBe(' · “new town”');
    expect(andMeaning('')).toBe('');
  });
});

describe('families', () => {
  it('lists the cultures family by family, from the homeland outward', () => {
    expect(byFamily(cultures, families).map((c) => c.id)).toEqual([1, 3, 4, 2]);
  });
  it('keeps a culture no family lists', () => {
    expect(byFamily([...cultures, culture(9, 0)], families).map((c) => c.id)).toEqual([1, 3, 4, 2, 9]);
    expect(byFamily(cultures).map((c) => c.id)).toEqual([1, 2, 3, 4]);
  });
  it('says where a language comes from', () => {
    expect(languageOrigin(cultures[0], cultures, families)).toBe('Arnic family · its homeland');
    expect(languageOrigin(cultures[2], cultures, families)).toBe('Arnic family · branched from C1 2,200 years ago');
    expect(languageOrigin(cultures[1], cultures, families)).toBe('Sethic family, of which it is the only language');
    expect(languageOrigin(cultures[0], cultures, [])).toBe('');
  });
  it('draws each branching as a journey, the oldest first', () => {
    const moves = migrations(cultures);
    expect(moves.map((m) => m.culture)).toEqual([3, 4]);
    expect(moves[0]).toMatchObject({ from: { lon: 10, lat: 1 }, to: { lon: 30, lat: 3 }, yearsAgo: 2200 });
    expect(migrations([{ id: 1, name: 'x', areaKm2: 1, speakers: 1 }])).toEqual([]);
  });
});

describe('glossaries', () => {
  const words = [
    { root: 'ki', means: 'black' },
    { root: 'zu', means: 'misty' },
    { root: 'kum', means: 'water' },
  ];
  it('puts the words a map uses most first', () => {
    expect(glossaryLines(words)).toEqual(['kum water', 'ki black', 'zu misty']);
    expect(glossaryLines(words, 1)).toEqual(['kum water']);
    expect(glossaryLines(undefined)).toEqual([]);
  });
  it('sets one idea side by side across a family', () => {
    const glossaries = [[{ root: 'kum', means: 'water' }], [], [{ root: 'kun', means: 'water' }], [{ root: 'gun', means: 'water' }]];
    expect(cognates('water', families[0], glossaries)).toBe('kum · kun · gun');
    expect(cognates('fire', families[0], glossaries)).toBe('');
  });
});
