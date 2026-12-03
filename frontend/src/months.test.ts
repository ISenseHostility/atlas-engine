import { describe, expect, it } from 'vitest';
import { orbitLongitude, monthCaption, monthDeclination, monthLayer, monthRainLabels, MONTHS, monthSeason, monthShown, monthStop, stopMonth } from './months';

const all = Array.from({ length: MONTHS }, (_, m) => m);

describe('the month that is drawn', () => {
  it('is the one picked, while the world has its twelve months', () => {
    expect(monthShown(3, 12)).toBe(3);
    expect(monthShown(0, 12)).toBe(0);
    expect(monthShown(null, 12)).toBeNull();
  });

  it('is none on a world without months: a draft climate, or an older server', () => {
    expect(monthShown(3, undefined)).toBeNull();
    expect(monthShown(3, 0)).toBeNull();
  });

  it('is none for a month that does not exist', () => {
    expect(monthShown(12, 12)).toBeNull();
    expect(monthShown(-1, 12)).toBeNull();
    expect(monthShown(2.5, 12)).toBeNull();
  });
});

describe('a month and its half-year', () => {
  it('counts months 2 to 7 as the north\'s summer', () => {
    expect(all.map(monthSeason).join('')).toBe('BAAAAAABBBBB');
  });

  it('gives each half-year six months', () => {
    expect(all.filter((m) => monthSeason(m) === 'A')).toHaveLength(6);
  });
});

describe('the layer of a month', () => {
  it('is numbered from 01 to 12', () => {
    expect(monthLayer('temperature', 0)).toBe('temperature01');
    expect(monthLayer('temperature', 3)).toBe('temperature04');
    expect(monthLayer('precipitation', 11)).toBe('precipitation12');
  });
});

describe('where the star stands in a month', () => {
  const tilt = (23.5 * Math.PI) / 180;
  const at = all.map((m) => monthDeclination(tilt, m));

  it('is north of the equator for the six months after the spring equinox, and south for the rest', () => {
    expect(at.slice(0, 6).every((d) => d > 0)).toBe(true);
    expect(at.slice(6).every((d) => d < 0)).toBe(true);
  });

  it('never passes the tilt, and comes close to it around the solstices', () => {
    for (const d of at) expect(Math.abs(d)).toBeLessThanOrEqual(tilt);
    expect(at[2]).toBeCloseTo(Math.asin(Math.sin(tilt) * Math.sin((75 * Math.PI) / 180)), 12);
    expect(at[2]).toBeGreaterThan(0.95 * tilt);
    expect(at[8]).toBeCloseTo(-at[2], 12);
  });

  it('mirrors itself across the year, and stays over the equator without a tilt', () => {
    for (const m of all) expect(at[(m + 6) % MONTHS]).toBeCloseTo(-at[m], 12);
    expect(Math.abs(monthDeclination(0, 4))).toBe(0);
  });
});

describe('the scrubber', () => {
  it('says what it stands on', () => {
    expect(monthCaption(null)).toBe('Whole year');
    expect(monthCaption(0)).toBe('Month 1 · north winter');
    expect(monthCaption(3)).toBe('Month 4 · north summer');
    expect(monthCaption(6)).toBe('Month 7 · north summer');
    expect(monthCaption(11)).toBe('Month 12 · north winter');
  });

  it('has the whole year on its first stop and the months on the twelve after it', () => {
    expect(monthStop(null)).toBe(0);
    expect(monthStop(0)).toBe(1);
    expect(monthStop(11)).toBe(12);
    expect(stopMonth(0)).toBeNull();
    for (const m of all) expect(stopMonth(monthStop(m))).toBe(m);
    expect(stopMonth(13)).toBeNull();
  });

  it('labels a month\'s rain at a twelfth of the yearly scale', () => {
    expect(monthRainLabels()).toEqual(['none', '83 mm', '333 mm']);
  });
});

describe('the orbit', () => {
  it('is the even year on a circle', () => {
    for (const y of [0, 0.25, 0.6]) expect(orbitLongitude(y)).toBe(2 * Math.PI * y);
  });

  it('starts at the equinox and runs fastest at perihelion', () => {
    const peri = (283 * Math.PI) / 180;
    expect(orbitLongitude(0, 0.1, peri) % (2 * Math.PI)).toBeCloseTo(0, 9);
    // Perihelion in the northern winter: the planet takes longer than half a year from equinox to equinox through the northern summer.
    expect(orbitLongitude(0.5, 0.1, peri)).toBeLessThan(Math.PI);
    // A month near perihelion covers more longitude than one at aphelion.
    const step = (y: number) => orbitLongitude(y + 0.01, 0.1, peri) - orbitLongitude(y, 0.1, peri);
    expect(step(0.78)).toBeGreaterThan(step(0.28));
  });

  it("moves a month's star with it", () => {
    const tilt = (23.5 * Math.PI) / 180;
    expect(monthDeclination(tilt, 2, 0.2, Math.PI / 2)).not.toBeCloseTo(monthDeclination(tilt, 2), 3);
  });
});
