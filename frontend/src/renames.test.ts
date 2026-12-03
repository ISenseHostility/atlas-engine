import { describe, expect, it } from 'vitest';
import type { CityRow, CountryRow, DepositRow, FeatureRow, SightRow } from './api/client';
import { namedNear, namedThings, thingsByKey } from './renames';

const countries = [
  { id: 1, key: 'c100', name: 'Monora', capital: 'Vel Tarin', capitalKey: 't100', lon: 10, lat: 0, labelLon: 12, labelLat: 2, culture: 1, peak: { key: 'k7', name: 'Mount Ash', lon: 14, lat: 3, height: 3000 } },
  { id: 2, name: 'Tarsis', capital: 'Monar', lon: 100, lat: 45, labelLon: 101, labelLat: 44, culture: 0 },
] as CountryRow[];
const cities = [
  { key: 't200', name: 'Tarn', lon: 12, lat: 0, country: 1, population: 1 },
  { key: 't201', name: 'Drift', lon: -179, lat: 10, country: 0, population: 1 },
] as CityRow[];
const features = [
  { kind: 'river', key: 'p-river-5', name: 'Zionel', lon: 30, lat: 10, size: 2224, path: [[28, 10], [30, 10], [32, 12]] },
  { kind: 'sea', key: 'p-sea-9', name: 'Faneth Sea', lon: 50, lat: 0, size: 1_000_000 },
] as FeatureRow[];
const sights = [{ kind: 'volcano', key: 's-volcano-7', name: 'Mount Ash', lon: 14, lat: 3, note: '', major: true }] as SightRow[];
const deposits = [{ key: 'd3', kind: 'ore', what: 'iron', name: 'Ash Mines', lon: 13, lat: 1, richness: 0.9, country: 1, note: '' }] as DepositRow[];
const world = { countries, cities, features, sights, deposits, cultures: [{ id: 1, key: 'u4', name: 'Monoran', areaKm2: 1, speakers: 1 }] };

describe('what has a name', () => {
  const list = namedThings(world);

  it('is everything in the tables, each with its key and what it is', () => {
    const byKey = thingsByKey(list);
    expect(byKey.get('c100')).toEqual({ kind: 'Country', name: 'Monora' });
    expect(byKey.get('t100')).toEqual({ kind: 'Capital of Monora', name: 'Vel Tarin' });
    expect(byKey.get('t200')).toEqual({ kind: 'City in Monora', name: 'Tarn' });
    expect(byKey.get('t201')).toEqual({ kind: 'City', name: 'Drift' });
    expect(byKey.get('p-river-5')).toEqual({ kind: 'River', name: 'Zionel' });
    expect(byKey.get('s-volcano-7')).toEqual({ kind: 'Volcano', name: 'Mount Ash' });
    expect(byKey.get('d3')).toEqual({ kind: 'Deposit', name: 'Ash Mines' });
    expect(byKey.get('k7')).toEqual({ kind: 'Highest point of Monora', name: 'Mount Ash' });
    expect(byKey.get('u4')).toEqual({ kind: 'Culture', name: 'Monoran' });
    // An older server gives no keys: those rows are listed, and cannot be renamed.
    expect(list.find((n) => n.name === 'Tarsis')?.key).toBeUndefined();
    expect(byKey.size).toBe(10);
  });

  it('is empty for an empty world', () => {
    expect(namedThings({})).toEqual([]);
  });
});

describe('what a click means', () => {
  const list = namedThings(world);

  it('is the nearest name within reach, whatever its kind', () => {
    expect(namedNear(list, 10.2, 0.1, 2)?.thing.name).toBe('Vel Tarin');
    expect(namedNear(list, 11.8, 0.1, 2)?.thing.name).toBe('Tarn');
    expect(namedNear(list, 12.9, 0.9, 2)?.thing.name).toBe('Ash Mines');
    expect(namedNear(list, 14, 3.2, 2)?.thing.kind).toBe('Volcano');
    expect(namedNear(list, 50, 1, 2)?.thing.name).toBe('Faneth Sea');
    expect(namedNear(list, 179.5, 10, 2)?.thing.name).toBe('Drift');
    expect(namedNear(list, 70, -40, 2)).toBeNull();
  });

  it('is never a country, a culture or a highest point: those have no spot of their own', () => {
    // On the spot where the name of Monora stands.
    expect(namedNear(list, 12, 2, 0.5)).toBeNull();
    expect(namedNear(list, 101, 44, 0.5)).toBeNull();
  });

  it('finds a river by where its name runs, and says which point was near', () => {
    const hit = namedNear(list, 32.2, 12.1, 1)!;
    expect(hit.thing.name).toBe('Zionel');
    expect([hit.lon, hit.lat]).toEqual([32, 12]);
  });

  it('leaves out what is not drawn', () => {
    const towns = (n: { label?: string }) => n.label === 'capital' || n.label === 'city';
    expect(namedNear(list, 12.9, 0.9, 2, towns)?.thing.name).toBe('Tarn');
    expect(namedNear(list, 50, 1, 2, towns)).toBeNull();
  });
});
