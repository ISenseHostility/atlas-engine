import { describe, expect, it } from 'vitest';
import type { CityRow, CountryRow, CultureRow, DepositRow, FeatureRow, SightRow } from './api/client';
import { buildIndex, fold, matchScore, scaleFor, search } from './search';

const country = (id: number, name: string, capital: string, extra: Partial<CountryRow> = {}): CountryRow => ({
  id,
  name,
  capital,
  labelLon: 10 * id,
  labelLat: 5,
  lon: 10 * id + 1,
  lat: 6,
  areaKm2: 1_000_000,
  habitability: 0.5,
  color: id,
  population: 1e6 * id,
  capitalPopulation: 1e5,
  culture: 1,
  ...extra,
});

const countries: CountryRow[] = [
  country(1, 'Monora', 'Vel Tarin', { peak: { name: 'Mount Asha', lon: 12, lat: 7, height: 3210 } }),
  country(2, 'Tarsis', 'Monar', { peak: { name: 'Mount Orrin', lon: 22, lat: 7, height: 5100 }, culture: 2 }),
];
const cities: CityRow[] = [
  { name: 'Tarn', lon: 3, lat: 4, country: 1, population: 40000 },
  { name: 'Port Monet', lon: 5, lat: 4, country: 0, population: 9000 },
];
const features: FeatureRow[] = [
  { kind: 'river', name: 'Tarasel', lon: 30, lat: 10, size: 1240 },
  { kind: 'ocean', name: 'Monic Ocean', lon: -100, lat: 0, size: 9e7 },
];
const sights: SightRow[] = [{ kind: 'peak', name: 'Mount Orrin', lon: 22, lat: 7, note: '5,100 m, the highest summit', major: true }];
const cultures: CultureRow[] = [
  { id: 1, name: 'Monoric', areaKm2: 2e6, speakers: 3e6 },
  { id: 3, name: 'Lost', areaKm2: 1, speakers: 1 },
];
const index = buildIndex({ countries, cities, features, sights, cultures });
const names = (typed: string, limit?: number) => search(index, typed, limit).map((f) => f.name);

describe('the index of names', () => {
  it('lists every kind of named place once', () => {
    const all = index.map((f) => f.name).sort();
    expect(all).toEqual(['Monar', 'Monic Ocean', 'Monora', 'Monoric', 'Mount Asha', 'Mount Orrin', 'Port Monet', 'Tarasel', 'Tarn', 'Tarsis', 'Vel Tarin'].sort());
  });

  it('says what each one is', () => {
    const detail = (name: string) => index.find((f) => f.name === name)!.detail;
    expect(detail('Monora')).toBe('Country · 1 million people');
    expect(detail('Vel Tarin')).toBe('Capital of Monora');
    expect(detail('Tarn')).toBe('City in Monora');
    expect(detail('Port Monet')).toBe('City');
    expect(detail('Tarasel')).toBe('River · 1,240 km');
    expect(detail('Monic Ocean')).toBe('Ocean · 90 million km²');
    expect(detail('Mount Asha')).toBe('Highest point of Monora · 3,210 m');
    // The pinned summit keeps its own line; the country's highest point does not list it twice.
    expect(detail('Mount Orrin')).toBe('Summit · 5,100 m, the highest summit');
    expect(detail('Monoric')).toBe('Culture and language · 3 million speakers in 1 country');
  });

  it('gives a country its id and an area its size', () => {
    const monora = index.find((f) => f.name === 'Monora')!;
    expect(monora.country).toBe(1);
    expect(monora.span).toBeGreaterThan(10);
    expect(index.find((f) => f.name === 'Tarn')!.span).toBe(0);
    expect(index.find((f) => f.name === 'Tarasel')!.span).toBeCloseTo(1240 / 111.2);
  });

  it('gives the same km more degrees on a smaller planet', () => {
    const small = buildIndex({ countries, cities, features, sights, cultures, radiusKm: 6371 / 2 });
    for (const name of ['Monora', 'Tarasel', 'Monic Ocean', 'Monoric']) {
      const span = (list: typeof index) => list.find((f) => f.name === name)!.span;
      expect(span(small)).toBeCloseTo(2 * span(index), 9);
    }
    expect(small.find((f) => f.name === 'Tarn')!.span).toBe(0);
  });
});

describe('ports and deposits in the index', () => {
  const deposits: DepositRow[] = [
    { key: 'd1', kind: 'ore', what: 'gold', name: 'Tarn Mines', lon: 40, lat: 9, richness: 0.9, country: 1, contested: [1, 2], note: '' },
    { key: 'd2', kind: 'salt', what: 'salt', name: 'Monar Saltworks', lon: 41, lat: 9, richness: 0.4, country: 2, note: 'salt from a dry lake' },
  ];
  const withSea = buildIndex({
    countries: [{ ...countries[0], capitalPort: true }, countries[1]],
    cities: [cities[0], { ...cities[1], port: true }],
    // The second capital is a port by the list of harbours only: it is town number 1.
    ports: [{ site: 1, lon: 21, lat: 6, harbour: 0.7 }],
    deposits,
  });
  const detail = (name: string) => withSea.find((f) => f.name === name)!.detail;

  it('marks a town with a harbour', () => {
    expect(detail('Vel Tarin')).toBe('Capital of Monora · port');
    expect(detail('Monar')).toBe('Capital of Tarsis · port');
    expect(detail('Port Monet')).toBe('City · port');
    expect(detail('Tarn')).toBe('City in Monora');
  });

  it('lists the deposits, after the sights and before the cities', () => {
    expect(detail('Tarn Mines')).toBe('Deposit · gold · rich, disputed between Monora and Tarsis');
    expect(detail('Monar Saltworks')).toBe('Deposit · salt from a dry lake');
    expect(withSea.find((f) => f.name === 'Tarn Mines')!.span).toBe(0);
    expect(search(withSea, 'tar').map((f) => f.name)).toEqual(['Tarsis', 'Tarn Mines', 'Tarn', 'Vel Tarin']);
  });

  it('has neither on a world whose server sent none', () => {
    expect(index.some((f) => f.detail.includes('port') || f.detail.startsWith('Deposit'))).toBe(false);
  });
});

describe('searching', () => {
  it('finds nothing for nothing', () => {
    expect(names('')).toEqual([]);
    expect(names('   ')).toEqual([]);
    expect(names('zzz')).toEqual([]);
  });

  it('puts the exact name first, then names that start with what was typed', () => {
    expect(names('monora')[0]).toBe('Monora');
    // "Mon": a country before an ocean before a capital before a culture; the word inside a name comes after.
    expect(names('mon')).toEqual(['Monora', 'Monic Ocean', 'Monar', 'Monoric', 'Port Monet']);
    expect(names('tar')).toEqual(['Tarsis', 'Tarasel', 'Tarn', 'Vel Tarin']);
  });

  it('ignores case and accents, and keeps to the limit', () => {
    expect(fold('  Mónora ')).toBe('monora');
    expect(names('MÓNORA')[0]).toBe('Monora');
    expect(names('mo', 2)).toHaveLength(2);
  });

  it('scores a match by where it falls in the name', () => {
    expect(matchScore('monora', 'monora')).toBe(0);
    expect(matchScore('monora', 'mon')).toBe(1);
    expect(matchScore('vel tarin', 'tar')).toBe(2);
    expect(matchScore('monora', 'nor')).toBe(3);
    expect(matchScore('monora', 'x')).toBe(-1);
  });
});

describe('the scale a found place is shown at', () => {
  it('fits an area into about half the view and shows a town close up', () => {
    expect(scaleFor(0, 800, 600)).toBe(14);
    expect(scaleFor(30, 800, 600)).toBeCloseTo(10);
    expect(scaleFor(0.5, 800, 600)).toBe(40);
  });
});
