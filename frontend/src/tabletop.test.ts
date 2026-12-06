import { describe, expect, it } from 'vitest';
import { base64, crc32, fileSlug, foundryScene, packReadme, regionGrid, sceneSide, townGrid, universalVTT, zipStore } from './tabletop';

describe('the grid of a scene', () => {
  it('gives a region squares as wide as its hexes, on a picture that fits', () => {
    const g = regionGrid(600, 10);
    expect(g).toEqual({ cells: 60, pixels: 51, distance: 10, units: 'km' });
    expect(sceneSide(g)).toBe(3060);
    // A hex size that does not divide the region: whole squares, each a little off the hex.
    const odd = regionGrid(500, 30);
    expect(odd.cells).toBe(17);
    expect(odd.distance).toBeCloseTo(29.41, 2);
    expect(sceneSide(odd)).toBeLessThanOrEqual(3072);
    expect(sceneSide(regionGrid(2400, 5, 2048))).toBe(480 * 16);
  });

  it('cuts a town plan into at most 60 squares of a round number of metres', () => {
    expect(townGrid(1200)).toEqual({ cells: 60, pixels: 50, distance: 20, units: 'm', cover: 1 });
    expect(townGrid(300)).toEqual({ cells: 60, pixels: 50, distance: 5, units: 'm', cover: 1 });
    // A plan that is not a whole number of squares across is trimmed to one, by less than a square.
    const odd = townGrid(4897);
    expect(odd).toMatchObject({ cells: 48, distance: 100 });
    expect(odd.cover).toBeCloseTo(4800 / 4897, 6);
    for (const m of [150, 640, 2600, 3100, 9000, 29000]) {
      const g = townGrid(m);
      expect(g.cells).toBeGreaterThan(20);
      expect(g.cells).toBeLessThanOrEqual(60);
      expect(g.cells * g.distance).toBeLessThanOrEqual(m);
      expect(g.cells * g.distance).toBeGreaterThan(m - g.distance);
      expect(g.cover).toBeCloseTo((g.cells * g.distance) / m, 6);
      expect(sceneSide(g)).toBeLessThanOrEqual(3000);
    }
  });
});

describe('a scene written down', () => {
  const g = regionGrid(600, 10);

  it('is a Foundry scene with squares no smaller than Foundry takes', () => {
    const s = foundryScene('Benos', 'region.png', g) as { width: number; height: number; grid: Record<string, unknown>; background: { src: string }; name: string };
    expect(s.name).toBe('Benos');
    expect(s.background.src).toBe('region.png');
    expect(s.grid).toMatchObject({ type: 1, size: 51, distance: 10, units: 'km' });
    expect(s.width).toBe(3060);
    const small = foundryScene('x', 'x.png', { cells: 200, pixels: 20, distance: 3, units: 'km' }) as { width: number; grid: { size: number } };
    expect(small.grid.size).toBe(50);
    expect(small.width).toBe(10000);
  });

  it('is a Universal VTT file that holds its picture and the size of it in squares', () => {
    const s = universalVTT('AAAA', g) as { format: number; image: string; resolution: { map_size: { x: number; y: number }; pixels_per_grid: number } };
    expect(s.format).toBe(0.3);
    expect(s.image).toBe('AAAA');
    expect(s.resolution.map_size).toEqual({ x: 60, y: 60 });
    expect(s.resolution.pixels_per_grid * s.resolution.map_size.x).toBe(sceneSide(g));
  });

  it('writes bytes as base64, however many', () => {
    expect(base64(new Uint8Array([72, 105]))).toBe('SGk=');
    const big = new Uint8Array(100_000).fill(255);
    expect(base64(big)).toHaveLength(Math.ceil(100_000 / 3) * 4);
  });

  it('names files after places', () => {
    expect(fileSlug('Ákova & Sons')).toBe('akova-sons');
    expect(fileSlug('  ')).toBe('place');
    expect(fileSlug('∆', 'town')).toBe('town');
  });

  it('says what is in the pack', () => {
    const text = packReadme({ title: 'Benos', sizeKm: 600, region: g, tables: true, towns: [{ name: 'Velm', file: 'velm', grid: townGrid(1200) }] });
    for (const want of ['Tabletop pack: Benos', '10 km across', '60 squares a side', 'hex-tables.md', 'velm  Velm: a square is 20 m', 'Import Data', '.dd2vtt']) expect(text).toContain(want);
    expect(packReadme({ title: 'x', sizeKm: 1, region: g, tables: false, towns: [] })).not.toContain('towns/');
  });
});

describe('the ZIP', () => {
  it('knows the CRC-32 of the usual test', () => {
    expect(crc32(new TextEncoder().encode('123456789'))).toBe(0xcbf43926);
    expect(crc32(new Uint8Array(0))).toBe(0);
  });

  it('stores files so that a reader finds each by the directory at its end', () => {
    const png = new Uint8Array([0x89, 0x50, 0x4e, 0x47, 1, 2, 3]);
    const zip = zipStore(
      [
        { name: 'README.txt', data: 'héllo' },
        { name: 'towns/velm.png', data: png },
      ],
      new Date(2026, 11, 6, 12, 30, 10),
    );
    const view = new DataView(zip.buffer);
    const end = zip.length - 22;
    expect(view.getUint32(end, true)).toBe(0x06054b50);
    expect(view.getUint16(end + 10, true)).toBe(2);
    let at = view.getUint32(end + 16, true);
    expect(at + view.getUint32(end + 12, true)).toBe(end);
    const dec = new TextDecoder();
    const read: Record<string, Uint8Array> = {};
    for (let n = 0; n < 2; n++) {
      expect(view.getUint32(at, true)).toBe(0x02014b50);
      expect(view.getUint16(at + 10, true)).toBe(0); // stored
      const size = view.getUint32(at + 24, true);
      const nameLength = view.getUint16(at + 28, true);
      const local = view.getUint32(at + 42, true);
      const name = dec.decode(zip.subarray(at + 46, at + 46 + nameLength));
      expect(view.getUint32(local, true)).toBe(0x04034b50);
      const start = local + 30 + view.getUint16(local + 26, true) + view.getUint16(local + 28, true);
      read[name] = zip.subarray(start, start + size);
      expect(crc32(read[name])).toBe(view.getUint32(at + 16, true));
      // 6 December 2026, 12:30:10
      expect(view.getUint16(at + 14, true)).toBe(((2026 - 1980) << 9) | (12 << 5) | 6);
      expect(view.getUint16(at + 12, true)).toBe((12 << 11) | (30 << 5) | 5);
      at += 46 + nameLength;
    }
    expect(at).toBe(end);
    expect(dec.decode(read['README.txt'])).toBe('héllo');
    expect([...read['towns/velm.png']]).toEqual([...png]);
  });

  it('is a ZIP even with nothing in it', () => {
    expect(zipStore([])).toHaveLength(22);
  });
});
