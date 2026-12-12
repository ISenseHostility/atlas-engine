import { describe, expect, it } from 'vitest';
import type { Lair, Species } from './api/client';
import { LAIR_MARK, lairBrief, lairLabels, lairLine, lairNear, lairsFound, pastGroups, pastRows } from './lairs';

const lair = (over: Partial<Lair> = {}): Lair => ({
  id: 1,
  name: 'Kelmar Crag',
  title: 'the red dragon of Kelmar Crag',
  species: 7,
  monster: 'red dragon',
  called: 'veshkar',
  danger: 3,
  lon: 10,
  lat: 20,
  country: 2,
  realm: 1,
  tale: 'The dragon emptied the town of Kel, and no one has gone back',
  ...over,
});

const kind = (over: Partial<Species> = {}): Species => ({
  id: 1,
  name: 'tashu',
  culture: 1,
  common: 'cattle',
  kind: 'herd',
  danger: 0,
  use: 'kept for meat, milk and hides',
  habitat: 'grass',
  realms: [1],
  areaKm2: 1,
  countries: [1],
  ...over,
});

describe('lairs', () => {
  it('names them on the map under their mark, from as close in as a town', () => {
    const labels = lairLabels([lair(), lair({ name: 'Grey Fen', danger: 2 })]);
    expect(labels.map((l) => l.text)).toEqual([`${LAIR_MARK} Kelmar Crag`, `${LAIR_MARK} Grey Fen`]);
    expect(labels.map((l) => l.major)).toEqual([false, false]);
    expect(lairLabels(undefined)).toEqual([]);
  });

  it('says one in a line', () => {
    expect(lairBrief(lair())).toBe('The red dragon of Kelmar Crag · deadly');
    expect(lairLine(lair())).toBe('The red dragon of Kelmar Crag · deadly · The dragon emptied the town of Kel, and no one has gone back');
  });

  it('finds them by name, with where they lie', () => {
    const found = lairsFound([lair(), lair({ name: 'Old Hollow', country: 0, ruin: 'Senar' })], [{ id: 2, name: 'Monora' } as never]);
    expect(found[0]).toMatchObject({ name: 'Kelmar Crag', detail: 'Lair · the red dragon of Kelmar Crag · in Monora', lon: 10, lat: 20 });
    expect(found[1].detail).toBe('Lair · the red dragon of Kelmar Crag · in the wild · in the ruins of Senar');
  });

  it('finds the one nearest a point, across the date line too', () => {
    const lairs = [lair(), lair({ id: 2, name: 'Far Reef', lon: 179.8, lat: 0 })];
    expect(lairNear(lairs, 10.3, 20.2)?.name).toBe('Kelmar Crag');
    expect(lairNear(lairs, -179.9, 0.1)?.name).toBe('Far Reef');
    expect(lairNear(lairs, 40, 40)).toBeUndefined();
    expect(lairNear(undefined, 0, 0)).toBeUndefined();
  });
});

describe('what a card and the readout say of the past', () => {
  const at = {
    stock: [kind(), kind({ id: 2, name: 'meshi', common: 'wheat', kind: 'crop', plant: true })],
    gone: [kind({ id: 3, name: 'orru', common: 'grey wolf', kind: 'beast', hunted: true })],
    lairs: [lair()],
  };

  it('groups herds, crops, the hunted out and the lairs', () => {
    const groups = pastGroups(at);
    expect(groups.map((g) => g.heading)).toEqual(['Herds', 'Crops', 'Hunted out', 'Lairs']);
    expect(groups[0].items[0].text).toBe('tashu (cattle)');
    expect(groups[3].items[0]).toMatchObject({ text: 'the red dragon of Kelmar Crag', danger: true });
    expect(pastGroups({})).toEqual([]);
  });

  it('says them in the readout', () => {
    expect(pastRows(at)).toEqual([
      ['Herds and crops', 'cattle, wheat'],
      ['Hunted out', 'grey wolf'],
      ['Lair nearby', 'the red dragon of Kelmar Crag · The dragon emptied the town of Kel, and no one has gone back'],
    ]);
    expect(pastRows(undefined)).toEqual([]);
    expect(pastRows({ stock: [kind(), kind(), kind()] }, 2)[0][1]).toBe('cattle, cattle and 1 more');
  });
});
