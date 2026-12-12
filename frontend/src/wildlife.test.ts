import { describe, expect, it } from 'vitest';
import type { Realm, Species } from './api/client';
import { bestiaryCount, called, cardKinds, kindsText, REALM_COLORS, realmColor, realmLegend, speciesTitle, wildlifeRows } from './wildlife';

const kind = (over: Partial<Species> = {}): Species => ({
  id: 1,
  name: 'veshkar',
  meaning: 'grey horn',
  culture: 2,
  people: 'Kelmari',
  common: 'grey antelope',
  kind: 'beast',
  danger: 0,
  use: 'hunted for its meat and hide',
  habitat: 'steppe',
  realms: [1],
  areaKm2: 120000,
  countries: [3],
  ...over,
});
const wolf = kind({ id: 2, name: 'gosu', meaning: '', common: 'dire wolf', danger: 2, use: 'its pelt is worn by hunters' });
const pine = kind({ id: 3, name: 'tolm', meaning: 'black wood', common: 'black pine', kind: 'tree', plant: true, use: 'cut for masts' });
const dragon = kind({ id: 4, name: 'zarn', meaning: 'red fire', common: 'red dragon', kind: 'monster', monster: true, danger: 3, use: 'its hoard is the stuff of every treasure tale' });
const unicorn = kind({ id: 5, name: 'ilu', meaning: 'white horn', common: 'white unicorn', kind: 'monster', monster: true, danger: 1, use: 'its horn cleans any water' });
const realms: Realm[] = [
  { id: 1, name: 'northern Aveth', areaKm2: 5e6, lon: 0, lat: 40, countries: [1, 2], species: 31 },
  { id: 2, name: 'brufran', areaKm2: 2e6, lon: 60, lat: -10, countries: [3], species: 1 },
  { id: 3, name: 'the northern seas', sea: true, areaKm2: 9e7, lon: 0, lat: 30, countries: [], species: 12 },
];

describe('the realms', () => {
  it('take a colour each, and the seas none', () => {
    expect(realmColor(realms[0])).toBe(REALM_COLORS[0]);
    expect(realmColor(realms[1])).toBe(REALM_COLORS[1]);
    expect(realmColor(realms[2])).toBeNull();
    expect(realmColor({ ...realms[0], id: REALM_COLORS.length + 1 })).toBe(REALM_COLORS[0]);
    expect(realmColor(realms[0], true)).not.toBe(REALM_COLORS[0]);
    expect(new Set(REALM_COLORS).size).toBe(REALM_COLORS.length);
  });
  it('are listed in the key with their kinds', () => {
    expect(realmLegend(realms)).toEqual([
      { id: 1, name: 'Northern Aveth', color: REALM_COLORS[0], note: '31 kinds' },
      { id: 2, name: 'Brufran', color: REALM_COLORS[1], note: '1 kind' },
    ]);
  });
});

describe('the kinds of a place', () => {
  it('go by the name the people give them', () => {
    expect(called(kind())).toBe('veshkar (grey antelope)');
    expect(speciesTitle(kind())).toBe('Veshkar: grey antelope · “grey horn” in Kelmari · hunted for its meat and hide');
    expect(speciesTitle(wolf)).toBe('Gosu: dire wolf · a Kelmari name · its pelt is worn by hunters · dangerous');
    expect(speciesTitle(kind({ people: '', meaning: '' }))).toBe('Veshkar: grey antelope · hunted for its meat and hide');
  });
  it('are read out as beasts and plants, the dangerous first', () => {
    expect(wildlifeRows([kind(), pine, wolf])).toEqual([
      ['Beasts', 'gosu (dire wolf), veshkar (grey antelope)'],
      ['Plants', 'tolm (black pine)'],
    ]);
    expect(wildlifeRows([pine])).toEqual([['Plants', 'tolm (black pine)']]);
    // The monsters have a row of their own, the deadliest first.
    expect(wildlifeRows([unicorn, kind(), dragon, pine])).toEqual([
      ['Beasts', 'veshkar (grey antelope)'],
      ['Plants', 'tolm (black pine)'],
      ['Monsters', 'zarn (red dragon), ilu (white unicorn)'],
    ]);
    expect(bestiaryCount([kind(), wolf, pine])).toBe('2 beasts and 1 plants');
    expect(bestiaryCount([kind(), wolf, pine, dragon])).toBe('2 beasts, 1 plants and 1 monsters');
    expect(wildlifeRows([])).toEqual([]);
    expect(kindsText([kind(), wolf, pine, kind({ name: 'a' }), kind({ name: 'b' })], 2)).toBe('veshkar (grey antelope), gosu (dire wolf) and 3 more');
  });
  it('fill a country’s card', () => {
    const groups = cardKinds([kind(), pine, wolf], 1, 4);
    expect(groups.map((g) => [g.heading, g.items.length])).toEqual([
      ['Beasts', 1],
      ['Plants', 1],
    ]);
    expect(groups[0].items[0]).toEqual({ text: 'veshkar (grey antelope)', title: speciesTitle(kind()), danger: false });
    expect(cardKinds([wolf])[0].items[0].danger).toBe(true);
    expect(cardKinds([kind(), dragon, unicorn], 6, 4, 1).map((g) => [g.heading, g.items.map((i) => i.text)])).toEqual([
      ['Beasts', ['veshkar (grey antelope)']],
      ['Monsters', ['zarn (red dragon)']],
    ]);
    expect(cardKinds([])).toEqual([]);
  });
});
