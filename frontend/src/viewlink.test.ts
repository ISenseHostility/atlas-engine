import { describe, expect, it } from 'vitest';
import { describeView, linkedViewOf, parseView, viewText, VIEW_MAX, type ViewNow } from './viewlink';

const NOW: ViewNow = { layer: 'terrain', defaultLayer: 'terrain', night: false, clock: null, clockDay: 0, month: null, era: null, country: null, polity: null, pin: null };

describe('the view a link carries', () => {
  it('writes only what differs from a page just opened', () => {
    expect(viewText(linkedViewOf(NOW))).toBe('');
    expect(viewText(linkedViewOf({ ...NOW, layer: 'tides', night: true, clock: 0.75, clockDay: 11, country: 3, pin: [12.5, -33.251] }))).toBe('Ltides_D12_T750_C3_P12.5x-33.25');
    // The clock's day says nothing while the star follows the view, and the hour nothing with the night side off.
    expect(viewText(linkedViewOf({ ...NOW, night: true, clock: null, clockDay: 4 }))).toBe('');
    expect(viewText(linkedViewOf({ ...NOW, night: false, clock: 0.5, clockDay: 4 }))).toBe('');
    expect(viewText(linkedViewOf({ ...NOW, month: 0 }))).toBe('M1');
  });
  it('carries the card of a state of the past with its era, not the country of today', () => {
    expect(viewText(linkedViewOf({ ...NOW, layer: 'diplomacy', era: 4, polity: 17, country: 2 }))).toBe('Ldiplomacy_E4_S17');
    expect(viewText(linkedViewOf({ ...NOW, era: 0 }))).toBe('E0');
  });
  it('reads back what it wrote', () => {
    for (const text of ['', 'Ltides_D12_T750_C3_P12.5x-33.25', 'Ldiplomacy_E4_S17', 'M12', 'D1_T0', 'P-180x90', 'Lswing_D100000_T999_M6_C254_P0x0']) {
      expect(viewText(parseView(text))).toBe(text);
    }
    expect(parseView('Ltides_D12_T750_C3_P12.5x-33.25')).toEqual({ layer: 'tides', day: 11, clock: 0.75, country: 3, pin: [12.5, -33.25] });
    // Midnight comes round to the start of the day, and a negative zero is no zero.
    expect(viewText({ clock: 1, day: 2 })).toBe('D3_T0');
    expect(viewText({ pin: [-0.001, 0] })).toBe('P0x0');
  });
  it('leaves out what it does not understand', () => {
    expect(parseView('Ltides_Zwhat_C3')).toEqual({ layer: 'tides', country: 3 });
    expect(parseView('L<script>_C0_C999_D0_T1000_M13_P200x0_P10x95_P1,2_E-1')).toEqual({});
    expect(parseView('S17')).toEqual({});
    expect(parseView('C3_E2')).toEqual({ era: 2 });
    expect(parseView(42)).toEqual({});
    expect(parseView(`L${'a'.repeat(VIEW_MAX)}`)).toEqual({});
    expect(parseView('__L_')).toEqual({});
  });
  it('says what a link asks for', () => {
    const names = (id: string) => ({ tides: 'Tides' })[id];
    expect(describeView(parseView('Ltides_D12_T750_C3_P12.5x-33.25'), names)).toBe('the Tides layer, day 12 at 18:00, an open card and a pinned spot');
    expect(describeView(parseView('D1_T500'), names, 30)).toBe('day 1 at 15:00');
    expect(describeView(parseView('Lnope'), names)).toBe('');
    expect(describeView({}, names)).toBe('');
  });
});
