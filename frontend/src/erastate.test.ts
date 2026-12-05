import { describe, expect, it } from 'vitest';
import type { CultureRow, HistoryData } from './api/client';
import { cultureColor } from './countries';
import { RELATION_COLOR } from './diplomacy';
import {
  eraDiplomacyLegend,
  eraDiplomacyPalette,
  eraDiplomacyReadout,
  eraRelations,
  eraTongueReadout,
  eraTonguesLegend,
  eraTonguesPalette,
  polityOfState,
  standing,
  stateFacts,
  stateLine,
  stateOf,
  tongueName,
  tongueThen,
  unsplitThen,
} from './erastate';

const state = (id: number, polity: number, capital: number, ruler = '') => ({ id, polity, capital, labelLon: 0, labelLat: 0, areaKm2: 100 * id, people: 1000 * id, provinces: 1, ...(ruler ? { ruler } : {}) });

/**
 * Four provinces and five polities. Kor (5) is an empire that is gone today.
 * 150 years ago Kor held Ostra's and Velm's towns and Thi stood alone; 100
 * years ago Velm broke away; 50 years ago Ostra rose from Kor's fall and
 * fought Velm; today Kor is gone.
 */
const HISTORY: HistoryData = {
  stepYears: 50,
  provinces: [
    { name: 'Ostra Town', lon: 10, lat: 20, country: 1, culture: 1, areaKm2: 300, people: 3000, settled: 0 },
    { name: 'Velm Town', lon: 15, lat: 22, country: 2, culture: 2, areaKm2: 100, people: 500, settled: 0 },
    { name: 'Thi Town', lon: 40, lat: -5, country: 3, culture: 2, areaKm2: 200, people: 900, settled: 0 },
    { name: 'Kor Hold', lon: 12, lat: 25, country: 1, culture: 1, areaKm2: 150, people: 700, settled: 0 },
  ],
  polities: [
    { id: 1, name: 'Ostra', culture: 1, color: 0, country: 1, from: 2, to: 3 },
    { id: 2, name: 'Velm', culture: 2, color: 1, country: 2, from: 1, to: 3 },
    { id: 3, name: 'Thi', culture: 2, color: 2, country: 3, from: 0, to: 3 },
    { id: 4, name: 'Senar', culture: 3, color: 3, country: 4, from: 3, to: 3 },
    { id: 5, name: 'Empire of Kor', culture: 1, color: 4, country: 0, empire: true, from: 0, to: 2 },
  ],
  eras: [
    { yearsAgo: 150, owner: [5, 5, 3, 5], towns: [800, 300, 400, 900], states: [state(1, 5, 3, 'Emperor Kor I'), state(2, 3, 2)], events: [{ kind: 'rise', text: 'The Empire of Kor rose.', lon: 12, lat: 25, polities: [5] }] },
    {
      yearsAgo: 100,
      owner: [5, 2, 3, 5],
      towns: [900, 350, 450, 950],
      states: [state(1, 5, 3, 'Emperor Kor II'), state(2, 3, 2), state(3, 2, 1, 'Queen Ysa')],
      events: [{ kind: 'split', text: 'Velm broke away from the Empire of Kor.', lon: 15, lat: 22, polities: [2, 5] }],
    },
    {
      yearsAgo: 50,
      owner: [1, 2, 3, 5],
      towns: [1000, 400, 500, 600],
      states: [state(1, 5, 3, 'Emperor Kor III'), state(2, 3, 2), state(3, 2, 1, 'Queen Ysa II'), state(4, 1, 0, 'King Ost')],
      events: [
        { kind: 'collapse', text: 'The Empire of Kor fell apart into Ostra.', lon: 10, lat: 20, polities: [5, 1] },
        { kind: 'war', text: 'Ostra took Velm Town from Velm.', lon: 15, lat: 22, polities: [1, 2] },
      ],
    },
    { yearsAgo: 0, owner: [1, 2, 3, 1], towns: [3000, 500, 900, 700], states: [state(1, 1, 0), state(2, 2, 1), state(3, 3, 2)], events: null },
  ],
  lost: [{ name: 'Old Mine', lon: 11, lat: 24, province: 3, from: 0, to: 2, peak: 250, cause: 'mine', what: 'silver' }],
};

/** Velmic (2) branched from Ostran (1) 120 years ago; Senari (3) stands alone. */
const CULTURES: CultureRow[] = [
  { id: 1, name: 'Ostran', areaKm2: 1, speakers: 5000 },
  { id: 2, name: 'Velmic', areaKm2: 1, speakers: 2000, parent: 1, splitYearsAgo: 120 },
  { id: 3, name: 'Senari', areaKm2: 1, speakers: 800 },
];

describe('the states of an era', () => {
  it('finds a state by its polity and by its value in the layer', () => {
    expect(stateOf(HISTORY, 1, 2)?.id).toBe(3);
    expect(stateOf(HISTORY, 0, 2)).toBeUndefined();
    expect(polityOfState(HISTORY, 2, 4)).toBe(1);
    expect(polityOfState(HISTORY, 2, 255)).toBe(0);
  });
  it('reads their dealings from the wars, the breakaways and the tongues', () => {
    // 100 years ago: Velm has just broken away; Velm and Thi speak one language.
    expect(eraRelations(HISTORY, 1)).toEqual([
      { a: 2, b: 3, kind: 'friend', why: 'They speak the same language.' },
      { a: 2, b: 5, kind: 'tense', why: 'Velm broke away from the Empire of Kor.' },
    ]);
    // 50 years ago: the war and the fall are fresh, the breakaway is remembered.
    const then = eraRelations(HISTORY, 2);
    expect(then.find((r) => r.a === 1 && r.b === 2)).toEqual({ a: 1, b: 2, kind: 'rival', why: 'Ostra took Velm Town from Velm.' });
    expect(then.find((r) => r.a === 1 && r.b === 5)?.kind).toBe('rival');
    expect(then.find((r) => r.a === 2 && r.b === 5)).toEqual({ a: 2, b: 5, kind: 'tense', why: '50 years before: Velm broke away from the Empire of Kor.' });
    // Today the war is fifty years old and Kor is gone.
    const now = eraRelations(HISTORY, 3);
    expect(now.find((r) => r.a === 1 && r.b === 2)?.kind).toBe('tense');
    expect(now.some((r) => r.b === 5)).toBe(false);
    expect([1, 2, 3, 5].map((p) => standing(then, p))).toEqual(['rival', 'rival', 'neutral', 'rival']);
  });
  it('colours the Diplomacy layer by standing, or as seen from one state', () => {
    const all = eraDiplomacyPalette(HISTORY, 2, null);
    expect(all.get(4)).toEqual(RELATION_COLOR.rival);
    expect(all.get(2)).toEqual(RELATION_COLOR.neutral);
    const fromVelm = eraDiplomacyPalette(HISTORY, 2, 2);
    expect(fromVelm.get(3)).toEqual(RELATION_COLOR.self);
    expect(fromVelm.get(4)).toEqual(RELATION_COLOR.rival);
    expect(fromVelm.get(2)).toEqual(RELATION_COLOR.friend);
    expect(fromVelm.get(1)).toEqual(RELATION_COLOR.tense);
    // A state that held no land then cannot be looked from.
    expect(eraDiplomacyPalette(HISTORY, 0, 2)).toEqual(eraDiplomacyPalette(HISTORY, 0, null));
  });
  it('writes the key and the readout', () => {
    const key = eraDiplomacyLegend(HISTORY, 2, null, '50 years ago');
    expect(key.title).toContain('Diplomacy · 50 years ago');
    expect(key.items.map((i) => `${i.name} ${i.note}`)).toEqual(['At war 3', 'At peace 1']);
    const own = eraDiplomacyLegend(HISTORY, 2, 2, '50 years ago');
    expect(own.title).toBe('Diplomacy · 50 years ago · seen from Velm');
    expect(own.items.map((i) => `${i.name} ${i.note ?? ''}`.trim())).toEqual(['Velm', 'In a union with it 0', 'Of its language 1', 'Uneasy 1', 'At war with it 1', 'No dealings told']);
    expect(eraDiplomacyReadout(HISTORY, 2, 4, null)).toBe('Ostra · at war with Velm, Empire of Kor');
    expect(eraDiplomacyReadout(HISTORY, 2, 2, null)).toBe('Thi · at peace');
    expect(eraDiplomacyReadout(HISTORY, 2, 4, 2)).toBe('Ostra · rival to Velm: Ostra took Velm Town from Velm.');
    expect(eraDiplomacyReadout(HISTORY, 2, 2, 1)).toBe('Thi · no dealings told with Ostra');
    expect(eraDiplomacyReadout(HISTORY, 2, 255, null)).toBeNull();
  });
});

describe('the tongues of an era', () => {
  it('goes back to the language a people had not yet branched from', () => {
    expect(tongueThen(2, CULTURES, 100)).toBe(2);
    expect(tongueThen(2, CULTURES, 150)).toBe(1);
    expect(tongueThen(3, CULTURES, 5000)).toBe(3);
    expect(tongueName(1, CULTURES, 150)).toBe('Old Ostran');
    expect(tongueName(1, CULTURES, 100)).toBe('Ostran');
    expect(unsplitThen(CULTURES, 150)).toBe(1);
    expect(unsplitThen(CULTURES, 50)).toBe(0);
  });
  it('colours and keys the layer of an era', () => {
    expect(eraTonguesPalette(CULTURES, 150).get(2)).toEqual(cultureColor(1));
    expect(eraTonguesPalette(CULTURES, 100).get(2)).toEqual(cultureColor(2));
    expect(eraTonguesLegend(HISTORY, 0, CULTURES).map((i) => `${i.name}: ${i.note}`)).toEqual(['Old Ostran: 2 states · later also Velmic', 'Senari: 0 states']);
    expect(eraTonguesLegend(HISTORY, 2, CULTURES).map((i) => `${i.name}: ${i.note}`)).toEqual(['Ostran: 2 states', 'Velmic: 2 states', 'Senari: 0 states']);
    expect(eraTongueReadout(CULTURES, 2, 150)).toBe('Old Ostran · Velmic branched from it 120 years ago');
    expect(eraTongueReadout(CULTURES, 2, 50)).toBe('Velmic');
    expect(eraTongueReadout(CULTURES, 9, 50)).toBeNull();
  });
});

describe('the card of a state of the past', () => {
  it('tells its seat, ruler, towns, events and dealings of then', () => {
    const f = stateFacts(HISTORY, 2, 5, CULTURES)!;
    expect(f).toMatchObject({ polity: 5, stateId: 1, name: 'Empire of Kor', yearsAgo: 50, ruler: 'Emperor Kor III', country: 0, townCount: 2 });
    expect(f.seat).toEqual({ name: 'Kor Hold', lon: 12, lat: 25, people: 600 });
    // Its seat is left out of its towns; the mine that is gone today still stands.
    expect(f.towns).toEqual([{ name: 'Old Mine', lon: 11, lat: 24, people: 250, lost: true }]);
    expect(f.events.map((e) => e.kind)).toEqual(['collapse']);
    expect(f.stances.map((s) => `${s.name} ${s.kind}`)).toEqual(['Ostra rival', 'Velm tense']);
    expect(f.today).toBe('Gone today: it held land until 50 years ago');
    expect(f.span).toBe('until 50 years ago');
    expect(f.language).toBe('Ostran');
    expect(stateLine(f)).toBe('50 years ago · 1,000 people');
  });
  it('names the tongue of a court whose language had not yet branched off', () => {
    const thi = stateFacts(HISTORY, 0, 3, CULTURES)!;
    expect(thi.language).toBe('Old Ostran, from which Velmic later branched');
    expect(thi.today).toBe('Today the country of Thi');
    expect(thi.towns).toEqual([]);
  });
  it('has nothing to say of a state that held no land then', () => {
    expect(stateFacts(HISTORY, 0, 1, CULTURES)).toBeNull();
    expect(stateFacts(HISTORY, 9, 1, CULTURES)).toBeNull();
    // An older server says neither who held what nor how large the towns were.
    const bare = { ...HISTORY, eras: HISTORY.eras.map(({ owner: _o, towns: _t, ...e }) => e) };
    expect(stateFacts(bare, 2, 5)!).toMatchObject({ towns: [], townCount: 1, language: '' });
  });
});
