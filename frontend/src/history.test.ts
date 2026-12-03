import { describe, expect, it } from 'vitest';
import type { HistoryData } from './api/client';
import { COUNTRY_UNCLAIMED, countryColor } from './countries';
import { eraAt, eraLayer, eraLegend, eraPalette, eraReadout, eraRows, lifespan, pastEras, presentPalette, timelineEras } from './history';
import { historyTicks, yearsAgo } from './ui/timeline';

/** Two countries today, Ostra (1) and Velm (2); a hundred years ago the Empire of Kor (3) held both. */
const HISTORY: HistoryData = {
  stepYears: 50,
  provinces: [
    { name: 'Ostra Town', lon: 10, lat: 20, country: 1, culture: 1, areaKm2: 300, people: 3000, settled: 0 },
    { name: 'Velm Town', lon: 15, lat: 22, country: 2, culture: 1, areaKm2: 100, people: 500, settled: 1 },
  ],
  polities: [
    { id: 1, name: 'Ostra', culture: 1, color: 0, country: 1, from: 2, to: 2 },
    { id: 2, name: 'Velm', culture: 1, color: 1, country: 2, from: 2, to: 2 },
    { id: 3, name: 'Empire of Kor', culture: 1, color: 2, country: 0, empire: true, from: 0, to: 1 },
  ],
  eras: [
    { yearsAgo: 100, states: [{ id: 1, polity: 3, capital: 0, labelLon: 11, labelLat: 20, areaKm2: 300, people: 3000, provinces: 1 }], events: [{ kind: 'rise', text: 'The first state rose: the Empire of Kor.', lon: 10, lat: 20, polities: [3] }] },
    { yearsAgo: 50, states: [{ id: 1, polity: 3, capital: 0, labelLon: 12, labelLat: 21, areaKm2: 400, people: 3500, provinces: 2 }], events: [{ kind: 'settle', text: 'The Empire of Kor spread to Velm Town.', lon: 15, lat: 22, polities: [3] }] },
    {
      yearsAgo: 0,
      states: [
        { id: 1, polity: 1, capital: 0, labelLon: 10, labelLat: 20, areaKm2: 300, people: 3000, provinces: 1 },
        { id: 2, polity: 2, capital: 1, labelLon: 15, labelLat: 22, areaKm2: 100, people: 500, provinces: 1 },
      ],
      events: null,
    },
  ],
};

describe('eras', () => {
  it('names the layers and counts the past', () => {
    expect(eraLayer(0)).toBe('era00');
    expect(eraLayer(12)).toBe('era12');
    expect(pastEras(HISTORY)).toBe(2);
    expect(pastEras(undefined)).toBe(0);
    expect(eraAt(HISTORY, 1)).toBe(1);
    // The last stop and anything past it is the present.
    expect(eraAt(HISTORY, 2)).toBeNull();
    expect(eraAt(HISTORY, null)).toBeNull();
    expect(eraAt(undefined, 0)).toBeNull();
  });

  it('turns an era into rows the map can name and ring', () => {
    const [row] = eraRows(HISTORY, 1);
    expect(row).toMatchObject({ id: 1, name: 'Empire of Kor', capital: 'Ostra Town', lon: 10, lat: 20, labelLon: 12, labelLat: 21, areaKm2: 400, color: 2 });
    expect(eraRows(HISTORY, 2).map((r) => r.name)).toEqual(['Ostra', 'Velm']);
  });

  it('colours states by their polity, and today by the history', () => {
    expect(eraPalette(HISTORY, 0).get(1)).toEqual(countryColor(2));
    expect(presentPalette(HISTORY).get(2)).toEqual(countryColor(1));
    expect(presentPalette(HISTORY).has(3)).toBe(false);
  });

  it('reads out a state, its seat and its years', () => {
    expect(eraReadout(HISTORY, 1, 1)).toBe('Empire of Kor · 400 km² · seat Ostra Town · until 50 years ago');
    expect(eraReadout(HISTORY, 1, COUNTRY_UNCLAIMED)).toBe('held by no state');
    expect(eraReadout(HISTORY, 1, 7)).toBeNull();
    expect(lifespan(HISTORY, 2, 2)).toBe('risen in the last 50 years');
    expect(lifespan(HISTORY, 1, 2)).toBe('since 50 years ago');
    expect(lifespan(HISTORY, 0, 2)).toBe('since the first states');
    expect(lifespan(HISTORY, 1, 1)).toBe('50 to 50 years ago');
  });

  it('keys an era', () => {
    expect(eraLegend(HISTORY, 0)).toEqual(['1 state', 'Largest: Empire of Kor, 75.0% of the land', 'Empire: Kor', "75% of today's countries' land held", 'Land where 3,000 live today']);
  });

  it('hands the timeline the past eras, a note per stop and the events', () => {
    const t = timelineEras(HISTORY);
    expect(t.years).toEqual([100, 50]);
    expect(t.notes).toEqual(['1 state', '1 state', '2 states']);
    expect(t.events.map((e) => e.length)).toEqual([1, 1, 0]);
    expect(t.events[1][0]).toEqual({ kind: 'settle', text: 'The Empire of Kor spread to Velm Town.', lon: 15, lat: 22 });
    expect(timelineEras(undefined).years).toEqual([]);
  });
});

describe('history timeline', () => {
  it('says how long ago', () => {
    expect(yearsAgo(0)).toBe('Now');
    expect(yearsAgo(1250)).toBe('1,250 years ago');
  });

  it('places round years between the first era and now', () => {
    const ticks = historyTicks([2000, 1950, 1900]);
    expect(ticks[0]).toEqual({ label: '2,000 years ago', at: 0, end: 'start' });
    expect(ticks[ticks.length - 1]).toEqual({ label: 'Now', at: 1, end: 'end' });
    expect(ticks.slice(1, -1).map((t) => [t.label, t.at])).toEqual([
      ['1,500', 0.25],
      ['1,000', 0.5],
      ['500', 0.75],
    ]);
    expect(historyTicks([])).toEqual([]);
  });
});
