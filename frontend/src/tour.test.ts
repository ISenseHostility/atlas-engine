import { describe, expect, it } from 'vitest';
import type { CountryRow, HistoryData, HistoryEvent, Lair } from './api/client';
import { buildTour, tourCount, tourEvents, type TourWorld } from './tour';

const event = (kind: HistoryEvent['kind'], text: string): HistoryEvent => ({ kind, text, lon: 5, lat: 6, polities: [1] });
const history = (eras: HistoryEvent[][]): HistoryData =>
  ({ eras: eras.map((events, k) => ({ yearsAgo: (eras.length - k) * 300, states: [], events })), polities: [], provinces: [] }) as unknown as HistoryData;
const country = (id: number, name: string, people: number): CountryRow => ({ id, name, capital: `${name} City`, lon: id, lat: -id, population: people }) as CountryRow;
const lair = (name: string, danger: number): Lair =>
  ({ id: 1, name, title: `the red dragon of ${name}`, danger, lon: 30, lat: 40, country: 1, tale: 'It emptied the town of Kel' }) as Lair;

const world = (over: Partial<TourWorld> = {}): TourWorld => ({ seed: 'terra', terrain: true, driftFrames: 40, driftMyr: 250, climate: true, biomes: true, ...over });

describe('the events a tour stops at', () => {
  it('takes the most telling of each stretch of the past, the oldest first', () => {
    const h = history([
      [event('rise', 'A rose'), event('settle', 'B was settled')],
      [event('war', 'A fought B')],
      [event('conquest', 'A took B'), event('war', 'C fought D')],
      [event('faith', 'A faith spread')],
      [event('collapse', 'A fell apart')],
      [event('mine', 'A mine opened')],
    ]);
    expect(tourEvents(h).map((e) => e.text)).toEqual(['A fought B', 'A took B', 'A fell apart']);
    expect(tourEvents(h)[1]).toMatchObject({ era: 2, yearsAgo: 1200, lon: 5, lat: 6 });
    expect(tourEvents(h, 1).map((e) => e.text)).toEqual(['A took B']);
  });

  it('has none without a history or without anything worth telling', () => {
    expect(tourEvents(undefined)).toEqual([]);
    expect(tourEvents(history([[event('settle', 'B was settled')]]))).toEqual([]);
    expect(tourEvents(history([]))).toEqual([]);
  });
});

describe('the stops of a tour', () => {
  it('says how to grow a planet where there is none', () => {
    const stops = buildTour(world({ terrain: false }));
    expect(stops.map((s) => s.id)).toEqual(['grow']);
    expect(stops[0].text).toContain('Press Generate');
  });

  it('follows a finished world from its drift to today', () => {
    const stops = buildTour(
      world({
        countries: [country(1, 'Monora', 100), country(2, 'Senar', 900)],
        history: history([[event('rise', 'Senar rose')], [event('conquest', 'Senar took Monora')], [event('split', 'Monora broke away')]]),
        lairs: [lair('Grey Fen', 2), lair('Kelmar Crag', 3)],
      }),
    );
    expect(stops.map((s) => s.id)).toEqual(['world', 'drift', 'climate', 'biomes', 'dawn', 'event-0', 'event-1', 'event-2', 'today', 'lair', 'yours']);
    expect(stops[0].text).toContain('“terra”');
    expect(stops[1]).toMatchObject({ time: { kind: 'drift' } });
    expect(stops[1].text).toContain('250 million years');
    expect(stops[4]).toMatchObject({ time: { kind: 'era', era: 0 }, layer: 'countries', borders: true });
    expect(stops[6]).toMatchObject({ title: '600 years ago', text: 'Senar took Monora', time: { kind: 'era', era: 1 }, at: { lon: 5, lat: 6 } });
    const today = stops[8];
    expect(today).toMatchObject({ title: '2 countries today', country: 2, time: { kind: 'present' }, at: { name: 'Senar City' } });
    expect(today.text).toContain('This is Senar, the most populous.');
    expect(stops[9]).toMatchObject({ sights: true, at: { name: 'Kelmar Crag' } });
    expect(stops[9].text).toBe('The red dragon of Kelmar Crag. It emptied the town of Kel.');
    expect(stops.every((s) => s.seconds >= 5 && s.title && s.text)).toBe(true);
  });

  it('leaves out what the world has not', () => {
    expect(buildTour(world({ driftFrames: 0, climate: false, biomes: false })).map((s) => s.id)).toEqual(['world', 'yours']);
    const noPast = buildTour(world({ countries: [country(1, 'Monora', 100)] }));
    expect(noPast.map((s) => s.id)).toEqual(['world', 'drift', 'climate', 'biomes', 'today', 'yours']);
    expect(noPast[4].text).toContain('Peoples settled the best land');
  });

  it('counts its stops', () => {
    expect(tourCount(2, 9)).toBe('Tour · 3 of 9');
  });
});
