import { describe, expect, it } from 'vitest';
import type { CountryRow, DiplomacyData } from './api/client';
import { blocColor, diplomacyLegend, diplomacyOf, diplomacyPalette, diplomacyReadout, disputeOf, RELATION_COLOR, relationOf, signed } from './diplomacy';

const row = (id: number, name: string) => ({ id, name }) as CountryRow;
const COUNTRIES = [row(1, 'Ostra'), row(2, 'Velm'), row(3, 'Kor'), row(4, 'Dun')];

/** Ostra and Velm are allies in a bloc, Ostra and Kor rivals over Kor Ford, and Dun deals with nobody. */
const DATA: DiplomacyData = {
  relations: [
    { a: 1, b: 2, score: 61, kind: 'ally', why: ['both speak Ostran', 'they trade much with each other'] },
    { a: 1, b: 3, score: -52, kind: 'rival', why: ['Ostra claims Kor Ford'] },
    { a: 2, b: 3, score: 4, kind: 'neutral', why: ['they share a border and little else'] },
  ],
  disputes: [{ id: 5, holder: 3, claimant: 1, provinces: [7], name: 'Kor Ford', lon: 3, lat: 4, areaKm2: 900, people: 1200, reason: 'Ostra held it for 300 years, until about 100 years ago.' }],
  blocs: [{ id: 1, name: 'League of Ostra Town', members: [1, 2] }],
  countries: [
    { id: 1, bloc: 1, allies: [2], rivals: [3], text: 'Ostra stands in the League of Ostra Town with Velm.' },
    { id: 2, bloc: 1, allies: [1], rivals: [], text: 'Velm stands in the League of Ostra Town with Ostra.' },
    { id: 3, bloc: 0, allies: [], rivals: [1], text: 'Kor stands in no bloc. Its rival is Ostra.' },
    { id: 4, bloc: 0, allies: [], rivals: [], text: 'Dun keeps to itself: it has neither allies nor rivals.' },
  ],
};

describe('diplomacy', () => {
  it('finds how two countries stand, whichever is named first', () => {
    expect(relationOf(DATA, 3, 1)?.kind).toBe('rival');
    expect(relationOf(DATA, 1, 4)).toBeUndefined();
    expect(disputeOf(DATA, 5)?.name).toBe('Kor Ford');
    expect(disputeOf(DATA, 1)).toBeUndefined();
    expect([signed(61), signed(-52), signed(0)]).toEqual(['+61', '−52', '0']);
  });

  it('colours the blocs, and from a country its friends and foes', () => {
    const blocs = diplomacyPalette(DATA, null);
    expect(blocs.get(1)).toEqual(blocColor(1));
    expect(blocs.get(2)).toEqual(blocColor(1));
    expect(blocs.get(3)).toEqual(RELATION_COLOR.neutral);
    expect(blocs.get(5)).toEqual(RELATION_COLOR.dispute);
    const seen = diplomacyPalette(DATA, 1);
    expect([seen.get(1), seen.get(2), seen.get(3), seen.get(4), seen.get(5)]).toEqual([RELATION_COLOR.self, RELATION_COLOR.ally, RELATION_COLOR.rival, RELATION_COLOR.none, RELATION_COLOR.dispute]);
    // A quarrel that is not the picked country's does not stand out.
    expect(diplomacyPalette(DATA, 2).get(5)).toEqual(RELATION_COLOR.neutral);
  });

  it('keys the layer', () => {
    const blocs = diplomacyLegend(DATA, COUNTRIES, null);
    expect(blocs.items.map((i) => [i.name, i.note])).toEqual([
      ['The League of Ostra Town', 'Ostra, Velm'],
      ['In no bloc', '2'],
      ['Disputed land', '1'],
    ]);
    const seen = diplomacyLegend(DATA, COUNTRIES, 1);
    expect(seen.title).toBe('Diplomacy · seen from Ostra');
    expect(seen.items.map((i) => `${i.name} ${i.note ?? ''}`.trim())).toEqual(['Ostra', 'Ally 1', 'On good terms 0', 'Neutral 0', 'Tense 0', 'Rival 1', 'No dealings', 'Disputed land 1']);
  });

  it('reads out a country and disputed land', () => {
    expect(diplomacyReadout(DATA, 1, COUNTRIES, null)).toBe('Ostra · the League of Ostra Town · rival: Kor');
    expect(diplomacyReadout(DATA, 4, COUNTRIES, null)).toBe('Dun · in no bloc');
    expect(diplomacyReadout(DATA, 3, COUNTRIES, 1)).toBe('Kor · rival to Ostra (−52): Ostra claims Kor Ford');
    expect(diplomacyReadout(DATA, 4, COUNTRIES, 1)).toBe('Dun · no dealings with Ostra');
    expect(diplomacyReadout(DATA, 5, COUNTRIES, null)).toBe('Disputed: Kor Ford · held by Kor, claimed by Ostra');
    expect(diplomacyReadout(DATA, 255, COUNTRIES, null)).toBeNull();
  });

  it('fills a card', () => {
    const card = diplomacyOf(DATA, 1, COUNTRIES)!;
    expect(card.text).toBe('Ostra stands in the League of Ostra Town with Velm.');
    expect(card.stances.map((s) => [s.name, s.kind, s.why])).toEqual([
      ['Velm', 'ally', 'both speak Ostran · they trade much with each other'],
      ['Kor', 'rival', 'Ostra claims Kor Ford'],
    ]);
    expect(card.disputes.map((q) => q.name)).toEqual(['Kor Ford']);
    // The neutral neighbour is left out of Velm's list.
    expect(diplomacyOf(DATA, 2, COUNTRIES)!.stances.map((s) => s.name)).toEqual(['Ostra']);
    expect(diplomacyOf(undefined, 1, COUNTRIES)).toBeNull();
  });
});
