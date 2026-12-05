import { describe, expect, it } from 'vitest';
import type { CultureRow, TonguesData } from './api/client';
import { chronicleFound, chronicleLabels } from './chronicle';
import type { ChronicleData } from './api/client';
import { cultureColor } from './countries';
import { dialectColor, dialectReadout, dialectRow, languagesRow, tonguesLegend, tonguesPalette } from './tongues';

const culture = (id: number, name: string) => ({ id, name }) as CultureRow;
const CULTURES = [culture(1, 'Ostran'), culture(2, 'Velmic')];

/** Ostran is spoken in Ostra (the standard) and in Kor; Velmic in Velm and by a minority in Kor. */
const DATA: TonguesData = {
  countries: [
    { id: 1, languages: [{ culture: 1, people: 9000, pct: 100, dialect: 1 }], text: 'Ostra speaks Ostran, and nothing else.' },
    { id: 2, languages: [{ culture: 2, people: 4000, pct: 100, dialect: 2 }], text: 'Velm speaks Velmic, and nothing else.' },
    {
      id: 3,
      languages: [
        { culture: 1, people: 6000, pct: 92.5, dialect: 3 },
        { culture: 2, people: 500, pct: 7.5, dialect: 2 },
      ],
      text: 'Kor speaks Kor Ostran, its own kind of Ostran: 93% of its people do.',
    },
  ],
  minorities: [{ name: 'Velmark', lon: 4, lat: 5, country: 3, culture: 2, areaKm2: 800, people: 500, pct: 7.5, kin: 2, note: 'A part of Kor where Velmic is spoken, by some 500 people. It is the language of Velm.' }],
  dialects: [
    { id: 1, culture: 1, country: 1, name: 'High Ostran', speakers: 9000, standard: true, words: [], note: 'Ostran as it is spoken in Ostra, where it comes from.' },
    { id: 2, culture: 2, country: 2, name: 'Velmic', speakers: 4500, standard: true, words: [], note: 'Velmic as it is spoken in Velm, where it comes from.' },
    { id: 3, culture: 1, country: 3, name: 'Kor Ostran', speakers: 6000, words: [{ means: 'water', standard: 'bosh', local: 'vosh' }], note: 'Ostran as it is spoken in Kor: they say “vosh” for water (not “bosh”).' },
  ],
};

describe('languages and dialects', () => {
  it('gives a language one hue and its dialects shades of it', () => {
    expect(dialectColor(DATA.dialects[0], DATA.dialects)).toEqual(cultureColor(1));
    const shade = dialectColor(DATA.dialects[2], DATA.dialects);
    expect(shade).not.toEqual(cultureColor(1));
    // Lighter than the standard, channel by channel.
    expect(shade.every((v, k) => v >= cultureColor(1)[k])).toBe(true);
    expect([...tonguesPalette(DATA).keys()]).toEqual([1, 2, 3]);
  });

  it('keys the layer by language, the most spoken first', () => {
    expect(tonguesLegend(DATA, CULTURES).map((i) => [i.name, i.note])).toEqual([
      ['Ostran', '2 dialects · 15,000'],
      ['Velmic', 'one speech · 4,500'],
    ]);
  });

  it('reads out the dialect under the pointer', () => {
    expect(dialectReadout(DATA, 3)).toBe('Kor Ostran · 6,000 speakers · “vosh” for water, not “bosh”');
    expect(dialectReadout(DATA, 1)).toBe('High Ostran · 9,000 speakers');
    expect(dialectReadout(DATA, 255)).toBeNull();
    expect(dialectReadout(DATA, 0)).toBeNull();
  });

  it('fills the card of a country with more than one language', () => {
    expect(languagesRow(DATA, 3, CULTURES)).toEqual([['Languages', 'Ostran 93% · Velmic 7.5%', 'Minorities in Velmark (Velmic, 500)']]);
    expect(languagesRow(DATA, 1, CULTURES)).toEqual([]);
    expect(languagesRow(undefined, 3, CULTURES)).toEqual([]);
    expect(dialectRow(DATA, 3, 1)).toEqual([['Dialect', 'Kor Ostran', '“vosh” for water, not “bosh”']]);
    expect(dialectRow(DATA, 1, 1)).toEqual([]);
  });

  it('names the minority regions on the map and lets the search find them', () => {
    const chronicle = { ruins: [], holy: [], tongues: DATA } as unknown as ChronicleData;
    expect(chronicleLabels(chronicle, false, false, true).map((l) => l.text)).toEqual(['◍ Velmark']);
    expect(chronicleLabels(chronicle, false, false)).toEqual([]);
    expect(chronicleFound(chronicle).map((f) => f.name)).toEqual(['Velmark']);
  });
});
