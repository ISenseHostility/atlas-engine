import { describe, expect, it } from 'vitest';
import {
  bordersVisible,
  capitalRing,
  countriesLegend,
  countryColor,
  countryReadout,
  COUNTRY_UNCLAIMED,
  COUNTRY_WATER,
  declutter,
  labelShows,
  mapLabels,
  placeNear,
} from './countries';

describe('country readout', () => {
  const rows = [{ id: 17, name: 'Veloria', capital: 'Keth Varo', lon: 0, lat: 0, labelLon: 2, labelLat: 1, areaKm2: 1240000.4, habitability: 0.5234, color: 3 }];

  it('gives the name, area and habitability of a country', () => {
    expect(countryReadout(17, rows)).toBe('Veloria · 1,240,000 km² · habitability 0.52');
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
    { id: 1, name: 'Veloria', capital: 'Keth Varo', lon: 10, lat: 20, labelLon: 12, labelLat: 22, areaKm2: 1, habitability: 0.5, color: 0 },
    { id: 2, name: 'Osulai', capital: 'Timoa', lon: -40, lat: -5, labelLon: -42, labelLat: -6, areaKm2: 1, habitability: 0.5, color: 1 },
  ];
  const cities = [{ name: 'Lusani', lon: 11, lat: 21, country: 1 }];

  it('lists countries first, then capitals, then cities', () => {
    expect(mapLabels(rows, cities)).toEqual([
      { text: 'Veloria', lon: 12, lat: 22, kind: 'country' },
      { text: 'Osulai', lon: -42, lat: -6, kind: 'country' },
      { text: 'Keth Varo', lon: 10, lat: 20, kind: 'capital' },
      { text: 'Timoa', lon: -40, lat: -5, kind: 'capital' },
      { text: 'Lusani', lon: 11, lat: 21, kind: 'city' },
    ]);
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

  it('names the capital or city under the pointer', () => {
    expect(placeNear(10.3, 20.2, rows, cities)).toBe('Keth Varo · capital of Veloria');
    expect(placeNear(11.2, 21.1, rows, cities)).toBe('Lusani');
    expect(placeNear(60, 60, rows, cities)).toBeNull();
    expect(placeNear(0, 0, [], [])).toBeNull();
  });
});
