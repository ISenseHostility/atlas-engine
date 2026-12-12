import { describe, expect, it } from 'vitest';
import { sunLongitude } from './daytime';
import {
  clockTime,
  litShare,
  moonAltitude,
  moonPhase,
  moonsNow,
  nextHighWater,
  phaseIconSVG,
  phaseName,
  portLag,
  skyText,
  tideCurveSVG,
  tideHeight,
  tideKind,
  tideNow,
  tideNowText,
  tideRange,
  tideTable,
  tideTableText,
} from './moons';

const TAU = 2 * Math.PI;
const one = { moons: [{ days: 29.5, hours: 708, size: 1, tide: 1 }] };
const three = {
  moons: [
    { days: 12, hours: 288, size: 1, tide: 6.05 },
    { days: 31.2, hours: 748.8, size: 0.3, tide: 0.27 },
    { days: 4.8, hours: 115.2, size: 0.08, tide: 3.03 },
  ],
};
const port = { site: 7, lon: 40, rangeM: 4 };

describe('moon phases', () => {
  it('come round once in the moon’s days', () => {
    const p = moonPhase(29.5, 0, 3.25);
    expect(moonPhase(29.5, 0, 3.25 + 29.5)).toBeCloseTo(p, 9);
    expect(moonPhase(29.5, 0, 3.25 + 29.5 / 2)).toBeCloseTo((p + 0.5) % 1, 9);
    expect(moonPhase(0, 0, 5)).toBe(0);
  });

  it('are named and lit', () => {
    expect([0, 0.1, 0.25, 0.4, 0.5, 0.6, 0.75, 0.9, 0.99].map(phaseName)).toEqual([
      'new',
      'waxing crescent',
      'first quarter',
      'waxing gibbous',
      'full',
      'waning gibbous',
      'last quarter',
      'waning crescent',
      'new',
    ]);
    expect(litShare(0)).toBeCloseTo(0);
    expect(litShare(0.25)).toBeCloseTo(0.5);
    expect(litShare(0.5)).toBeCloseTo(1);
  });

  it('counts the clock’s time in days', () => {
    expect(clockTime(3, 0.25)).toBe(3.25);
    expect(clockTime(3, 1.25)).toBe(3.25);
  });
});

describe('the moons in the sky', () => {
  it('stand with the star when new and opposite it when full', () => {
    for (const time of [0, 2.4, 9.75, 40.1]) {
      for (const m of moonsNow(three, time)) {
        const apart = (((m.lon - sunLongitude(time % 1)) % TAU) + TAU) % TAU;
        expect(apart / TAU).toBeCloseTo(m.phase, 6);
        expect(Math.abs(m.lat)).toBeLessThan(0.17);
        expect(m.radius).toBeGreaterThan(0.01);
        expect(m.distance).toBeGreaterThan(1.5);
      }
    }
    expect(moonsNow(undefined, 3)).toEqual([]);
    expect(moonsNow({ moons: [] }, 3)).toEqual([]);
  });

  it('a full moon is up at midnight and down at noon', () => {
    // Find a time of full moon at noon on longitude 0: the star over longitude 0, the moon opposite.
    let time = 0.5;
    while (Math.abs(moonPhase(29.5, 0, time) - 0.5) > 0.02) time += 1;
    const [m] = moonsNow(one, time);
    expect(moonAltitude(m, Math.PI, 0)).toBeGreaterThan(1.2); // midnight on the far side
    expect(moonAltitude(m, 0, 0)).toBeLessThan(-1.2);
    expect(skyText([m], Math.PI, 0)).toBe('Moon up, full');
    expect(skyText([m], 0, 0)).toBe('The moon is down');
    expect(skyText([], 0, 0)).toBe('');
    expect(skyText(moonsNow(three, 1.3), 0.4, 0.2)).toMatch(/moon up|No moon is up/);
  });

  it('draws a face for each phase', () => {
    expect(phaseIconSVG(0)).not.toContain('moon-lit');
    const first = phaseIconSVG(0.25, 16, 'First <moon>');
    expect(first).toContain('<title>First &lt;moon></title>');
    expect(first).toContain('moon-lit');
    // Waxing is lit on the right, waning on the left: the outer arc sweeps the other way.
    expect(phaseIconSVG(0.3)).toContain('0 0 1 7 13.5');
    expect(phaseIconSVG(0.7)).toContain('0 0 0 7 13.5');
    for (const p of [0.1, 0.3, 0.5, 0.7, 0.9]) expect(phaseIconSVG(p)).not.toContain('NaN');
  });
});

describe('the tide at a harbour', () => {
  it('stays inside the harbour’s range and reaches it at springs', () => {
    let lo = Infinity;
    let hi = -Infinity;
    for (let i = 0; i < 60 * 96; i++) {
      const h = tideHeight(one, port, i / 96);
      lo = Math.min(lo, h);
      hi = Math.max(hi, h);
    }
    expect(lo).toBeGreaterThanOrEqual(-1e-9);
    expect(hi).toBeLessThanOrEqual(4 + 1e-9);
    expect(hi - lo).toBeGreaterThan(3.9);
  });

  it('turns four times a day under one moon', () => {
    const turns = tideTable(one, port, 5);
    expect(turns.length).toBeGreaterThanOrEqual(3);
    expect(turns.length).toBeLessThanOrEqual(5);
    for (let k = 1; k < turns.length; k++) {
      expect(turns[k].kind).not.toBe(turns[k - 1].kind);
      expect(turns[k].local).toBeGreaterThan(turns[k - 1].local);
    }
    for (const t of turns) {
      expect(t.local).toBeGreaterThanOrEqual(0);
      expect(t.local).toBeLessThan(1);
      const near = tideHeight(one, port, 5 + t.local - port.lon / 360);
      expect(t.m).toBeCloseTo(near, 1);
    }
    const highs = turns.filter((t) => t.kind === 'high');
    const lows = turns.filter((t) => t.kind === 'low');
    expect(Math.min(...highs.map((t) => t.m))).toBeGreaterThan(Math.max(...lows.map((t) => t.m)));
    expect(tideTableText(turns, 24)).toMatch(/^High water \d\d:\d\d( and \d\d:\d\d)? · low water \d\d:\d\d/);
    expect(tideTableText([], 24)).toBe('The water hardly moves');
  });

  it('runs to springs and neaps with the moon', () => {
    const ranges = Array.from({ length: 30 }, (_, day) => tideRange(tideTable(one, port, day)));
    const most = Math.max(...ranges);
    const least = Math.min(...ranges);
    expect(most).toBeGreaterThan(3.7);
    // The star's pull is 0.46 of the moon's: at neaps they work against each other.
    expect(least).toBeLessThan(2);
    expect(least).toBeGreaterThan(1);
    const kinds = Array.from({ length: 30 }, (_, day) => tideKind(tideTable(one, port, day), port.rangeM));
    expect(kinds).toContain('a spring tide');
    expect(kinds).toContain('a neap tide');
    expect(tideKind([], 4)).toBe('');
  });

  it('follows the star alone on a world without a moon', () => {
    const bare = { moons: [] };
    const a = tideTable(bare, port, 2);
    const b = tideTable(bare, port, 9);
    expect(a.length).toBe(4);
    expect(b.map((t) => t.local.toFixed(3))).toEqual(a.map((t) => t.local.toFixed(3)));
    expect(tideRange(a)).toBeCloseTo(4, 1);
  });

  it('gives every harbour its own hour of high water', () => {
    expect(portLag(1)).not.toBeCloseTo(portLag(2), 2);
    expect(portLag(5)).toBe(portLag(5));
    const other = tideTable(one, { ...port, site: 8 }, 5);
    expect(other[0].local).not.toBeCloseTo(tideTable(one, port, 5)[0].local, 2);
  });

  it('says how the water stands now', () => {
    const turns = tideTable(one, port, 5);
    const high = turns.find((t) => t.kind === 'high')!;
    const before = tideNow(one, port, 5 + high.local - port.lon / 360 - 0.04);
    const after = tideNow(one, port, 5 + high.local - port.lon / 360 + 0.04);
    expect(before.rising).toBe(true);
    expect(after.rising).toBe(false);
    expect(tideNowText({ m: 1.84, rising: true })).toBe('1.8 m and rising');
    expect(tideNowText({ m: 0.31, rising: false })).toBe('0.3 m and falling');
  });

  it('draws the day’s water', () => {
    const svg = tideCurveSVG(three, port, 3, 200, 40, 0.5);
    expect(svg).toContain('class="tide-line"');
    expect(svg).toContain('class="tide-now" x1="100"');
    expect(svg).not.toContain('NaN');
    expect(tideCurveSVG(three, port, 3)).not.toContain('tide-now');
  });
});

// The server follows a journey through the tides with its own copy of these
// sums (backend/internal/travel/tide.go). The figures below are the ones its
// test holds too: change one side and the other must follow.
describe('the tide as the server works it out', () => {
  const two = {
    moons: [
      { days: 29.5, hours: 708, size: 1, tide: 1 },
      { days: 76.7, hours: 1840.8, size: 0.2, tide: 0.044 },
    ],
  };
  it('stands at the same height', () => {
    expect(tideHeight(two, { site: 3, lon: 12.5, rangeM: 4.2 }, 10.25)).toBeCloseTo(3.4036, 3);
    expect(tideHeight(two, { site: 17, lon: -140, rangeM: 2 }, 311.9)).toBeCloseTo(0.5949, 3);
    expect(tideHeight(two, { site: -1, lon: 0, rangeM: 6 }, 0)).toBeCloseTo(4.1244, 3);
  });
  it('comes to its next high water at the same moment', () => {
    const high = nextHighWater(two, { site: 3, lon: 12.5, rangeM: 4.2 }, 10.25)!;
    expect(high.time).toBeCloseTo(10.6919, 3);
    expect(high.m).toBeCloseTo(4.1315, 3);
  });
});
