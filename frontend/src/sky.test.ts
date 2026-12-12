import { describe, expect, it } from 'vitest';
import type { CityRow, CountryRow, SkyLore } from './api/client';
import { skyDayText, skyFileName, skyHourText, skyLoreLines, skyTownNamed, skyTowns, townTime } from './sky';

const country = (id: number, capital: string, culture: number, people: number): CountryRow =>
  ({ id, name: `Land ${id}`, capital, lon: id * 10, lat: id * 5, culture, capitalPopulation: people }) as CountryRow;
const city = (name: string, in_: number, people: number): CityRow => ({ name, lon: 1, lat: 2, country: in_, population: people });

describe('the towns a chart can be drawn over', () => {
  const towns = skyTowns([country(1, 'Kel', 3, 100), country(2, 'Velm', 4, 900)], [city('Ar', 2, 50), city('Oss', 1, 70), city('Lone', 0, 10)]);

  it('lists the capitals first, the largest first', () => {
    expect(towns.map((t) => t.name)).toEqual(['Velm', 'Kel', 'Oss', 'Ar', 'Lone']);
    expect(towns[0]).toMatchObject({ capital: true, culture: 4, country: 2, lat: 10 });
  });

  it('gives a town the culture of its country', () => {
    expect(towns.find((t) => t.name === 'Ar')?.culture).toBe(4);
    expect(towns.find((t) => t.name === 'Lone')?.culture).toBe(0);
  });

  it('finds one by name', () => {
    expect(skyTownNamed(towns, ' velm ')?.name).toBe('Velm');
    expect(skyTownNamed(towns, 'Nowhere')).toBeUndefined();
    expect(skyTownNamed(towns, '')).toBeUndefined();
  });
});

describe('the day and the hour of a chart', () => {
  const calendar = { months: 12, monthDays: 30, yearDays: 365, dayHours: 24 };

  it('reads the hour of a town from the clock at longitude 0', () => {
    expect(townTime(0.5, 0)).toBe(0.5);
    expect(townTime(0.5, 90)).toBe(0.75);
    expect(townTime(0.5, -180)).toBe(0);
    expect(townTime(0.9, 90)).toBeCloseTo(0.15);
  });

  it('says the day in the calendar of the world', () => {
    expect(skyDayText(calendar, 0)).toBe('Day 1 of the year · month 1, day 1');
    expect(skyDayText(calendar, 140)).toBe('Day 141 of the year · month 5, day 21');
    expect(skyDayText(calendar, 365 + 31)).toBe('Day 32 of the year · month 2, day 2 · year 2');
    expect(skyDayText(calendar, 362)).toBe('Day 363 of the year · day 3 of the days left over');
    expect(skyDayText(undefined, 4)).toBe('Day 5');
  });

  it('says the hour on the planet’s own clock', () => {
    expect(skyHourText(0.9375, calendar)).toBe('22:30');
    expect(skyHourText(0.5, { dayHours: 30 })).toBe('15:00');
  });

  it('names the file after the town and the day', () => {
    expect(skyFileName('Sán Tö', 140.6)).toBe('san-to-sky-day-141.svg');
    expect(skyFileName('', 0)).toBe('town-sky-day-1.svg');
  });
});

describe('what a people makes of the sky', () => {
  const figure = (name: string, road: boolean) => ({ name, meaning: `the ${name.toLowerCase()}`, stars: [1, 2, 3], lines: [] as [number, number][], ra: 0, dec: 0, road, roadLon: 0 });
  const lore: SkyLore = {
    culture: 1,
    people: 'Velmish',
    family: 1,
    figures: [figure('Karu', true), figure('Osh', false)],
    pole: null,
    bright: [{ star: 0, name: 'Tashu', meaning: 'the red fire' }],
    band: 'Sivel',
    bandMeaning: 'the silver river',
  };

  it('says it line by line', () => {
    expect(skyLoreLines(lore)).toEqual([
      { head: 'On the star’s road', text: 'Karu (the karu)' },
      { head: 'The other figures', text: 'Osh (the osh)' },
      { head: 'Bright stars', text: 'Tashu (the red fire)' },
      { head: 'The pale band', text: 'Sivel (the silver river)' },
      { head: 'The star that does not move', text: 'No bright star marks the pole of their sky' },
    ]);
    expect(skyLoreLines({ ...lore, pole: { star: 4, name: 'Suth', meaning: 'the still rock' } }).at(-1)?.text).toBe('Suth (the still rock)');
    expect(skyLoreLines(undefined)).toEqual([]);
  });
});
