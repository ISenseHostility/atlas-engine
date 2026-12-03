import { describe, expect, it } from 'vitest';
import { nameAlong, pathMiddle } from './namepath';

const RAD = Math.PI / 180;
/** A flat screen: ten pixels to the degree, north up. */
const flat = (lon: number, lat: number): [number, number] => [(lon / RAD) * 10, (-lat / RAD) * 10];
const letters = (n: number, width = 10) => Array.from({ length: n }, () => width);

describe('the middle of a line', () => {
  it('lies half way along it, by distance and not by vertex', () => {
    expect(pathMiddle([[0, 0], [10, 0]])).toBeCloseTo(0.5, 9);
    expect(pathMiddle([[0, 0], [10, 0], [20, 0]])).toBeCloseTo(1, 9);
    // One long stretch and two short ones: the middle is on the long one.
    expect(pathMiddle([[0, 0], [8, 0], [9, 0], [10, 0]])).toBeCloseTo(5 / 8, 9);
    expect(pathMiddle([[170, 0], [-170, 0]])).toBeCloseTo(0.5, 9);
  });

  it('is the first vertex of a line with no length', () => {
    expect(pathMiddle([[5, 5]])).toBe(0);
    expect(pathMiddle([[5, 5], [5, 5], [5, 5]])).toBe(1);
  });
});

describe('a name along a line', () => {
  const eastward: [number, number][] = [[0, 0], [5, 0], [10, 0], [15, 0], [20, 0]];

  it('is centred on the middle of the line, one letter after the other', () => {
    const laid = nameAlong(eastward, pathMiddle(eastward), letters(4), flat)!;
    expect(laid.reversed).toBe(false);
    expect(laid.glyphs.map((g) => Math.round(g.x))).toEqual([85, 95, 105, 115]);
    for (const g of laid.glyphs) {
      expect(g.y).toBeCloseTo(0, 9);
      expect(g.angle).toBeCloseTo(0, 9);
    }
  });

  it('reads left to right whichever way the line was drawn', () => {
    const westward = [...eastward].reverse();
    const laid = nameAlong(westward, pathMiddle(westward), [4, 8, 16, 12], flat)!;
    expect(laid.reversed).toBe(true);
    // The letters keep their order and their widths, from the left.
    expect(laid.glyphs.map((g) => g.x)).toEqual([82, 88, 100, 114]);
    for (const g of laid.glyphs) expect(Math.abs(g.angle)).toBeLessThan(1e-9);
  });

  it('turns each letter with the line and never upside down', () => {
    // Up to the north-east, then down to the south-east.
    const bent: [number, number][] = [[0, 0], [10, 3], [20, 0]];
    const laid = nameAlong(bent, pathMiddle(bent), letters(8), flat)!;
    expect(laid.glyphs[0].angle).toBeCloseTo(-Math.atan2(3, 10), 6);
    expect(laid.glyphs[7].angle).toBeCloseTo(Math.atan2(3, 10), 6);
    for (const g of laid.glyphs) expect(Math.abs(g.angle)).toBeLessThan(Math.PI / 2);
    // And the same line drawn the other way gives the same lettering.
    const back = nameAlong([...bent].reverse(), 1, letters(8), flat)!;
    back.glyphs.forEach((g, k) => {
      expect(g.x).toBeCloseTo(laid.glyphs[k].x, 6);
      expect(g.y).toBeCloseTo(laid.glyphs[k].y, 6);
      expect(g.angle).toBeCloseTo(laid.glyphs[k].angle, 6);
    });
  });

  it('does not fit a line shorter on screen than the name', () => {
    expect(nameAlong(eastward, 2, letters(20), flat)).not.toBeNull(); // 200 px of line, 200 px of name
    expect(nameAlong(eastward, 2, letters(21), flat)).toBeNull();
    // Off its middle the name runs out of line on one side.
    expect(nameAlong(eastward, 1, letters(12), flat)).toBeNull();
    expect(nameAlong(eastward, 1, letters(10), flat)).not.toBeNull();
    expect(nameAlong([[3, 3]], 0, letters(2), flat)).toBeNull();
    expect(nameAlong(eastward, 2, [], flat)).toBeNull();
  });

  it('is hidden when a part it needs is out of sight, and shown when only a part it does not need is', () => {
    const beyond = (limit: number) => (lon: number, lat: number) => (lon / RAD > limit ? null : flat(lon, lat));
    // The far end is over the horizon, but four letters never reach it.
    expect(nameAlong(eastward, 2, letters(4), beyond(15))).not.toBeNull();
    // Twelve letters need the line out to 16 degrees.
    expect(nameAlong(eastward, 2, letters(12), beyond(15))).toBeNull();
    // The middle itself is out of sight.
    expect(nameAlong(eastward, 2, letters(4), beyond(9))).toBeNull();
  });

  it('only looks at the part of the line the name needs', () => {
    const asked: number[] = [];
    nameAlong(eastward, 2.5, letters(4), (lon, lat) => {
      asked.push(Math.round(lon / RAD));
      return flat(lon, lat);
    });
    expect(asked.sort((a, b) => a - b)).toEqual([10, 15]);
    // A longer name looks further, and no further than it reaches.
    asked.length = 0;
    nameAlong(eastward, 2.5, letters(8), (lon, lat) => {
      asked.push(Math.round(lon / RAD));
      return flat(lon, lat);
    });
    expect(asked.sort((a, b) => a - b)).toEqual([5, 10, 15, 20]);
  });

  it('is cut by the edge of a flat map', () => {
    const jump = (a: number, b: number) => a / RAD < 12 !== b / RAD < 12;
    expect(nameAlong(eastward, 2, letters(4), flat, jump)).toBeNull(); // the edge runs through the middle stretch
    expect(nameAlong(eastward, 1.5, letters(4), flat, jump)).not.toBeNull();
    expect(nameAlong(eastward, 1.5, letters(12), flat, jump)).toBeNull();
  });

  it('does not letter a line that winds too much to read along', () => {
    // A hairpin: out and straight back.
    const hairpin: [number, number][] = [[0, 0], [10, 0], [0, 0.2]];
    expect(nameAlong(hairpin, 1, letters(12), flat)).toBeNull();
    // A right angle in the middle of the name.
    const corner: [number, number][] = [[0, 0], [10, 0], [10, -10]];
    expect(nameAlong(corner, 1, letters(8), flat)).toBeNull();
  });

  it('keeps the way an upright name read, so it does not flip as the view turns', () => {
    const north: [number, number][] = [[0, 0], [0.2, 10], [0.4, 20]];
    const lean = nameAlong(north, 1, letters(6), flat)!;
    expect(lean.reversed).toBe(false);
    // The same line leaning the other way a little: left to itself it reads the other way.
    const other: [number, number][] = [[0.4, 0], [0.2, 10], [0, 20]];
    expect(nameAlong(other, 1, letters(6), flat)!.reversed).toBe(true);
    expect(nameAlong(other, 1, letters(6), flat, undefined, { was: false })!.reversed).toBe(false);
    // A line that plainly runs to the left is turned whatever it was.
    const west: [number, number][] = [[20, 0], [10, 1], [0, 2]];
    expect(nameAlong(west, 1, letters(6), flat, undefined, { was: false })!.reversed).toBe(true);
  });

  it('gives the box around the name, and smaller boxes that follow it', () => {
    const laid = nameAlong(eastward, 2, letters(6), flat, undefined, { height: 14 })!;
    expect(laid.box).toEqual({ x: 68, y: -7, w: 64, h: 14 });
    expect(laid.parts).toHaveLength(2);
    expect(laid.parts[0]).toEqual({ x: 68, y: -7, w: 34, h: 14 });
    // A slanted name: its parts cover far less than its whole box.
    const slant: [number, number][] = [[0, 0], [20, 20]];
    const up = nameAlong(slant, 0.5, letters(12), flat, undefined, { height: 14 })!;
    const area = (b: { w: number; h: number }) => b.w * b.h;
    expect(up.parts.reduce((sum, p) => sum + area(p), 0)).toBeLessThan(area(up.box) / 2);
  });
});
