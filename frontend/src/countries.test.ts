import { describe, expect, it } from 'vitest';
import {
  bordersVisible,
  capitalRing,
  countriesLegend,
  countryColor,
  countryReadout,
  cultureColor,
  sightNear,
  toHex,
  COUNTRY_UNCLAIMED,
  COUNTRY_WATER,
  declutter,
  featureExtent,
  formatPeople,
  labelCentred,
  labelShows,
  mapLabels,
  placeNear,
} from './countries';

describe('country readout', () => {
  const row = { id: 17, name: 'Veloria', capital: 'Keth Varo', lon: 0, lat: 0, labelLon: 2, labelLat: 1, areaKm2: 1240000.4, habitability: 0.5234, color: 3, culture: 1 };
  const rows = [{ ...row, population: 4_230_000, capitalPopulation: 212_000 }];

  it('gives the name, area, people and habitability of a country', () => {
    expect(countryReadout(17, rows)).toBe('Veloria · 1,240,000 km² · 4.23 million people · habitability 0.52');
  });

  it('leaves the people out when nobody was counted', () => {
    expect(countryReadout(17, [{ ...row, population: 0, capitalPopulation: 0 }])).toBe('Veloria · 1,240,000 km² · habitability 0.52');
  });

  it('says when land belongs to no one, and nothing over water', () => {
    expect(countryReadout(COUNTRY_UNCLAIMED, rows)).toBe('unclaimed');
    expect(countryReadout(COUNTRY_WATER, rows)).toBeNull();
  });

  it('says nothing for an id the table does not hold', () => {
    expect(countryReadout(9, rows)).toBeNull();
  });
});

describe('countries legend', () => {
  it('sums the map up in two lines', () => {
    expect(countriesLegend({ countries: 40, claimedPct: 71.34 })).toEqual(['40 countries', '71.3% of land claimed']);
    expect(countriesLegend({ countries: 1, claimedPct: 5 })).toEqual(['1 country', '5.0% of land claimed']);
  });

  it('copes with a map that has no countries', () => {
    expect(countriesLegend({})).toEqual(['0 countries', '0.0% of land claimed']);
  });

  it('adds the people, the roads and the named places once they exist', () => {
    expect(countriesLegend({ countries: 3, claimedPct: 60, population: 5e8, roadKm: 208422, places: 217, cultures: 8, sights: 65 })).toEqual([
      '3 countries',
      '60.0% of land claimed',
      '500 million people',
      '208,422 km of road',
      '217 named places',
      '8 cultures',
      '65 sights',
    ]);
  });
});

describe('head counts', () => {
  it('reads large numbers in words and keeps three digits', () => {
    expect(formatPeople(4_230_000)).toBe('4.23 million');
    expect(formatPeople(42_000_000)).toBe('42 million');
    expect(formatPeople(500e6)).toBe('500 million');
    expect(formatPeople(120e6)).toBe('120 million');
    expect(formatPeople(1.05e9)).toBe('1.05 billion');
    expect(formatPeople(85_300)).toBe('85,300');
    expect(formatPeople(0)).toBe('0');
  });
});

describe('country colours', () => {
  it('gives the first ten indices ten different colours', () => {
    expect(new Set(Array.from({ length: 10 }, (_, i) => countryColor(i).join())).size).toBe(10);
  });

  it('gives any index a valid colour', () => {
    for (const i of [0, 9, 10, 57]) for (const c of countryColor(i)) expect(Number.isInteger(c) && c >= 0 && c <= 255).toBe(true);
  });
});

describe('when borders are drawn', () => {
  it('never before the countries exist, nor on a drift frame', () => {
    expect(bordersVisible(true, 'terrain', false, false)).toBe(false);
    expect(bordersVisible(false, 'countries', false, false)).toBe(false);
    expect(bordersVisible(true, 'terrain', true, true)).toBe(false);
  });

  it('always on the Countries layer, elsewhere only when switched on', () => {
    expect(bordersVisible(false, 'countries', true, false)).toBe(true);
    expect(bordersVisible(false, 'terrain', true, false)).toBe(false);
    expect(bordersVisible(true, 'biomes', true, false)).toBe(true);
  });
});

describe('capital marker', () => {
  it('is a closed ring of twelve points', () => {
    const ring = capitalRing(10, 20);
    expect(ring).toHaveLength(13);
    expect(ring[12]).toEqual(ring[0]);
  });

  it('stays finite at the poles and on the antimeridian', () => {
    for (const [lon, lat] of [[0, 90], [0, -90], [180, 0], [-180, 45]]) {
      for (const p of capitalRing(lon, lat)) expect(p.every(Number.isFinite) && Math.abs(p[1]) <= Math.PI / 2).toBe(true);
    }
  });
});

describe('names on the map', () => {
  const rows = [
    { id: 1, name: 'Veloria', capital: 'Keth Varo', lon: 10, lat: 20, labelLon: 12, labelLat: 22, areaKm2: 1, habitability: 0.5, color: 0, population: 2e6, capitalPopulation: 85_300, culture: 1 },
    { id: 2, name: 'Osulai', capital: 'Timoa', lon: -40, lat: -5, labelLon: -42, labelLat: -6, areaKm2: 1, habitability: 0.5, color: 1, population: 0, capitalPopulation: 0, culture: 2 },
  ];
  const cities = [{ name: 'Lusani', lon: 11, lat: 21, country: 1, population: 12_300 }];
  const features = [
    { kind: 'sea' as const, name: 'Faneth Sea', lon: 30, lat: 40, size: 1_000_000 },
    { kind: 'ocean' as const, name: 'Pikey Ocean', lon: -120, lat: 0, size: 90_000_000 },
    { kind: 'river' as const, name: 'Zionel', lon: 5, lat: 5, size: 2224 },
  ];

  it('lists countries first, then capitals, then cities', () => {
    expect(mapLabels(rows, cities)).toEqual([
      { text: 'Veloria', lon: 12, lat: 22, kind: 'country' },
      { text: 'Osulai', lon: -42, lat: -6, kind: 'country' },
      { text: 'Keth Varo', lon: 10, lat: 20, kind: 'capital' },
      { text: 'Timoa', lon: -40, lat: -5, kind: 'capital' },
      { text: 'Lusani', lon: 11, lat: 21, kind: 'city' },
    ]);
  });

  it('puts the geography between the countries and the towns, the largest first', () => {
    const labels = mapLabels(rows, cities, features);
    expect(labels.map((l) => l.text)).toEqual(['Veloria', 'Osulai', 'Pikey Ocean', 'Zionel', 'Faneth Sea', 'Keth Varo', 'Timoa', 'Lusani']);
    expect(labels[2]).toEqual({ text: 'Pikey Ocean', lon: -120, lat: 0, kind: 'ocean', extent: featureExtent(features[1]) });
  });

  const sights = [
    { kind: 'volcano' as const, name: 'Mount Ash', lon: 10.2, lat: 20.1, note: '3,000 m · a volcano over a hotspot', major: false },
    { kind: 'trench' as const, name: 'Zazuas Deep', lon: -100, lat: 5, note: '9,142 m deep · the deepest point of the sea', major: true },
  ];

  it('pins the record-holding sights before the capitals and the others after them', () => {
    const labels = mapLabels(rows, cities, features, sights);
    expect(labels.map((l) => l.text)).toEqual(['Veloria', 'Osulai', 'Pikey Ocean', 'Zionel', 'Faneth Sea', '▼ Zazuas Deep', 'Keth Varo', 'Timoa', '▲ Mount Ash', 'Lusani']);
    expect(labels[5]).toEqual({ text: '▼ Zazuas Deep', lon: -100, lat: 5, kind: 'sight', sight: 'trench', major: true });
  });

  it('shows the greatest sights from far out and the rest closer in', () => {
    expect(labelShows('sight', 2.8, 0, true)).toBe(true); // the whole planet on the flat map
    expect(labelShows('sight', 4, 0, false)).toBe(false);
    expect(labelShows('sight', 10, 0, false)).toBe(true);
    expect(labelShows('sight', 2, 0, true)).toBe(false);
    expect(labelCentred('sight')).toBe(false);
  });

  it('reads out the sight under the pointer with its note', () => {
    expect(sightNear(10, 20, sights)).toBe('Mount Ash · 3,000 m · a volcano over a hotspot');
    expect(sightNear(50, 50, sights)).toBeNull();
    expect(sightNear(0, 0, [])).toBeNull();
  });

  it('gives every culture a colour of its own', () => {
    const colours = new Set(Array.from({ length: 30 }, (_, i) => toHex(cultureColor(i + 1))));
    expect(colours.size).toBe(30);
    for (const c of colours) expect(c).toMatch(/^#[0-9a-f]{6}$/);
  });

  it('sizes an area by the side of its square and a river by its length', () => {
    expect(featureExtent(features[0])).toBeCloseTo(1000 / 111.2, 6);
    expect(featureExtent(features[2])).toBeCloseTo(20, 6);
  });

  it('names a piece of geography once it is large enough on screen', () => {
    const sea = featureExtent(features[0]); // about 9°
    expect(labelShows('sea', 4, sea)).toBe(false); // 36 px across
    expect(labelShows('sea', 8, sea)).toBe(true); // 72 px across
    // An ocean shows on the whole planet and steps back once it fills the screen many times over.
    const ocean = featureExtent(features[1]); // about 85°
    expect(labelShows('ocean', 3, ocean)).toBe(true);
    expect(labelShows('ocean', 60, ocean)).toBe(false);
    expect(labelShows('island', 10, 0)).toBe(false);
  });

  it('centres the name of an area and sets a town\'s beside its marker', () => {
    expect(labelCentred('country')).toBe(true);
    expect(labelCentred('range')).toBe(true);
    expect(labelCentred('capital')).toBe(false);
    expect(labelCentred('city')).toBe(false);
  });

  it('shows more kinds of name the closer you look', () => {
    // pixels per degree: the whole planet on screen is about 3, a continent about 10
    expect(labelShows('country', 2)).toBe(true);
    expect(labelShows('capital', 2)).toBe(false);
    expect(labelShows('capital', 6)).toBe(true);
    expect(labelShows('city', 6)).toBe(false);
    expect(labelShows('city', 10)).toBe(true);
  });

  it('drops a label that would cover one placed before it', () => {
    const boxes = [
      { x: 0, y: 0, w: 50, h: 12 },
      { x: 40, y: 5, w: 50, h: 12 }, // overlaps the first
      { x: 100, y: 0, w: 50, h: 12 },
      { x: 60, y: 14, w: 30, h: 12 }, // free: the second was dropped
    ];
    expect(declutter(boxes)).toEqual([true, false, true, true]);
    expect(declutter([])).toEqual([]);
  });

  it('lets a name that lies under the others neither cover nor give way', () => {
    const boxes = [
      { x: 0, y: 0, w: 50, h: 12 },
      { x: 10, y: 0, w: 200, h: 20, under: true }, // a continent, across everything
      { x: 100, y: 0, w: 50, h: 12 },
    ];
    expect(declutter(boxes)).toEqual([true, true, true]);
  });

  it('names the capital or city under the pointer', () => {
    expect(placeNear(10.3, 20.2, rows, cities)).toBe('Keth Varo · capital of Veloria · 85,300 people');
    expect(placeNear(11.2, 21.1, rows, cities)).toBe('Lusani · 12,300 people');
    expect(placeNear(-40, -5, rows, cities)).toBe('Timoa · capital of Osulai');
    expect(placeNear(60, 60, rows, cities)).toBeNull();
    expect(placeNear(0, 0, [], [])).toBeNull();
  });
});
