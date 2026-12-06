import { describe, expect, it } from 'vitest';
import { describeView, linkedViewOf, overlayLetters, overlaySwitches, parseView, viewText, VIEW_MAX, type ViewNow } from './viewlink';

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
  it('carries the flat map, the overlays that are on and where the camera stands', () => {
    // As a page opens: rivers, names and sights on, the globe, the camera where it starts.
    const opening = overlaySwitches('nrs');
    expect(overlayLetters(opening)).toBe('nrs');
    const now = { ...NOW, overlays: opening, defaultOverlays: opening, flat: null, camera: null };
    expect(viewText(linkedViewOf(now))).toBe('');
    expect(viewText(linkedViewOf({ ...now, flat: 'mollweide' }))).toBe('Fm');
    expect(viewText(linkedViewOf({ ...now, overlays: { ...opening, borders: true, roads: true, names: false } }))).toBe('Obdrs');
    // Everything switched off is a word of its own, not the lack of one.
    expect(viewText(linkedViewOf({ ...now, overlays: overlaySwitches('') }))).toBe('O');
    expect(parseView('O').overlays).toBe('');
    expect(viewText(linkedViewOf({ ...now, camera: [12.54, -33.21, 239.6] }))).toBe('V12.5x-33.2x240');
    expect(viewText(linkedViewOf({ ...now, layer: 'tides', pin: [1, 2], flat: 'robinson', overlays: overlaySwitches('bkn'), camera: [-180, 90, 2400] }))).toBe('Ltides_P1x2_Fr_Obkn_V-180x90x2400');
    for (const text of ['Fe', 'Fm_Obcdgklmnrstuw_V-179.9x-89.9x1', 'O_V0x0x100', 'Ltides_D12_T750_C3_P12.5x-33.25_Fm_Obnrs_V12.5x-33.2x240']) {
      expect(viewText(parseView(text))).toBe(text);
    }
    expect(parseView('Fm_Obn_V12.5x-33.2x240')).toEqual({ flat: 'mollweide', overlays: 'bn', camera: [12.5, -33.2, 240] });
    expect(overlaySwitches('bn')).toMatchObject({ borders: true, names: true, rivers: false, night: false });
    // Letters out of order, twice, or of no switch, a projection there is none of, a camera off the planet: no word.
    expect(parseView('Onb_Obb_Obz_Fx_Fmollweide_V200x0x100_V0x95x100_V0x0x0_V0x0x2401_V1x2_V1.25x2x100')).toEqual({});
    // The longest view the page writes fits.
    const longest = viewText({ layer: 'a'.repeat(24), day: 99999, clock: 0.999, month: 11, era: 9999, polity: 99999, pin: [-179.99, -89.99], flat: 'equirect', overlays: 'bcdgklmnrstuw', camera: [-179.9, -89.9, 2400] });
    expect(longest.length).toBeGreaterThan(100);
    expect(longest.length).toBeLessThanOrEqual(VIEW_MAX);
    expect(viewText(parseView(longest))).toBe(longest);
  });
  it('says what a link asks for', () => {
    const names = (id: string) => ({ tides: 'Tides' })[id];
    expect(describeView(parseView('Ltides_D12_T750_C3_P12.5x-33.25'), names)).toBe('the Tides layer, day 12 at 18:00, an open card and a pinned spot');
    expect(describeView(parseView('D1_T500'), names, 30)).toBe('day 1 at 15:00');
    expect(describeView(parseView('Fm_Obn_V10x20x250'), names)).toBe('the flat map, its overlays and where the view stood');
    expect(describeView(parseView('Lnope'), names)).toBe('');
    expect(describeView({}, names)).toBe('');
  });
});
