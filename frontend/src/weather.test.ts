import { afterEach, describe, expect, it } from 'vitest';
import type { JourneyLog, WeatherDay } from './api/client';
import { compassWord, dayText, fallText, forecastCaption, forecastSVG, logLine, logLines, logRows, momentText, OPEN_SKIES, rangeText, SKIES, skyName, tempAt, windText } from './weather';
import { setUnits } from './units';

const day = (over: Partial<WeatherDay> = {}): WeatherDay => ({ day: 12, month: 0, sky: 'rain', skyId: 6, cloud: 0.9, highC: 16, lowC: 9, rainMm: 5.2, windMs: 6, windFrom: 225, ...over });

afterEach(() => setUnits('metric'));

describe('the skies', () => {
  it('are numbered as the server numbers them', () => {
    // backend/internal/weather: SkyClear is 1 and SkyGreatStorm 14, in this order.
    expect(SKIES.map((s) => s.id)).toEqual(Array.from({ length: 14 }, (_, i) => i + 1));
    expect(SKIES.map((s) => s.key)).toEqual(['clear', 'fair', 'cloudy', 'fog', 'showers', 'rain', 'downpour', 'thunder', 'sleet', 'snow', 'blizzard', 'gale', 'storm', 'greatstorm']);
    expect(new Set(SKIES.map((s) => s.color)).size).toBe(SKIES.length);
    expect([...OPEN_SKIES]).toEqual([1, 2]);
    expect(skyName(8)).toBe('Thunderstorm');
    expect(skyName(99)).toBe('');
  });
});

describe('a day of weather', () => {
  it('names the wind by where it blows from', () => {
    expect([0, 44, 46, 180, 225, 359, -90, 720].map(compassWord)).toEqual(['north', 'north-east', 'north-east', 'south', 'south-west', 'north', 'west', 'north']);
    expect(windText({ windMs: 0.8, windFrom: 10 })).toBe('calm');
    expect(windText({ windMs: 6, windFrom: 225 })).toBe('a fresh wind from the south-west, 6 m/s');
    expect(windText({ windMs: 19, windFrom: 0 })).toBe('a gale from the north, 19 m/s');
    expect(windText({ windMs: 31, windFrom: 90 })).toMatch(/^a hurricane wind from the east/);
  });
  it('says what falls', () => {
    expect(fallText({ rainMm: 0 })).toBe('');
    expect(fallText({ rainMm: 5.2 })).toBe('5.2 mm of rain');
    expect(fallText({ rainMm: 31.6 })).toBe('32 mm of rain');
    expect(fallText({ rainMm: 8, snow: true })).toBe('about 8 cm of snow');
    setUnits('imperial');
    expect(fallText({ rainMm: 25.4 })).toBe('1.00 in of rain');
    expect(fallText({ rainMm: 25.4, snow: true })).toBe('about 10 in of snow');
  });
  it('reads as one line', () => {
    expect(rangeText({ lowC: -3.4, highC: 4 })).toBe('−3 to 4 °C');
    expect(dayText(day())).toBe('Rain · 9 to 16 °C · 5.2 mm of rain · a fresh wind from the south-west, 6 m/s');
    expect(dayText(day({ sky: 'clear', skyId: 1, rainMm: 0, windMs: 1, ice: true }))).toBe('Clear · 9 to 16 °C · calm · the sea is frozen');
    // The afternoon is the warm end of the day and the hour before dawn the cold one.
    expect(tempAt(day(), 0.6)).toBeGreaterThan(tempAt(day(), 0.2));
    expect(dayText(day(), 0.6)).toMatch(/9 to 16 °C, 1[4-6] °C now/);
    setUnits('imperial');
    expect(dayText(day())).toBe('Rain · 48 to 61 °F · 0.20 in of rain · a fresh wind from the south-west, 13 mph');
  });
});

describe('a week of weather', () => {
  const week = [day(), day({ day: 13, sky: 'clear', skyId: 1, rainMm: 0, highC: 19, lowC: 4 }), day({ day: 14, sky: 'snow', skyId: 10, snow: true, rainMm: 3, highC: 1, lowC: -6 })];
  it('is drawn a column a day', () => {
    const svg = forecastSVG(week);
    expect(svg).toContain('<svg class="forecast"');
    expect(svg.match(/class="forecast-sky"/g)).toHaveLength(3);
    expect(svg).toContain('data-sky="snow"');
    expect(svg).toContain('aria-label="The weather of 3 days from day 13: rain, clear, snow"');
    expect(svg).toContain('<title>Day 14: Clear');
    expect(svg).not.toContain('NaN');
    expect(forecastSVG([])).toBe('');
  });
  it('is summed up in a line', () => {
    expect(forecastCaption(week)).toBe('rain or snow on 2 of 3 days · −6 to 19 °C');
    expect(forecastCaption([week[1]])).toBe('dry for 1 day · 4 to 19 °C');
    expect(forecastCaption([week[2]])).toBe('snow on 1 of 1 day · −6 to 1 °C');
    expect(forecastCaption([])).toBe('');
  });
});

describe('a journey day by day', () => {
  const log: JourneyLog = {
    start: 12.4,
    arrive: 16.1,
    days: 3.7,
    done: true,
    tideDays: 0.3,
    heldDays: 1,
    entries: [
      { day: 12, fromKm: 0, toKm: 30, lon: 1, lat: 0, weather: day(), note: 'mud' },
      { day: 13, fromKm: 30, toKm: 30, lon: 2, lat: 0, weather: day({ day: 13, sky: 'storm', skyId: 13, windMs: 26 }), note: 'harbour', port: 'Velm' },
      { day: 14, fromKm: 30, toKm: 190, lon: 5, lat: 0, sea: true, weather: day({ day: 14, sky: 'fair', skyId: 2, rainMm: 0, highC: 21, lowC: 12 }), note: 'tide', port: 'Velm' },
      { day: 15, fromKm: 190, toKm: 300, lon: 90, lat: 0, sea: true, weather: day({ day: 15, sky: 'clear', skyId: 1, rainMm: 0, highC: 22, lowC: 2 }) },
    ],
    sailings: [{ port: 'Velm', lon: 2, reach: 13.1, sail: 14.4, highM: 3.26, heldDays: 1, held: 'storms' }],
  };
  it('tells a moment by the place’s own clock', () => {
    expect(momentText(16.1, 0, 24)).toBe('day 17 at 02:24');
    expect(momentText(16.1, 90, 24)).toBe('day 17 at 08:24');
    expect(momentText(16.1, -90, 24)).toBe('day 16 at 20:24');
  });
  it('sums the journey up for the ruler', () => {
    expect(logRows(log, 24)).toEqual([
      ['Setting out now', '4 days', 'arriving on day 17 at 08:24 there · 7 hours waiting for the tide · 1 day held in harbour by the weather'],
      ['Weather on the way', 'rain or snow on 2 of 4 days', 'coldest night 2 °C · warmest afternoon 22 °C · 2 days slowed or lost'],
      ['Sails from Velm', 'day 15 at 09:44', 'on the high water, 3.3 m · held 1 day by a storm · 1 day after reaching the quay · the harbour’s own clock'],
    ]);
    expect(logRows({ ...log, entries: [] }, 24)).toEqual([]);
    const lost = logRows({ ...log, done: false, sailings: [{ port: '', lon: 0, reach: 1, sail: 1, highM: null, heldDays: 0 }] }, 24);
    expect(lost[0].slice(1)).toEqual(['more than 4 days', 'not there yet when the log ends · 7 hours waiting for the tide · 1 day held in harbour by the weather']);
    expect(lost[2]).toEqual(['Puts to sea', 'day 2 at 00:00', 'as soon as the ship is loaded · the harbour’s own clock']);
  });
  it('writes a line a day', () => {
    expect(log.entries.map(logLine)).toEqual([
      'Day 13 · rain, 9 to 16 °C · 30 km · rain and mud',
      'Day 14 · storm, 9 to 16 °C · in Velm · held in harbour',
      'Day 15 · fair, some cloud, 12 to 21 °C · 160 km at sea · waiting for the tide at Velm',
      'Day 16 · clear, 2 to 22 °C · 110 km at sea',
    ]);
    setUnits('imperial');
    expect(logLine(log.entries[0])).toBe('Day 13 · rain, 48 to 61 °F · 19 mi · rain and mud');
  });
  it('cuts a long log in the middle', () => {
    const long = { ...log, entries: Array.from({ length: 100 }, (_, i) => ({ ...log.entries[0], day: i })) };
    const { lines, skipped, head } = logLines(long, 10);
    expect([lines.length, skipped, head]).toEqual([10, 90, 7]);
    expect(lines[6].text).toMatch(/^Day 7 /);
    expect(lines[7].text).toMatch(/^Day 98 /);
    expect(logLines(log).skipped).toBe(0);
    expect(logLines(log).lines[1].sky).toBe('#c2553f');
  });
});
