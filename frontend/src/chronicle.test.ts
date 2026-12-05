import { describe, expect, it } from 'vitest';
import type { ChronicleData, Lineage, TownPast } from './api/client';
import { agoText, chronicleFound, chronicleLabels, disasterCounts, lineageLines, lineageOf, monthsOf, monthsRow, originText, relicNear, townPastLine, townPastNear, townPastOf, withDisasters } from './chronicle';

const town = (over: Partial<TownPast>): TownPast => ({ name: 'Velm', lon: 10, lat: 20, country: 1, foundedYearsAgo: 800, holders: [{ polity: 1, name: 'Sarnia', fromYearsAgo: 800, toYearsAgo: 0 }], text: 'Velm was founded.', storied: 0, ...over });
const lineage = (over: Partial<Lineage>): Lineage => ({ country: 1, foundedYearsAgo: 450, origin: 'split', parent: 7, parentName: 'Aban', seat: [], rulers: [], peakPct: 2, peakYearsAgo: 0, nowPct: 2, text: 'Sarnia broke away from Aban 450 years ago.', events: [], ...over });

const data: ChronicleData = {
  lineage: [lineage({ events: [{ era: 3, yearsAgo: 450, kind: 'split', text: 'Sarnia broke away from Aban.', lon: 1, lat: 2 }] }), lineage({ country: 2, text: '' })],
  towns: [town({}), town({ name: 'Thi', lon: 40, lat: -5, ancient: true, foundedYearsAgo: 2000, holders: [1, 2, 3].map((p) => ({ polity: p, name: `P${p}`, fromYearsAgo: 0, toYearsAgo: 0 })), seatOf: ['Aban'], disasters: [0], holy: 2 })],
  disasters: [
    { kind: 'eruption', era: 2, yearsAgo: 889, province: 1, town: 'Thi', lon: 40, lat: -5, polity: 3, severity: 0.84, text: 'The mountain above Thi broke open 889 years ago.', ruin: 0 },
    { kind: 'plague', era: 2, yearsAgo: 870, province: 0, town: 'Velm', lon: 10, lat: 20, polity: 1, severity: 0.5, text: 'A plague came to Velm.', ruin: -1 },
    { kind: 'plague', era: 4, yearsAgo: 20, province: 0, town: 'Velm', lon: 10, lat: 20, polity: 1, severity: 0.5, text: 'A plague came to Velm again.', ruin: -1 },
  ],
  ruins: [{ kind: 'disaster', name: 'Old Thi', lon: 40.2, lat: -5.1, province: 1, yearsAgo: 889, note: 'The first Thi.' }],
  holy: [
    { faith: 1, kind: 'city', name: 'Velm', lon: 10, lat: 20, province: 0, site: 0, note: 'Where the Rite was first preached.' },
    { faith: 1, kind: 'peak', name: 'Mount Dudru', lon: 12, lat: 22, province: 0, site: -1, note: 'The holy mountain of the Rite.' },
  ],
  routes: [],
  months: [
    { culture: 1, names: [{ name: 'Thigle', meaning: 'storm moon' }, { name: 'Mamagle', meaning: 'broken moon' }] },
    { culture: 2, names: [] },
  ],
  tides: [],
};

describe('the chronicle', () => {
  it('writes how long ago', () => {
    expect([0, 1, 450, 1650].map(agoText)).toEqual(['within living memory', 'a year ago', '450 years ago', '1,650 years ago']);
  });
  it('puts the disasters on the timeline, each in its era', () => {
    const events = [[], [], [{ kind: 'rise', text: 'A rose.', lon: 0, lat: 0 }], [], []];
    const all = withDisasters(events, data);
    expect(all.map((l) => l.length)).toEqual([0, 0, 3, 0, 1]);
    expect(all[2][1]).toEqual({ kind: 'disaster', text: 'The mountain above Thi broke open 889 years ago.', lon: 40, lat: -5 });
    expect(withDisasters(events, undefined)).toBe(events);
    expect(disasterCounts(data.disasters)).toBe('2 plagues, 1 eruption');
  });
  it('tells where a country comes from', () => {
    expect(lineageOf(data, 1)?.foundedYearsAgo).toBe(450);
    expect(lineageOf(data, 2)).toBeUndefined();
    expect(lineageOf(undefined, 1)).toBeUndefined();
    expect(originText(lineage({}))).toBe('Broke away from Aban');
    expect(originText(lineage({ origin: 'collapse', parentName: 'Empire of Senar' }))).toBe('Born of the fall of the Empire of Senar');
    expect(originText(lineage({ origin: 'dawn' }))).toBe('One of the first states');
    expect(originText(lineage({ origin: 'rise' }))).toBe('Rose on unclaimed land');
    expect(lineageLines(data.lineage[0])).toEqual([{ text: '450 years ago · Sarnia broke away from Aban.', lon: 1, lat: 2, era: 3 }]);
  });
  it('sums a town’s past up in a line', () => {
    expect(townPastLine(data.towns[0])).toBe('founded 800 years ago · changed hands never'.replace(' · changed hands never', ''));
    expect(townPastLine(data.towns[1])).toBe('older than the chronicle (2,000 years) · changed hands twice · once the seat of Aban · 1 disaster · a holy city');
    expect(townPastNear(data, 10.3, 20.2)?.name).toBe('Velm');
    expect(townPastNear(data, 100, 0)).toBeNull();
    expect(townPastOf(data, 'Thi', 40, -5)?.holy).toBe(2);
    expect(townPastOf(data, 'Thi', 41, -5)).toBeUndefined();
  });
  it('finds ruins and holy places under the pointer and by name', () => {
    expect(relicNear(data, 40.1, -5, false)).toEqual(['Ruin', 'Old Thi · The first Thi.']);
    expect(relicNear(data, 12, 22, false)).toBeNull();
    expect(relicNear(data, 12, 22, true)).toEqual(['Holy place', 'Mount Dudru · The holy mountain of the Rite.']);
    expect(chronicleLabels(data, true, true).map((l) => l.text)).toEqual(['✦ Mount Dudru', '∴ Old Thi']);
    expect(chronicleLabels(data, true, false).map((l) => l.text)).toEqual(['∴ Old Thi']);
    expect(chronicleLabels(undefined, true, true)).toEqual([]);
    const found = chronicleFound(data, [{ name: 'the Rite' } as never]);
    expect(found.map((f) => f.detail)).toEqual(['Ruin · The first Thi.', 'Holy city of the Rite · Where the Rite was first preached.', 'Holy place of the Rite · The holy mountain of the Rite.']);
    // A dialect is found in the country that speaks it; the standard speech is the language itself.
    const tongues = {
      countries: [],
      minorities: [],
      dialects: [
        { id: 1, culture: 1, country: 1, name: 'Sarnian', speakers: 9000, standard: true, words: [], note: '' },
        { id: 2, culture: 1, country: 2, name: 'Hill Sarnian', speakers: 4200, words: [{ means: 'river', standard: 'vel', local: 'wel' }], note: '' },
      ],
    };
    const homes = [{ id: 2, name: 'Aban', labelLon: 30, labelLat: 12 }] as never;
    const spoken = chronicleFound({ ...data, ruins: [], holy: [], tongues } as never, [], homes, [{ id: 1, name: 'Sarnian' }] as never);
    expect(spoken).toEqual([{ name: 'Hill Sarnian', detail: 'Dialect of Sarnian · spoken in Aban by 4,200 · “wel” for river', lon: 30, lat: 12, span: 0, country: 2, rank: 5, size: 4200 }]);
  });
  it('names the months of a people', () => {
    expect(monthsOf(data, 1)?.names).toHaveLength(2);
    expect(monthsOf(data, 9)).toBeUndefined();
    expect(monthsRow(monthsOf(data, 1), 2)).toEqual([['Months', 'Thigle, Mamagle', 'Thigle is “storm moon”, Mamagle is “broken moon”']]);
    expect(monthsRow(monthsOf(data, 1), 30)[0][1]).toBe('Thigle, Mamagle and 28 that are numbered');
    expect(monthsRow(monthsOf(data, 2), 12)).toEqual([]);
  });
});
