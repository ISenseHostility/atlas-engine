import { describe, expect, it } from 'vitest';
import {
  describeDetail,
  dropRegion,
  hexKmFor,
  keepRegion,
  latLonText,
  openRegionText,
  parseOpenRegion,
  parseSavedRegions,
  SAVED_REGION_LIMIT,
  savedIndex,
  savedRegionText,
  serialiseSavedRegions,
  maxRegionKm,
  probeLines,
  ruinLine,
  ruinsByRank,
  regionFound,
  RegionCamera,
  regionBiomes,
  regionFrame,
  regionOutline,
  regionSizes,
  riverWidth,
  scaleBar,
  worldCellKm,
} from './region';

const RAD = Math.PI / 180;
/** Great-circle distance between two lon/lat points in degrees, km. */
const km = (a: [number, number], b: [number, number], r = 6371) => {
  const [l1, p1] = [a[0] * RAD, a[1] * RAD];
  const [l2, p2] = [b[0] * RAD, b[1] * RAD];
  const s = Math.sin((p2 - p1) / 2) ** 2 + Math.cos(p1) * Math.cos(p2) * Math.sin((l2 - l1) / 2) ** 2;
  return 2 * r * Math.asin(Math.sqrt(s));
};

describe('the region frame', () => {
  it('puts the middle of the raster on the centre, x east and y south', () => {
    const at = regionFrame(30, 40, 600, 6371, 768);
    const [lon, lat] = at(384, 384);
    expect(lon).toBeCloseTo(30, 9);
    expect(lat).toBeCloseTo(40, 9);
    expect(at(700, 384)[0]).toBeGreaterThan(30);
    expect(at(384, 700)[1]).toBeLessThan(40);
  });

  it('spans the size asked for, edge to edge through the middle', () => {
    const at = regionFrame(-120, -10, 1200, 6371);
    expect(km(at(0, 0.5), at(1, 0.5))).toBeCloseTo(1200, 0);
    expect(km(at(0.5, 0), at(0.5, 1))).toBeCloseTo(1200, 0);
  });

  it('is outlined by a closed loop that stays whole across the antimeridian', () => {
    const loop = regionOutline(179.5, 0, 800, 6371, 8);
    expect(loop).toHaveLength(33);
    expect(loop[32][1]).toBeCloseTo(loop[0][1], 9);
    for (let i = 1; i < loop.length; i++) expect(Math.abs(loop[i][0] - loop[i - 1][0])).toBeLessThan(5);
    // The loop goes all the way round: it ends where it began, give or take a whole turn.
    expect(Math.abs(loop[32][0] - loop[0][0]) % 360).toBeCloseTo(0, 6);
  });

  it('works at a pole', () => {
    const at = regionFrame(0, 90, 1000, 6371);
    expect(at(0.5, 0.5)[1]).toBeCloseTo(90, 6);
    expect(km(at(0, 0.5), at(1, 0.5))).toBeCloseTo(1000, 0);
  });
});

describe('region sizes', () => {
  it('allows at most half the radius, and 3,000 km', () => {
    expect(maxRegionKm(6371)).toBe(3000);
    expect(maxRegionKm(3000)).toBe(1500);
    expect(maxRegionKm(100)).toBe(100);
    expect(regionSizes(6371)).toEqual([150, 300, 600, 1200, 2400]);
    expect(regionSizes(2000)).toEqual([150, 300, 600]);
    expect(regionSizes(150)).toEqual([100]);
  });

  it('knows how far apart a world’s cells lie', () => {
    expect(worldCellKm(8, 6371)).toBeGreaterThan(29);
    expect(worldCellKm(8, 6371)).toBeLessThan(31);
    expect(worldCellKm(7, 6371)).toBeCloseTo(2 * worldCellKm(8, 6371), 0);
  });

  it('says what a detail means', () => {
    expect(describeDetail(600, 768, 30)).toBe('About 781 m a pixel: 38 times finer than the world\'s grid.');
    expect(describeDetail(2400, 512, 30)).toBe('About 4.7 km a pixel: 6.4 times finer than the world\'s grid.');
  });
});

describe('the scale bar', () => {
  it('is a round length near the width asked for', () => {
    const bar = scaleBar(1, 110);
    expect(bar.km).toBe(100);
    expect(bar.px).toBe(100);
    expect(bar.text).toBe('100 km');
    const fine = scaleBar(0.004, 110);
    expect(fine.km).toBeCloseTo(0.2, 9);
    expect(fine.text).toBe('200 m');
    expect(fine.px).toBeCloseTo(50, 6);
  });
});

describe('rivers', () => {
  it('widen with their water, within bounds', () => {
    expect(riverWidth(1)).toBeLessThan(riverWidth(100));
    expect(riverWidth(0)).toBeGreaterThanOrEqual(0.6);
    expect(riverWidth(1e9, 100)).toBeLessThanOrEqual(7);
  });
});

describe('the readout', () => {
  const base = { lon: -12.345, lat: 45.6, height: 812, tempMean: 9.4, tempWarm: 18.2, tempCold: -1.5, precip: 1240, biome: 'Temperate forest' };

  it('reads land, its climate, its people and where it is', () => {
    const lines = probeLines({ ...base, discharge: 34.2, country: 'Monora', culture: 'Tarin', density: 12.4 });
    expect(lines[0]).toBe('812 m · Temperate forest');
    expect(lines[1]).toBe('9.4 °C a year (−1.5 °C to 18.2 °C) · 1,240 mm of rain');
    expect(lines[2]).toBe('A river of 34 m³/s');
    expect(lines[3]).toBe('Monora · Tarin lands · 12 people per km²');
    expect(lines[4]).toBe(latLonText(-12.345, 45.6));
    expect(lines[4]).toBe('45.60° N, 12.35° W');
  });

  it('reads the sea and lakes by their depth', () => {
    expect(probeLines({ ...base, height: -230, water: 'sea', depth: 230 })[0]).toBe('Sea · 230 m deep');
    expect(probeLines({ ...base, height: 400, water: 'lake', depth: 35 })[0]).toBe('Lake · 35 m deep · its bed 400 m');
  });

  it('mentions an ice sheet', () => {
    expect(probeLines({ ...base, ice: 900 })).toContain('Ice sheet · 900 m thick');
  });
});

describe('the biome key', () => {
  it('lists what the region holds, most first', () => {
    const table = [
      { id: 1, name: 'Desert', color: '#e0c080' },
      { id: 2, name: 'Forest', color: '#208020' },
      { id: 3, name: 'Tundra', color: '#a0a0a0' },
    ];
    const key = regionBiomes(table, { '1': 12.5, '2': 80, '3': 0.2 });
    expect(key.map((b) => b.name)).toEqual(['Forest', 'Desert']);
    expect(key[0].pct).toBe(80);
  });
});

describe('the region camera', () => {
  it('fits the raster and keeps the point under the pointer when zooming', () => {
    const cam = new RegionCamera(512, 1000, 800);
    expect(cam.scale).toBeCloseTo((800 / 512) * 0.96, 9);
    expect(cam.toScreen(256, 256)).toEqual([500, 400]);
    const before = cam.toRaster(700, 300);
    cam.zoomAt(2.5, 700, 300);
    const after = cam.toRaster(700, 300);
    expect(after[0]).toBeCloseTo(before[0], 9);
    expect(after[1]).toBeCloseTo(before[1], 9);
  });

  it('pans, and keeps the middle of the view on the raster', () => {
    const cam = new RegionCamera(512, 1000, 800);
    const s = cam.scale;
    cam.pan(-100, 0);
    expect(cam.cx).toBeCloseTo(256 + 100 / s, 9);
    cam.pan(-1e6, 1e6);
    expect(cam.cx).toBe(512);
    expect(cam.cy).toBe(0);
  });

  it('keeps fitting the raster as the view is resized, until it is zoomed', () => {
    const cam = new RegionCamera(512, 1000, 800);
    cam.resize(600, 600);
    expect(cam.scale).toBeCloseTo((600 / 512) * 0.96, 9);
    cam.zoomAt(2, 300, 300);
    const zoomed = cam.scale;
    cam.resize(900, 900);
    expect(cam.scale).toBe(zoomed);
  });
});

describe('regions kept with the recipe', () => {
  it('writes the open region as the server keeps it, and reads it back', () => {
    expect(openRegionText({ lon: 12.50049, lat: -3.25, sizeKm: 600, size: 768 })).toBe('12.5,-3.25,600,768');
    expect(openRegionText({ lon: 190, lat: 95, sizeKm: 600.4, size: 300 })).toBe('-170,90,600,768');
    expect(openRegionText(null)).toBe('');
    expect(parseOpenRegion('12.5,-3.25,600,768')).toEqual({ lon: 12.5, lat: -3.25, sizeKm: 600, size: 768 });
    for (const bad of ['', '1,2,600', 'a,b,c,d', '1,2,0,768', '1,,600,768', undefined, 7]) expect(parseOpenRegion(bad)).toBeNull();
  });
  it('keeps named squares, each once', () => {
    const a = { lon: 12.5, lat: -3.25, sizeKm: 600, size: 768 };
    let list = keepRegion([], a, '  The   delta ');
    list = keepRegion(list, { lon: 1, lat: 2, sizeKm: 300, size: 512 }, '');
    expect(list).toEqual([{ name: 'The delta', ...a }, { lon: 1, lat: 2, sizeKm: 300, size: 512 }]);
    expect(serialiseSavedRegions(list)).toBe('[{"name":"The delta","lon":12.5,"lat":-3.25,"sizeKm":600,"size":768},{"lon":1,"lat":2,"sizeKm":300,"size":512}]');
    expect(parseSavedRegions(serialiseSavedRegions(list))).toEqual(list);
    // The same square again takes the new name and stays where it was.
    expect(keepRegion(list, a, 'River mouths')).toEqual([{ name: 'River mouths', ...a }, list[1]]);
    expect(savedIndex(list, a)).toBe(0);
    expect(savedIndex(list, { ...a, sizeKm: 1200 })).toBe(-1);
    expect(dropRegion(list, 0)).toEqual([list[1]]);
    expect(serialiseSavedRegions([])).toBe('');
    expect(savedRegionText(list[0])).toBe('The delta · 600 km');
  });
  it('reads only what is a region, up to its limit', () => {
    for (const bad of ['', '{', 'null', '[]', '"x"', '[1,null]', 7]) expect(parseSavedRegions(bad)).toEqual([]);
    expect(parseSavedRegions('[{"lon":"x","lat":2,"sizeKm":300},{"lon":1,"lat":2,"sizeKm":300},{"lon":1,"lat":2,"sizeKm":300,"size":768}]')).toEqual([{ lon: 1, lat: 2, sizeKm: 300, size: 768 }]);
    let list: ReturnType<typeof parseSavedRegions> = [];
    for (let i = 0; i < SAVED_REGION_LIMIT + 4; i++) list = keepRegion(list, { lon: i, lat: 0, sizeKm: 600, size: 512 }, `n${i}`);
    expect(list).toHaveLength(SAVED_REGION_LIMIT);
  });
  it('picks a round hex for the hex page', () => {
    expect(hexKmFor(800)).toBe(25);
    expect(hexKmFor(100)).toBe(5);
    expect(hexKmFor(3000)).toBe(100);
    expect(hexKmFor(600)).toBe(20);
  });
  it('ranks the ruins and says what each was', () => {
    const ruins = [
      { name: 'a', kind: 'seat', yearsAgo: 900 },
      { name: 'b', kind: 'town', yearsAgo: 350, people: 4200 },
      { name: 'c', kind: 'mine', yearsAgo: 0, people: 800 },
      { name: 'd', kind: 'disaster', yearsAgo: 1200 },
    ];
    expect(ruinsByRank(ruins).map((r) => r.name)).toEqual(['b', 'c', 'a', 'd']);
    expect(ruinLine(ruins[1])).toBe('Lost town · 4,200 people · left 350 years ago');
    expect(ruinLine(ruins[2])).toBe('Mining town · 800 people · left within living memory');
    expect(ruinLine(ruins[0])).toBe('Fallen court · left 900 years ago');
    expect(ruinLine({ kind: 'other', yearsAgo: 50 })).toBe('Ruin · left 50 years ago');
  });
});

describe('the names of a region', () => {
  it('lists its towns, villages, sights, ruins and names, each with its place on the raster', () => {
    const found = regionFound({
      towns: [{ name: 'Velm', x: 100, y: 120, country: 'Sarnia', capital: true, port: true, population: 52000 }],
      villages: [{ name: 'Wel Tarin', x: 310, y: 44, country: 'Sarnia', population: 640 }],
      sights: [{ name: 'Thunder Falls', x: 12, y: 300, kind: 'waterfall', note: 'falls 80 m', fine: true }],
      ruins: [{ name: 'Old Thi', x: 200, y: 210, kind: 'town', note: '', yearsAgo: 350, people: 4200 }],
      labels: [
        { name: 'Velm', x: 100, y: 110, kind: 'town' },
        { name: 'Grey Hills', x: 400, y: 400, kind: 'range' },
      ],
    });
    expect(found.map((f) => `${f.name}: ${f.detail}`)).toEqual([
      'Velm: Capital of Sarnia · port · 52,000 people',
      'Wel Tarin: Village in Sarnia · 640 people',
      'Thunder Falls: Waterfall · falls 80 m · found on this raster',
      'Old Thi: Lost town · 4,200 people · left 350 years ago',
      'Grey Hills: Range',
    ]);
    expect(found[1].region).toEqual([310, 44]);
    // An older server sends neither villages nor ruins.
    expect(regionFound({ towns: [], sights: [], labels: [] })).toEqual([]);
  });
});
