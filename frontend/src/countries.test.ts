import { describe, expect, it } from 'vitest';
import type { CityRow, CountryRow, DepositRow } from './api/client';
import {
  bordersVisible,
  capitalRing,
  cardExtras,
  countriesLegend,
  countryColor,
  countryFacts,
  formatDensity,
  listNames,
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
  labelMarked,
  labelShows,
  mapLabels,
  placeNear,
  PORT_MARK,
  withPortFlags,
} from './countries';
import { DEPOSIT_MARK } from './resources';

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

  it('adds the ports, the sea routes and the deposits from a server that has them', () => {
    expect(countriesLegend({ countries: 3, claimedPct: 60, ports: 41, laneKm: 88210.4, deposits: 1 })).toEqual([
      '3 countries',
      '60.0% of land claimed',
      '41 ports',
      '88,210 km of sea routes',
      '1 deposit',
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

  it('hands on the line a river or a range is named along', () => {
    const path: [number, number][] = [[4, 4], [5, 5], [6, 5]];
    const labels = mapLabels([], [], [{ ...features[2], path }, { ...features[0], path: [[1, 1]] }]);
    expect(labels.find((l) => l.text === 'Zionel')?.path).toBe(path);
    // A line of one point is no line: the name stands at its point.
    expect(labels.find((l) => l.text === 'Faneth Sea')).not.toHaveProperty('path');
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

  const deposits: DepositRow[] = [
    { key: 'd1', kind: 'coal', what: 'coal', name: 'Vel Coalfield', lon: 14, lat: 24, richness: 0.6, country: 1, note: '' },
    { key: 'd2', kind: 'ore', what: 'iron', name: 'Karth Mines', lon: 16, lat: 26, richness: 0.75, country: 1, note: '' },
    { key: 'd3', kind: 'salt', what: 'salt', name: 'Tam Saltworks', lon: -44, lat: -8, richness: 0.3, country: 2, note: '' },
  ];

  it('pins the richest deposits after the record sights and the rest after the other sights', () => {
    const labels = mapLabels(rows, cities, [], sights, undefined, deposits);
    expect(labels.map((l) => l.text)).toEqual([
      'Veloria',
      'Osulai',
      '▼ Zazuas Deep',
      `${DEPOSIT_MARK.ore} Karth Mines`,
      'Keth Varo',
      'Timoa',
      '▲ Mount Ash',
      `${DEPOSIT_MARK.coal} Vel Coalfield`,
      `${DEPOSIT_MARK.salt} Tam Saltworks`,
      'Lusani',
    ]);
    expect(labels[3]).toEqual({ text: `${DEPOSIT_MARK.ore} Karth Mines`, lon: 16, lat: 26, kind: 'deposit', deposit: 'ore', major: true });
    expect(labels[7].major).toBe(false);
  });

  it('shows a deposit as it shows a sight: the richest from far out, its mark on the spot', () => {
    expect(labelShows('deposit', 2.8, 0, true)).toBe(true);
    expect(labelShows('deposit', 4, 0, false)).toBe(false);
    expect(labelShows('deposit', 10, 0, false)).toBe(true);
    expect(labelCentred('deposit')).toBe(false);
    expect(labelMarked('deposit')).toBe(true);
    expect(labelMarked('sight')).toBe(true);
    expect(labelMarked('city')).toBe(false);
  });

  it('sets an anchor before the name of a town with a harbour', () => {
    const labels = mapLabels([{ ...rows[0], capitalPort: true }, rows[1]], [{ ...cities[0], port: true }, { name: 'Inland', lon: 0, lat: 0, country: 2, population: 1, port: false }]);
    expect(labels.map((l) => l.text)).toEqual(['Veloria', 'Osulai', `${PORT_MARK} Keth Varo`, 'Timoa', `${PORT_MARK} Lusani`, 'Inland']);
    expect(labels[2]).toEqual({ text: `${PORT_MARK} Keth Varo`, lon: 10, lat: 20, kind: 'capital', port: true });
    expect(labels[3]).toEqual({ text: 'Timoa', lon: -40, lat: -5, kind: 'capital' });
  });

  it('marks the towns the list of harbours names by their number', () => {
    // Capitals are numbered first, in table order, then the cities.
    const world = withPortFlags({ countries: rows, cities, ports: [{ site: 1, lon: -40.1, lat: -5, harbour: 0.8 }, { site: 2, lon: 11, lat: 21.1, harbour: 0.4 }], key: 'k' });
    expect((world.countries as CountryRow[]).map((c) => c.capitalPort)).toEqual([undefined, true]);
    expect((world.cities as CityRow[]).map((c) => c.port)).toEqual([true]);
    expect(world.key).toBe('k');
    // The rows it was given are left as they were.
    expect(rows[1]).not.toHaveProperty('capitalPort');
    // Nothing to mark: the same world comes back.
    const plain = { countries: rows, cities };
    expect(withPortFlags(plain)).toBe(plain);
    expect(withPortFlags({ ...plain, ports: [] }).countries).toBe(rows);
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

  it('gives the same km more degrees on a smaller planet', () => {
    expect(featureExtent(features[0], 6371 / 2)).toBeCloseTo(2 * featureExtent(features[0]), 9);
    expect(mapLabels(rows, cities, features, [], 6371 / 2)[2].extent).toBeCloseTo(2 * featureExtent(features[1]), 9);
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

  it('lets a name along a line cover only what its parts cover', () => {
    // A slanted name: its whole box is wide and tall, the letters fill a band across it.
    const slanted = {
      x: 0,
      y: 0,
      w: 100,
      h: 100,
      parts: [
        { x: 0, y: 0, w: 40, h: 40 },
        { x: 30, y: 30, w: 40, h: 40 },
        { x: 60, y: 60, w: 40, h: 40 },
      ],
    };
    const corner = { x: 75, y: 5, w: 20, h: 12 }; // inside the box, clear of the letters
    const onIt = { x: 40, y: 40, w: 20, h: 12 };
    expect(declutter([slanted, corner, onIt])).toEqual([true, true, false]);
    // And the other way round: it gives way to a name its letters would cover, not to one in its empty corner.
    expect(declutter([corner, slanted])).toEqual([true, true]);
    expect(declutter([onIt, slanted])).toEqual([true, false]);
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

  it('says when the town under the pointer is a port', () => {
    expect(placeNear(10.3, 20.2, [{ ...rows[0], capitalPort: true }], [])).toBe('Keth Varo · capital of Veloria · 85,300 people · port');
    expect(placeNear(11.2, 21.1, [], [{ ...cities[0], port: true }])).toBe('Lusani · 12,300 people · port');
    expect(placeNear(-40, -5, [{ ...rows[1], capitalPort: true }], [])).toBe('Timoa · capital of Osulai · port');
  });
});

describe('what a country card says', () => {
  const base = { labelLon: 0, labelLat: 0, habitability: 0.5, capitalPopulation: 100_000 };
  const rows = [
    {
      ...base,
      id: 1,
      name: 'Veloria',
      capital: 'Keth Varo',
      lon: 4,
      lat: 5,
      areaKm2: 500_000,
      color: 3,
      culture: 1,
      population: 6_000_000,
      neighbours: [3, 2, 9],
      landlocked: true,
      peak: { name: 'Mount Asha', lon: 6, lat: 7, height: 3210, range: 'Grey Range' },
      river: { name: 'Tarasel', km: 410, totalKm: 1240, lon: 8, lat: 9 },
    },
    { ...base, id: 2, name: 'Tarsis', capital: 'Monar', lon: 0, lat: 0, areaKm2: 100_000, color: 1, culture: 1, population: 3_000_000 },
    { ...base, id: 3, name: 'Orsa', capital: 'Orsk', lon: 0, lat: 0, areaKm2: 100_000, color: 2, culture: 2, population: 1_000_000 },
  ];
  const cities = [
    { name: 'Small', lon: 1, lat: 1, country: 1, population: 20_000 },
    { name: 'Large', lon: 2, lat: 2, country: 1, population: 300_000 },
    { name: 'Middle', lon: 3, lat: 3, country: 1, population: 90_000 },
    { name: 'Abroad', lon: 4, lat: 4, country: 2, population: 900_000 },
  ];
  const cultures = [
    { id: 1, name: 'Veloric', areaKm2: 1, speakers: 9_000_000 },
    { id: 2, name: 'Orsan', areaKm2: 1, speakers: 1_000_000 },
  ];

  it('gathers the people, the language, the towns and the neighbours', () => {
    const facts = countryFacts(1, rows, cities, cultures, 2)!;
    expect(facts.name).toBe('Veloria');
    expect(facts.color).toBe(toHex(countryColor(3)));
    expect(facts.capital).toEqual({ name: 'Keth Varo', lon: 4, lat: 5, people: 100_000, meaning: '' });
    expect(facts.worldPct).toBeCloseTo(60);
    expect(facts.density).toBeCloseTo(12);
    expect(facts.language).toEqual({ name: 'Veloric', speakers: 9_000_000, sharedWith: ['Tarsis'], origin: '', words: [] });
    // Its own towns only, largest first, cut to the number asked for; the count is of them all.
    expect(facts.cities.map((c) => c.name)).toEqual(['Large', 'Middle']);
    expect(facts.cityCount).toBe(3);
    // In the server's order, the longest border first; an id that is no country is left out.
    expect(facts.neighbours).toEqual([
      { id: 3, name: 'Orsa' },
      { id: 2, name: 'Tarsis' },
    ]);
    expect(facts.landlocked).toBe(true);
    expect(facts.peak).toEqual({ name: 'Mount Asha', lon: 6, lat: 7, height: 3210, range: 'Grey Range', meaning: '' });
    expect(facts.river).toEqual({ name: 'Tarasel', lon: 8, lat: 9, km: 410, totalKm: 1240 });
  });

  it('copes with a country the server said little about', () => {
    const facts = countryFacts(3, rows)!;
    expect(facts.language).toBeNull();
    expect(facts.cities).toEqual([]);
    expect(facts.neighbours).toEqual([]);
    expect(facts.landlocked).toBe(false);
    expect(facts.peak).toBeNull();
    expect(facts.river).toBeNull();
    expect(countryFacts(99, rows)).toBeNull();
  });

  it('says nothing of resources, deposits or ports the server did not send', () => {
    const facts = countryFacts(1, rows, cities, cultures)!;
    expect(facts.resources).toBeNull();
    expect(facts.deposits).toBeNull();
    expect(facts.ports).toBeNull();
  });

  const deposits: DepositRow[] = [
    { key: 'd1', kind: 'coal', what: 'coal', name: 'Vel Coalfield', lon: 14, lat: 24, richness: 0.4, country: 1, note: '' },
    { key: 'd2', kind: 'ore', what: 'iron', name: 'Karth Mines', lon: 16, lat: 26, richness: 0.9, country: 1, contested: [1, 3], note: '' },
    { key: 'd3', kind: 'ore', what: '', name: 'Lost Mines', lon: 0, lat: 0, richness: 0.5, country: 1, contested: [1, 77], note: '' },
    { key: 'd4', kind: 'salt', what: 'salt', name: 'Tam Saltworks', lon: -44, lat: -8, richness: 0.3, country: 2, note: '' },
  ];

  it('lists its shares of the resources, its deposits and its ports', () => {
    const withSea = [{ ...rows[0], capitalPort: true, resources: { ore: 12.4, coal: 0.3, salt: 4, soil: 0 } }, rows[1], rows[2]];
    const towns = [{ ...cities[0], port: true }, cities[1], { ...cities[2], port: true }, { ...cities[3], port: true }];
    const facts = countryFacts(1, withSea, towns, cultures, 5, { deposits })!;
    expect(facts.resources).toEqual([
      { key: 'ore', pct: 12.4 },
      { key: 'salt', pct: 4 },
    ]);
    // Its own deposits, the richest first; a disputed one names the other country.
    expect(facts.deposits).toEqual([
      { name: 'Karth Mines', lon: 16, lat: 26, kind: 'ore', what: 'iron', disputedWith: 'Orsa' },
      { name: 'Lost Mines', lon: 0, lat: 0, kind: 'ore', what: 'ore', disputedWith: 'a neighbour' },
      { name: 'Vel Coalfield', lon: 14, lat: 24, kind: 'coal', what: 'coal', disputedWith: '' },
    ]);
    // The capital first, then its own port towns, the largest first.
    expect(facts.ports).toEqual([
      { name: 'Keth Varo', lon: 4, lat: 5, people: 100_000 },
      { name: 'Middle', lon: 3, lat: 3, people: 90_000 },
      { name: 'Small', lon: 1, lat: 1, people: 20_000 },
    ]);
  });

  it('knows a country with no port or deposit from a server that sent none', () => {
    // Another country has a port, so the server marks them: this one has none.
    expect(countryFacts(1, [rows[0], { ...rows[1], capitalPort: true }, rows[2]], cities)!.ports).toEqual([]);
    expect(countryFacts(3, rows, cities, cultures, 5, { deposits, knowsPorts: true })!.ports).toEqual([]);
    expect(countryFacts(3, rows, cities, cultures, 5, { deposits })!.deposits).toEqual([]);
    expect(countryFacts(1, [{ ...rows[0], resources: { ore: 0.2, coal: 0, salt: 0, soil: 0.9 } }])!.resources).toEqual([]);
  });

  it('reads from the manifest whether the server told of deposits and ports', () => {
    expect(cardExtras({})).toEqual({ deposits: undefined, knowsPorts: false });
    expect(cardExtras({ deposits, ports: [] })).toEqual({ deposits, knowsPorts: true });
    // A world with no sea and no ore: the lists are empty or left out, the counts say the server looked.
    expect(cardExtras({ deposits: null, ports: null, stats: { ports: 0, deposits: 0 } })).toEqual({ deposits: [], knowsPorts: true });
    expect(cardExtras({ stats: { countries: 4 } })).toEqual({ deposits: undefined, knowsPorts: false });
  });

  it('writes densities and lists of names', () => {
    expect(formatDensity(31.4)).toBe('31 per km²');
    expect(formatDensity(4.26)).toBe('4.3 per km²');
    expect(formatDensity(0.126)).toBe('0.13 per km²');
    expect(listNames([])).toBe('');
    expect(listNames(['Vel'])).toBe('Vel');
    expect(listNames(['Vel', 'Orsa'])).toBe('Vel and Orsa');
    expect(listNames(['Vel', 'Orsa', 'Tam'])).toBe('Vel, Orsa and Tam');
    expect(listNames(['Vel', 'Orsa', 'Tam', 'Rin'], 'other countries')).toBe('Vel, Orsa and 2 other countries');
  });
});
