import { describe, expect, it } from 'vitest';
import { calendarLines } from './calendar';
import { sunLongitude, wrapDay } from './daytime';
import {
  eclipseNow,
  eclipsesAYear,
  eclipsesBetween,
  eclipseText,
  moonBody,
  moonShade,
  moonShadeText,
  nextEclipse,
  shadowNow,
  shadowPlace,
  starCover,
  starCoverText,
} from './eclipses';
import { moonAltitude, moonOff, moonPhase, moonsNow } from './moons';

const RAD = Math.PI / 180;
const moon = { days: 29.53, hours: 708.72, size: 1, tide: 1 };
const earth = { moons: [moon], yearDays: 365.25 };
const three = {
  moons: [
    { days: 12, hours: 288, size: 1, tide: 6.05 },
    { days: 31.2, hours: 748.8, size: 0.3, tide: 0.27 },
    { days: 4.8, hours: 115.2, size: 0.08, tide: 3.03 },
  ],
  yearDays: 365.25,
};
const years = (n: number) => n * 365.25;

describe('a moon in the sky', () => {
  it('stands as far out and is as large as Earth’s, for Earth’s month and weight', () => {
    const b = moonBody(moon);
    expect(b.distance).toBeCloseTo(60.27, 1);
    expect(b.radius).toBeCloseTo(0.2727, 4);
    // A shorter month is a nearer moon, a lighter moon a smaller one.
    expect(moonBody({ hours: 240, size: 1 }).distance).toBeLessThan(b.distance);
    expect(moonBody({ hours: 708.72, size: 0.3 }).radius).toBeLessThan(b.radius);
  });
  it('strays from the star’s plane, and crosses it at places that drift', () => {
    let most = 0;
    for (let t = 0; t < 60; t += 0.25) most = Math.max(most, Math.abs(moonOff(earth, 0, t)));
    expect(most).toBeGreaterThan(4.5 * RAD);
    expect(most).toBeLessThanOrEqual(5 * RAD + 1e-9);
    // New moons a year apart do not stand the same way against the plane.
    const news = eclipsesBetween({ moons: [{ ...moon, hours: 20000 }], yearDays: 365.25 }, 0, 1);
    expect(news).toEqual([]);
    const at = (n: number) => moonOff(earth, 0, (n - 0.12) * moon.days);
    expect(Math.abs(at(1) - at(13))).toBeGreaterThan(0.2 * RAD);
  });
  it('follows the star north and south with the seasons', () => {
    const t = (1 - 0.12) * moon.days; // a new moon
    expect(moonPhase(moon.days, 0, t)).toBeCloseTo(0, 6);
    const plain = moonsNow(earth, t)[0];
    const summer = moonsNow(earth, t, 20 * RAD)[0];
    expect(summer.lat - plain.lat).toBeCloseTo(20 * RAD, 6);
    const full = moonsNow(earth, t + moon.days / 2, 20 * RAD)[0];
    expect(full.lat - full.off).toBeCloseTo(-20 * RAD, 6);
  });
});

describe('eclipses', () => {
  const all = eclipsesBetween(earth, 0, years(60));
  const star = all.filter((e) => e.of === 'star');
  const dark = all.filter((e) => e.of === 'moon');

  it('come about as often as on Earth under a moon like Earth’s', () => {
    const rate = eclipsesAYear(earth);
    expect(rate.star).toBeGreaterThan(2);
    expect(rate.star).toBeLessThan(2.8);
    expect(rate.moon).toBeGreaterThan(1.1);
    expect(rate.moon).toBeLessThan(1.9);
    // Not at every new and full moon: most pass the line to the star by.
    expect(all.length).toBeLessThan(0.25 * 2 * (years(60) / moon.days));
  });
  it('fall at a new moon for the star and at a full moon for the moon, in order', () => {
    for (const e of star) expect(Math.min(moonPhase(moon.days, 0, e.time), 1 - moonPhase(moon.days, 0, e.time))).toBeLessThan(1e-6);
    for (const e of dark) expect(moonPhase(moon.days, 0, e.time)).toBeCloseTo(0.5, 6);
    for (let i = 1; i < all.length; i++) expect(all[i].time).toBeGreaterThanOrEqual(all[i - 1].time);
  });
  it('come in seasons about half a year apart', () => {
    // Between two eclipses lies either a fortnight or a month, or most of half a year.
    for (let i = 1; i < all.length; i++) {
      const gap = all[i].time - all[i - 1].time;
      expect(gap < 31 || (gap > 130 && gap < 180)).toBe(true);
    }
  });
  it('are total, annular and partial, and last hours', () => {
    const kinds = new Set(star.map((e) => e.kind));
    expect(kinds).toEqual(new Set(['total', 'annular', 'partial']));
    expect(new Set(dark.map((e) => e.kind))).toEqual(new Set(['total', 'partial']));
    for (const e of star) expect(2 * e.half * 24).toBeLessThan(6.5);
    for (const e of dark) expect(2 * e.half * 24).toBeLessThan(4.2);
    expect(Math.max(...star.map((e) => 2 * e.half * 24))).toBeGreaterThan(5);
    expect(Math.max(...dark.map((e) => 2 * e.half * 24))).toBeGreaterThan(3);
  });
  it('are found from the clock: the next one, and the one under way', () => {
    const first = nextEclipse(earth, 0)!;
    expect(first).toEqual(all[0]);
    expect(nextEclipse(earth, first.time + 1e-6)).toEqual(all[1]);
    expect(eclipseNow(earth, first.time)).toEqual(first);
    expect(eclipseNow(earth, first.time + first.half * 0.9)).toEqual(first);
    expect(eclipseNow(earth, first.time + first.half * 1.1 + 0.01)).toBeNull();
    expect(eclipseNow(earth, first.time - 3)).toBeNull();
    expect(nextEclipse({ moons: [], yearDays: 365.25 }, 0)).toBeNull();
    expect(eclipsesBetween(undefined, 0, 1000)).toEqual([]);
  });
  it('are told in words', () => {
    expect(eclipseText({ of: 'star', k: 0, kind: 'total', time: 0, half: 0.1 }, 1)).toBe('Total eclipse of the star by the moon');
    expect(eclipseText({ of: 'star', k: 2, kind: 'annular', time: 0, half: 0.1 }, 3)).toBe('Annular eclipse of the star by the third moon');
    expect(eclipseText({ of: 'moon', k: 1, kind: 'partial', time: 0, half: 0.1 }, 3)).toBe('Partial eclipse of the second moon');
    expect(calendarLines({ dayHours: 24, yearHours: 8766, months: 12, monthDays: 29.53, oddDays: 10.9, tide: 1.46, ...earth }).at(-1)).toMatch(
      /^Eclipses: about 2\.\d of the star and 1\.\d of the moon a year$/,
    );
  });
  it('come more often under several moons', () => {
    const rate = eclipsesAYear(three);
    expect(rate.star + rate.moon).toBeGreaterThan(8);
    expect(new Set(eclipsesBetween(three, 0, years(20)).map((e) => e.k)).size).toBe(3);
  });
});

describe('an eclipse of the star', () => {
  const central = eclipsesBetween(earth, 0, years(60)).filter((e) => e.of === 'star' && e.kind !== 'partial');
  const total = central.find((e) => e.kind === 'total')!;
  const ring = central.find((e) => e.kind === 'annular')!;

  it('throws a shadow on the day side, deepest under its middle', () => {
    for (const [e, tilt] of [
      [total, 0],
      [ring, 15 * RAD],
    ] as const) {
      const shadow = shadowNow(earth, e.time)!;
      expect(shadow).not.toBeNull();
      expect(Math.hypot(shadow.x, shadow.y)).toBeLessThan(1 + Math.abs(shadow.umbra));
      const sunLon = sunLongitude(wrapDay(e.time));
      const [lon, lat] = shadowPlace(shadow, sunLon, tilt);
      const here = starCover(shadow, sunLon, tilt, lon, lat)!;
      expect(here.kind).toBe(e.kind);
      expect(here.covered).toBeGreaterThan(0.9);
      // Some way off the star is partly covered, less the farther off; far away not at all, nor on the night side.
      const near = starCover(shadow, sunLon, tilt, lon + 8 * RAD, lat);
      const far = starCover(shadow, sunLon, tilt, lon + 16 * RAD, lat);
      if (near && far) {
        expect(near.kind).toBe('partial');
        expect(near.covered).toBeGreaterThan(far.covered);
      }
      expect(starCover(shadow, sunLon, tilt, sunLon + Math.PI, -tilt)).toBeNull();
      // Under the middle of the shadow the moon stands before the star.
      const up = moonsNow(earth, e.time, tilt)[0];
      expect(moonAltitude(up, lon, lat)).toBeGreaterThan(0);
    }
    expect(total.kind === 'total' && shadowNow(earth, total.time)!.umbra > 0).toBe(true);
    expect(shadowNow(earth, ring.time)!.umbra).toBeLessThan(0);
  });
  it('moves east across the planet and is gone when it ends', () => {
    const before = shadowNow(earth, total.time - total.half * 0.5)!;
    const after = shadowNow(earth, total.time + total.half * 0.5)!;
    expect(after.x).toBeGreaterThan(before.x);
    expect(shadowNow(earth, total.time + total.half * 1.2)).toBeNull();
    expect(shadowNow(earth, total.time + moon.days / 2)).toBeNull();
    expect(shadowNow(undefined, 0)).toBeNull();
  });
  it('is told as the place sees it', () => {
    expect(starCoverText({ k: 0, kind: 'total', covered: 1 }, 1)).toBe('Total: the moon covers the star');
    expect(starCoverText({ k: 0, kind: 'annular', covered: 0.95 }, 1)).toBe('A ring of the star round the moon');
    expect(starCoverText({ k: 1, kind: 'partial', covered: 0.416 }, 3)).toBe('The second moon covers 42% of the star’s width');
  });
});

describe('an eclipse of a moon', () => {
  const dark = eclipsesBetween(earth, 0, years(60)).filter((e) => e.of === 'moon');
  it('takes the moon into the planet’s shadow and out again', () => {
    const total = dark.find((e) => e.kind === 'total')!;
    const partial = dark.find((e) => e.kind === 'partial')!;
    expect(moonShade(earth, 0, total.time)).toBe(1);
    expect(moonShade(earth, 0, partial.time)).toBeGreaterThan(0);
    expect(moonShade(earth, 0, partial.time)).toBeLessThan(1);
    expect(moonShade(earth, 0, total.time - total.half * 1.05)).toBe(0);
    expect(moonShade(earth, 0, total.time + total.half * 1.05)).toBe(0);
    expect(moonShade(earth, 0, total.time - total.half * 0.9)).toBeGreaterThan(0);
    // A new moon is never in the planet's shadow.
    expect(moonShade(earth, 0, total.time + moon.days / 2)).toBe(0);
    expect(moonShade(earth, 3, total.time)).toBe(0);
  });
  it('is told in words', () => {
    expect(moonShadeText(0, 1, 0)).toBe('');
    expect(moonShadeText(1, 1, 0)).toBe('Moon wholly in the planet’s shadow');
    expect(moonShadeText(0.4, 3, 2)).toBe('Third moon 40% in the planet’s shadow');
  });
});
