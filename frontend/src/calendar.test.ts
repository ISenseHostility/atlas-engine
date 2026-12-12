import { describe, expect, it } from 'vitest';
import type { Calendar } from './api/client';
import { calendarLines, dateOf, skySummary, tideText, tideWord, trimNumber } from './calendar';

const earth: Calendar = {
  dayHours: 24,
  yearHours: 8766,
  yearDays: 365.25,
  moons: [{ days: 29.5, hours: 708, size: 1, tide: 1 }],
  months: 12,
  monthDays: 29.5,
  oddDays: 11.25,
  tide: 1.46,
};

describe('the calendar', () => {
  it('trims numbers', () => {
    expect(trimNumber(29.5)).toBe('29.5');
    expect(trimNumber(30)).toBe('30');
    expect(trimNumber(365.25, 0)).toBe('365');
  });
  it('writes Earth’s sky as Earth’s calendar', () => {
    expect(calendarLines(earth)).toEqual(['Day of 24 hours · year of 365 days', 'One moon, 29.5 days round', '12 months of 29.5 days and 11 days over', 'Tides like Earth’s: 1× Earth’s', 'Eclipses: about 2.4 of the star and 1.4 of the moon a year']);
  });
  it('counts a moonless year in twelve parts', () => {
    const bare: Calendar = { ...earth, moons: [], monthDays: 30.44, oddDays: 0, tide: 0.46 };
    expect(calendarLines(bare)).toEqual(['Day of 24 hours · year of 365 days', 'No moon: the year is counted in twelve parts', '12 months of 30.4 days', 'Tides slight: 0.3× Earth’s']);
  });
  it('lists several moons', () => {
    const three: Calendar = {
      ...earth,
      moons: [
        { days: 12, hours: 288, size: 1, tide: 6 },
        { days: 31.2, hours: 749, size: 0.3, tide: 0.27 },
        { days: 4.8, hours: 115, size: 0.08, tide: 3 },
      ],
      months: 30,
      monthDays: 12,
      oddDays: 5.25,
      tide: 9.73,
    };
    // The third moon goes round so near that it covers the star and goes dark at every round.
    expect(calendarLines(three).slice(1)).toEqual([
      '3 moons, 12, 31.2 and 4.8 days round',
      '30 months of 12 days and 5 days over',
      'Tides fierce: 6.7× Earth’s',
      'Eclipses: about 87 of the star and 85 of the moons a year',
    ]);
  });
  it('puts the tides in a word', () => {
    expect([0.46, 1, 1.46, 2.5, 6].map(tideWord)).toEqual(['slight', 'gentle', 'like Earth’s', 'strong', 'fierce']);
    expect(tideText(4.24)).toBe('4.2 m');
    expect(tideText(12.6)).toBe('13 m');
  });
  it('sums the sky up for the step', () => {
    expect(skySummary(0, 29.5)).toBe('No moon');
    expect(skySummary(1, 29.5)).toBe('1 moon · month of 29.5 days');
    expect(skySummary(3, 12)).toBe('3 moons · month of 12 days');
  });
  it('finds the date of a day of the year', () => {
    expect(dateOf(earth, 0)).toEqual({ month: 0, day: 1 });
    expect(dateOf(earth, 29.4)).toEqual({ month: 0, day: 30 });
    expect(dateOf(earth, 29.6)).toEqual({ month: 1, day: 1 });
    expect(dateOf(earth, 354.5)).toEqual({ month: -1, day: 1 });
    expect(dateOf(earth, 365.25 + 3)).toEqual({ month: 0, day: 4 });
    expect(dateOf(earth, -1)).toEqual({ month: -1, day: 11 });
  });
});
