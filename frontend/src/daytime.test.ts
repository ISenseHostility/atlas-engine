import { describe, expect, it } from 'vitest';
import { advance, clockOfSun, clockText, dayPart, lampFactor, localTime, localTimeText, sunAltitude, sunLongitude, wrapDay, SECONDS_PER_DAY } from './daytime';

const RAD = Math.PI / 180;

describe('the time of day', () => {
  it('puts the star over longitude 0 at noon there, and moves it west as the day goes on', () => {
    expect(sunLongitude(0.5)).toBeCloseTo(0);
    expect(sunLongitude(0.75) / RAD).toBeCloseTo(-90);
    expect(sunLongitude(0.25) / RAD).toBeCloseTo(90);
    expect(Math.abs(sunLongitude(0)) / RAD).toBeCloseTo(180);
    for (const clock of [0, 0.1, 0.5, 0.9]) expect(clockOfSun(sunLongitude(clock))).toBeCloseTo(clock);
  });
  it('reads a later hour to the east', () => {
    const sun = sunLongitude(0.5);
    expect(localTime(sun, 0)).toBeCloseTo(0.5);
    expect(localTime(sun, 90 * RAD)).toBeCloseTo(0.75);
    expect(localTime(sun, -90 * RAD)).toBeCloseTo(0.25);
    expect(localTime(170 * RAD, -170 * RAD)).toBeCloseTo(0.5 + 20 / 360);
  });
  it('knows day from night, and the twilight between', () => {
    expect(sunAltitude(0, 0, 0.5) / RAD).toBeCloseTo(90);
    expect(sunAltitude(0, 0, 0) / RAD).toBeCloseTo(-90);
    expect(dayPart(sunAltitude(0, 0, 0.5), 0.5)).toBe('day');
    expect(dayPart(sunAltitude(0, 0, 0), 0)).toBe('night');
    expect(dayPart(sunAltitude(0, 0, 0.245), 0.245)).toBe('dawn');
    expect(dayPart(sunAltitude(0, 0, 0.755), 0.755)).toBe('dusk');
    // The pole in its summer has the star up at midnight.
    expect(dayPart(sunAltitude(85 * RAD, 23 * RAD, 0), 0)).toBe('day');
    expect(dayPart(sunAltitude(-85 * RAD, 23 * RAD, 0.5), 0.5)).toBe('night');
  });
  it('writes the hour on a clock of the planet’s own day', () => {
    expect(clockText(0, 24)).toBe('00:00');
    expect(clockText(0.5, 24)).toBe('12:00');
    expect(clockText(0.60417, 24)).toBe('14:30');
    expect(clockText(0.99999, 24)).toBe('00:00');
    expect(clockText(0.5, 30)).toBe('15:00');
    expect(clockText(-0.25, 10)).toBe('07:30');
    expect(clockText(0.5, 0)).toBe('12:00');
    expect(localTimeText(0, 0, 0, 0, 24)).toBe('12:00 · day');
    expect(localTimeText(0, 0, 180 * RAD, 0, 30)).toBe('00:00 of 30 h · night');
  });
  it('plays through one day in its seconds', () => {
    expect(advance(0.25, 0)).toBe(0.25);
    expect(advance(0, (SECONDS_PER_DAY * 1000) / 2)).toBeCloseTo(0.5);
    expect(advance(0.9, (SECONDS_PER_DAY * 1000) / 5)).toBeCloseTo(0.1);
    expect(wrapDay(-0.25)).toBe(0.75);
  });
  it('lights the rich brighter than the poor, within bounds', () => {
    expect(lampFactor(undefined)).toBe(1);
    expect(lampFactor(0)).toBe(1);
    expect(lampFactor(100)).toBe(1);
    expect(lampFactor(400)).toBe(1.5);
    expect(lampFactor(4)).toBe(0.4);
    expect(lampFactor(49)).toBeCloseTo(0.7);
    expect(lampFactor(144)).toBeCloseTo(1.2);
  });
});
