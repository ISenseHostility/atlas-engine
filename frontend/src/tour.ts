// The guided tour: the story of the world on screen as a row of stops, from
// the first continent to the countries of today, each with what the planet
// is to show while it is told. This file only decides the stops; the app
// flies through them. Free of the DOM, so it can be tested.

import type { CountryRow, HistoryData, HistoryEventKind, Lair } from './api/client';

/** Where the timeline stands at a stop. */
export type TourTime = { kind: 'present' } | { kind: 'drift' } | { kind: 'era'; era: number };

/** One stop of the tour. */
export interface TourStop {
  id: string;
  title: string;
  text: string;
  /** The layer drawn, and the switches set; what is left out stays as it is. */
  layer?: string;
  borders?: boolean;
  names?: boolean;
  sights?: boolean;
  time: TourTime;
  /** Where the view turns to, degrees, and how much it shows in degrees of arc; the whole planet when missing. */
  at?: { lon: number; lat: number; span: number; name?: string };
  /** The country whose card is out. */
  country?: number;
  /** How long the stop is held while the tour runs by itself. */
  seconds: number;
}

/** What a tour is made from: what there is of the world on screen. */
export interface TourWorld {
  seed: string;
  /** Whether there is a planet at all, and how many frames of its drift are kept. */
  terrain: boolean;
  driftFrames: number;
  /** How many million years the drift ran. */
  driftMyr?: number;
  climate: boolean;
  biomes: boolean;
  countries?: CountryRow[];
  history?: HistoryData;
  lairs?: Lair[];
}

const whole = (v: number): string => Math.round(v).toLocaleString('en-US');

/** How much each kind of event is worth telling on a tour. */
const WORTH: Partial<Record<HistoryEventKind, number>> = { conquest: 5, unite: 5, collapse: 4, split: 4, war: 3, colony: 3, faith: 2, leave: 2, rise: 1 };

/**
 * Up to `most` events of a history worth stopping at, the oldest first: the
 * most telling of each stretch of it, so the tour passes through the whole
 * of the past and not three wars of one century.
 */
export function tourEvents(history: HistoryData | undefined, most = 3): { era: number; yearsAgo: number; text: string; lon: number; lat: number }[] {
  if (!history || history.eras.length === 0 || most <= 0) return [];
  const all: { era: number; yearsAgo: number; text: string; lon: number; lat: number; worth: number }[] = [];
  history.eras.forEach((row, era) => {
    for (const e of row.events ?? []) {
      const worth = WORTH[e.kind] ?? 0;
      if (worth > 0 && e.text) all.push({ era, yearsAgo: row.yearsAgo, text: e.text, lon: e.lon, lat: e.lat, worth });
    }
  });
  if (all.length === 0) return [];
  const eras = history.eras.length;
  const parts = Math.min(most, eras);
  const out: (typeof all)[number][] = [];
  for (let part = 0; part < parts; part++) {
    const from = Math.floor((part * eras) / parts);
    const to = Math.floor(((part + 1) * eras) / parts);
    let best: (typeof all)[number] | undefined;
    for (const e of all) if (e.era >= from && e.era < to && (!best || e.worth > best.worth)) best = e;
    if (best && !out.some((o) => o.text === best!.text)) out.push(best);
  }
  return out.map(({ worth: _worth, ...rest }) => rest);
}

/** The stops of a tour of a world, in order. A world not yet grown has one: how to grow it. */
export function buildTour(w: TourWorld): TourStop[] {
  if (!w.terrain) {
    return [
      {
        id: 'grow',
        title: 'Grow a planet first',
        text: 'Press Generate. The planet grows step by step: a first continent, drifting plates, climate, rivers, countries and their history. Start the tour again when it is done.',
        time: { kind: 'present' },
        seconds: 12,
      },
    ];
  }
  const stops: TourStop[] = [];
  stops.push({
    id: 'world',
    title: 'A world from a seed',
    text: `Everything here grew from the seed “${w.seed}”: the same seed always grows the same planet. This tour follows its story from the first continent to today. It runs by itself; Next and Back step through it.`,
    layer: 'terrain',
    borders: false,
    time: { kind: 'present' },
    seconds: 9,
  });
  if (w.driftFrames >= 2) {
    stops.push({
      id: 'drift',
      title: 'One land breaks apart',
      text: `It began as a single continent. ${w.driftMyr ? `Over ${whole(w.driftMyr)} million years the` : 'The'} plates tore it open, carried the pieces off and raised mountain ranges where they met.`,
      layer: 'terrain',
      borders: false,
      time: { kind: 'drift' },
      seconds: 12,
    });
  }
  if (w.climate) {
    stops.push({
      id: 'climate',
      title: 'Sun, wind and rain',
      text: 'The tilt of the axis, the winds and the ocean currents set the climate: warm where the star stands high, cold at the poles, and dry in the lee of the mountains.',
      layer: 'temperature',
      borders: false,
      time: { kind: 'present' },
      seconds: 8,
    });
  }
  if (w.biomes) {
    stops.push({
      id: 'biomes',
      title: 'What grows where',
      text: 'Rain and warmth decide what grows: forest, grassland, desert, tundra. Rivers run from the wet highlands to the sea, and people will follow them.',
      layer: 'biomes',
      borders: false,
      time: { kind: 'present' },
      seconds: 8,
    });
  }
  const countries = w.countries ?? [];
  if (countries.length > 0) {
    const events = tourEvents(w.history);
    if (events.length > 0) {
      stops.push({
        id: 'dawn',
        title: 'The first states',
        text: `Peoples settled the best land, each with a language of its own. ${whole(w.history!.eras[0].yearsAgo)} years ago their first states stood where the chronicle begins.`,
        layer: 'countries',
        borders: true,
        names: true,
        time: { kind: 'era', era: 0 },
        seconds: 8,
      });
      events.forEach((e, k) => {
        stops.push({
          id: `event-${k}`,
          title: `${whole(e.yearsAgo)} years ago`,
          text: e.text,
          layer: 'countries',
          borders: true,
          names: true,
          time: { kind: 'era', era: e.era },
          at: { lon: e.lon, lat: e.lat, span: 28 },
          seconds: 9,
        });
      });
    }
    const largest = countries.reduce((a, b) => (b.population > a.population ? b : a));
    stops.push({
      id: 'today',
      title: `${whole(countries.length)} countries today`,
      text:
        (events.length > 0 ? 'Today’s borders are what that history left. ' : 'Peoples settled the best land, each with a language of its own, and their countries share it today. ') +
        `Click any country for its card: its ruler, trade, faith, beasts and crops, and its name in its own script. This is ${largest.name}, the most populous.`,
      layer: 'countries',
      borders: true,
      names: true,
      time: { kind: 'present' },
      at: { lon: largest.lon, lat: largest.lat, span: 30, name: largest.capital },
      country: largest.id,
      seconds: 10,
    });
    const lair = [...(w.lairs ?? [])].sort((a, b) => b.danger - a.danger)[0];
    if (lair) {
      stops.push({
        id: 'lair',
        title: 'Here be monsters',
        text: `${lair.title.replace(/^./, (c) => c.toUpperCase())}. ${lair.tale}.`.replace(/\.\.$/, '.'),
        layer: 'terrain',
        borders: true,
        names: true,
        sights: true,
        time: { kind: 'present' },
        at: { lon: lair.lon, lat: lair.lat, span: 14, name: lair.name },
        seconds: 9,
      });
    }
  }
  stops.push({
    id: 'yours',
    title: 'Now it is yours',
    text:
      countries.length > 0
        ? 'Change the seed or any setting and press Generate for another world. Zoom into a region for street plans and a tabletop pack, chart the night sky over any town, print an atlas page, or save the whole world as a book.'
        : 'Change the seed or any setting and press Generate. Run the pipeline to its end for countries, their history, and a tour of the whole story.',
    layer: 'terrain',
    time: { kind: 'present' },
    seconds: 12,
  });
  return stops;
}

/** "Tour · 3 of 9". */
export const tourCount = (at: number, of: number): string => `Tour · ${at + 1} of ${of}`;
