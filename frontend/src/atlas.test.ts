import { describe, expect, it } from 'vitest';
import { atlasFileName, atlasURL, describeBounds, hexKeyURL, isThematic, pageSizeMm, pixelSize, visibleBounds, type AtlasOptions } from './atlas';

const RAD = Math.PI / 180;

/** A flat view of lon west…west+span, lat south…north on a 800 × 400 canvas. */
const flat = (west: number, span: number, south: number, north: number) => (x: number, y: number): [number, number] => {
  const lon = west + (x / 800) * span;
  const lat = north - (y / 400) * (north - south);
  return [((((lon + 180) % 360) + 360) % 360 - 180) * RAD, lat * RAD];
};

describe('visibleBounds', () => {
  it('reads a window of the map, with a little to spare', () => {
    const b = visibleBounds(flat(100, 40, -10, 30), 800, 400)!;
    expect(b[0]).toBeLessThanOrEqual(100);
    expect(b[0]).toBeGreaterThan(97);
    expect(b[2]).toBeGreaterThanOrEqual(140);
    expect(b[2]).toBeLessThan(143);
    expect(b[1]).toBeLessThanOrEqual(-10);
    expect(b[3]).toBeGreaterThanOrEqual(30);
  });

  it('keeps a window across the antimeridian in one piece', () => {
    const b = visibleBounds(flat(160, 40, 0, 20), 800, 400)!;
    expect(b[0]).toBeGreaterThan(150);
    expect(b[0]).toBeLessThanOrEqual(160);
    expect(b[2]).toBeLessThan(-150);
    expect(b[2]).toBeGreaterThanOrEqual(-160);
  });

  it('answers null for the whole world and for nothing in view', () => {
    expect(visibleBounds(flat(-180, 360, -90, 90), 800, 400)).toBeNull();
    expect(visibleBounds(flat(30, 360, -90, 90), 800, 400)).toBeNull();
    expect(visibleBounds(() => null, 800, 400)).toBeNull();
  });

  it('takes every longitude when a pole is in view', () => {
    // Looking down on the north pole: longitude goes round the middle.
    const pole = (x: number, y: number): [number, number] | null => {
      const dx = x / 400 - 1;
      const dy = y / 400 - 1;
      const r = Math.hypot(dx, dy);
      if (r > 1) return null;
      return [Math.atan2(dx, dy), (90 - 50 * r) * RAD];
    };
    const b = visibleBounds(pole, 800, 800)!;
    expect(b[0]).toBe(-180);
    expect(b[2]).toBe(180);
    expect(b[3]).toBe(90);
    expect(b[1]).toBeGreaterThan(36);
    expect(b[1]).toBeLessThan(41);
  });

  it('never answers less than 2° either way', () => {
    const b = visibleBounds(flat(10, 0.5, 5, 5.4), 800, 400)!;
    expect((b[2] - b[0] + 360) % 360).toBeGreaterThanOrEqual(2);
    expect(b[3] - b[1]).toBeGreaterThanOrEqual(2);
  });
});

describe('atlas options', () => {
  const o: AtlasOptions = { style: 'hex', paper: 'a2', orient: 'auto', bbox: [170.123, -40, -150, 10.555], hexes: 500, title: '  Isles & Seas ' };

  it('asks the server for the page', () => {
    const url = new URL(atlasURL('k1', o), 'http://x');
    expect(url.pathname).toBe('/api/export/atlas');
    expect(url.searchParams.get('key')).toBe('k1');
    expect(url.searchParams.get('style')).toBe('hex');
    expect(url.searchParams.get('bbox')).toBe('170.12,-40,-150,10.56');
    expect(url.searchParams.get('hexes')).toBe('200');
    expect(url.searchParams.get('title')).toBe('Isles & Seas');
    const plain = new URL(atlasURL('k1', { ...o, style: 'ink', bbox: null, title: '' }), 'http://x');
    expect(plain.searchParams.has('bbox')).toBe(false);
    expect(plain.searchParams.has('hexes')).toBe(false);
    expect(plain.searchParams.has('title')).toBe(false);
  });

  it('asks for the thematic pages by their style', () => {
    const swing = new URL(atlasURL('k1', { ...o, style: 'swing' }), 'http://x');
    expect(swing.searchParams.get('style')).toBe('swing');
    expect(swing.searchParams.has('hexes')).toBe(false);
    expect((['parchment', 'ink', 'hex', 'diplomacy', 'languages', 'swing'] as const).filter(isThematic)).toEqual(['diplomacy', 'languages', 'swing']);
    expect(atlasFileName('vesper', { ...o, style: 'languages' }, 'svg')).toBe('vesper-languages-a2.svg');
  });

  it('asks for a page of the past by its era, in the looks that have a past', () => {
    const era = new URL(atlasURL('k1', { ...o, style: 'parchment', era: 3 }), 'http://x');
    expect(era.searchParams.get('era')).toBe('3');
    expect(new URL(atlasURL('k1', { ...o, era: 'all' }), 'http://x').searchParams.get('era')).toBe('all');
    expect(new URL(atlasURL('k1', { ...o, era: 0 }), 'http://x').searchParams.get('era')).toBe('0');
    // Today, and the thematic looks, which are of today only.
    for (const today of [{ ...o }, { ...o, era: null }, { ...o, era: -1 }, { ...o, era: 2.5 }, { ...o, style: 'diplomacy' as const, era: 3 }]) {
      expect(new URL(atlasURL('k1', today), 'http://x').searchParams.has('era')).toBe(false);
    }
    expect(atlasFileName('vesper', { ...o, era: 3 }, 'svg')).toBe('vesper-hex-a2-era3.svg');
    expect(atlasFileName('vesper', { ...o, era: 3 }, 150)).toBe('vesper-hex-a2-era3-150dpi.png');
    expect(atlasFileName('vesper', { ...o, era: 'all' }, 'svg')).toBe('vesper-hex-a2-eras.zip');
    expect(atlasFileName('vesper', { ...o, style: 'swing', era: 3 }, 'svg')).toBe('vesper-swing-a2.svg');
  });

  it('asks for the key to the same hexes as the page', () => {
    const page = new URL(atlasURL('k1', o), 'http://x');
    const key = new URL(hexKeyURL('k1', o, 'json'), 'http://x');
    expect(key.pathname).toBe('/api/export/hexkey');
    expect(key.searchParams.get('format')).toBe('json');
    for (const name of ['key', 'paper', 'orient', 'bbox', 'hexes']) expect(key.searchParams.get(name)).toBe(page.searchParams.get(name));
    expect(key.searchParams.has('title')).toBe(false);
    // The key is the hex map's, whatever style the dialog stands on.
    expect(new URL(hexKeyURL('k1', { ...o, style: 'ink', bbox: null }, 'csv'), 'http://x').searchParams.get('hexes')).toBe('200');
  });

  it('names the file after the seed, the style and the paper', () => {
    expect(atlasFileName('vesper <1>', o, 'svg')).toBe('vesper-1-hex-a2.svg');
    expect(atlasFileName('', o, 300)).toBe('world-hex-a2-300dpi.png');
  });

  it('reads the paper size and works out the pixels', () => {
    expect(pageSizeMm('<svg xmlns="x" width="594mm" height="420mm" viewBox="0 0 594 420">')).toEqual([594, 420]);
    expect(pageSizeMm('<svg width="10" height="10">')).toBeNull();
    expect(pixelSize([297, 210], 300)).toEqual([3508, 2480]);
  });

  it('describes an area in words', () => {
    expect(describeBounds([170, -40, -150, 10])).toBe('170°E to 150°W, 40°S to 10°N');
    expect(describeBounds([-180, 0, 180, 90])).toBe('180° to 180°, 0° to 90°N');
  });
});
