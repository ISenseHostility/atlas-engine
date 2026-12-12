// Atlas print: the options of a printed page, the part of the world on
// screen, and turning the server's SVG page into a PNG at a given dpi.

export type AtlasStyle = 'parchment' | 'ink' | 'hex' | 'diplomacy' | 'languages' | 'swing';

/** The looks that colour the land by something the world knows of it, not by its terrain. */
export const THEMATIC_STYLES: readonly AtlasStyle[] = ['diplomacy', 'languages', 'swing'];

/** Whether a look is drawn from the chronicle or the climate rather than the terrain. */
export const isThematic = (style: AtlasStyle): boolean => THEMATIC_STYLES.includes(style);
export type Paper = 'a4' | 'a3' | 'a2' | 'a1' | 'a0' | 'letter' | 'tabloid' | 'poster';
export type Orientation = 'auto' | 'landscape' | 'portrait';
/** svg, or the dpi of a PNG. */
export type AtlasFormat = 'svg' | 150 | 300;

/** West, south, east, north in degrees. West past east crosses the antimeridian. */
export type BBox = [number, number, number, number];

/** The sheets a page is laid out on, landscape, in mm, as the server knows them. */
export const PAPERS: Record<Paper, { label: string; mm: [number, number] }> = {
  a4: { label: 'A4', mm: [297, 210] },
  a3: { label: 'A3', mm: [420, 297] },
  a2: { label: 'A2', mm: [594, 420] },
  a1: { label: 'A1', mm: [841, 594] },
  a0: { label: 'A0', mm: [1189, 841] },
  letter: { label: 'Letter', mm: [279.4, 215.9] },
  tabloid: { label: 'Tabloid', mm: [431.8, 279.4] },
  poster: { label: 'Poster, 24 × 36 in', mm: [914.4, 609.6] },
};

export interface AtlasOptions {
  style: AtlasStyle;
  paper: Paper;
  orient: Orientation;
  /** null for the whole world. */
  bbox: BBox | null;
  /** Hex columns across the map (hex style only), 8 to 200. */
  hexes: number;
  /** '' for the seed. */
  title: string;
  /** Each country's flag over its name. */
  flags?: boolean;
  /** The names of countries and towns in the scripts of their peoples, and the flags lettered so. */
  script?: boolean;
  /**
   * The world of another time: the number of an era of the history, the
   * oldest being 0, or 'all' for a page of every era and one of today, in a
   * ZIP. null or missing for today. The thematic looks are of today only.
   */
  era?: number | 'all' | null;
}

/** The era a page is asked in, as the server is told: none for today and for the looks that have no past. */
export function atlasEra(o: AtlasOptions): number | 'all' | null {
  if (o.era == null || isThematic(o.style)) return null;
  return o.era === 'all' ? 'all' : Number.isInteger(o.era) && o.era >= 0 ? o.era : null;
}

export const HEXES_MIN = 8;
export const HEXES_MAX = 200;

const round2 = (v: number) => Math.round(v * 100) / 100;

/** The address of an atlas page for a world's stage key. */
export function atlasURL(key: string, o: AtlasOptions): string {
  const q = new URLSearchParams({ key, style: o.style, paper: o.paper, orient: o.orient });
  if (o.bbox) q.set('bbox', o.bbox.map(round2).join(','));
  if (o.style === 'hex') q.set('hexes', String(Math.round(Math.min(HEXES_MAX, Math.max(HEXES_MIN, o.hexes)))));
  const title = o.title.trim();
  if (title) q.set('title', title);
  if (o.flags) q.set('flags', '1');
  if (o.script) q.set('script', '1');
  const era = atlasEra(o);
  if (era !== null) q.set('era', String(era));
  return `/api/export/atlas?${q}`;
}

/** A hex key comes as a table for a spreadsheet or as JSON for a tool. */
/** The key as a table or as data, or as md the booklet of each hex's encounters and rumours. */
export type HexKeyFormat = 'csv' | 'json' | 'md';

/**
 * The address of the key to a hex atlas page: a row for every hex the page
 * numbers, with its terrain, river, road, town and sights. It takes the
 * page's options, since the paper and the area decide where the hexes fall.
 */
export function hexKeyURL(key: string, o: AtlasOptions, format: HexKeyFormat): string {
  const q = new URLSearchParams({ key, format, paper: o.paper, orient: o.orient });
  if (o.bbox) q.set('bbox', o.bbox.map(round2).join(','));
  q.set('hexes', String(Math.round(Math.min(HEXES_MAX, Math.max(HEXES_MIN, o.hexes)))));
  return `/api/export/hexkey?${q}`;
}

/** The file a page saves as, like the server names it. */
export function atlasFileName(seed: string, o: AtlasOptions, format: AtlasFormat): string {
  const stem = seed.replace(/[^a-zA-Z0-9_-]+/g, '-').replace(/^-+|-+$/g, '').slice(0, 40) || 'world';
  const era = atlasEra(o);
  if (era === 'all') return `${stem}-${o.style}-${o.paper}-eras.zip`;
  return `${stem}-${o.style}-${o.paper}${era === null ? '' : `-era${era}`}${format === 'svg' ? '.svg' : `-${format}dpi.png`}`;
}

const DEG = 180 / Math.PI;

/**
 * The part of the world in view: lon/lat at a grid of points over the
 * canvas, the latitudes' range and the shortest stretch of longitude that
 * holds them all. pick takes canvas pixels and answers radians, or null off
 * the planet. null when the view shows (nearly) the whole world, or too little
 * of the planet to tell.
 */
export function visibleBounds(pick: (x: number, y: number) => [number, number] | null, width: number, height: number, steps = 24): BBox | null {
  const lons: number[] = [];
  let south = 90;
  let north = -90;
  for (let i = 0; i <= steps; i++) {
    for (let j = 0; j <= steps; j++) {
      const at = pick((i / steps) * width, (j / steps) * height);
      if (!at) continue;
      const lon = at[0] * DEG;
      const lat = at[1] * DEG;
      lons.push(((((lon + 180) % 360) + 360) % 360) - 180);
      south = Math.min(south, lat);
      north = Math.max(north, lat);
    }
  }
  if (lons.length < 4) return null;
  // The widest gap between neighbouring longitudes, going round, is what is out of view.
  lons.sort((a, b) => a - b);
  let gap = lons[0] + 360 - lons[lons.length - 1];
  let east = lons[lons.length - 1];
  let west = lons[0];
  for (let k = 1; k < lons.length; k++) {
    const d = lons[k] - lons[k - 1];
    if (d > gap) {
      gap = d;
      east = lons[k - 1];
      west = lons[k];
    }
  }
  let span = (east - west + 360) % 360;
  // Between two samples a little more may show: one step of the grid on every side.
  const padLon = Math.max(span / steps, 0.25);
  const padLat = Math.max((north - south) / steps, 0.25);
  if (gap < 45) {
    // Longitudes all round, as when a pole is in view.
    west = -180;
    span = 360;
  } else {
    west -= padLon;
    span = Math.min(360, span + 2 * padLon);
  }
  south = Math.max(-90, south - padLat);
  north = Math.min(90, north + padLat);
  if (span >= 359.5 && north - south >= 170) return null;
  // At least 2° each way, as the server asks.
  if (span < 2) {
    west -= (2 - span) / 2;
    span = 2;
  }
  if (north - south < 2) {
    const mid = (north + south) / 2;
    south = Math.max(-90, mid - 1);
    north = Math.min(90, south + 2);
    south = north - 2;
  }
  const norm = (lon: number) => ((((lon + 180) % 360) + 360) % 360) - 180;
  const w = span >= 360 ? -180 : norm(west);
  const e = span >= 360 ? 180 : norm(west + span);
  return [round2(w), round2(south), round2(e === -180 ? 180 : e), round2(north)];
}

/** Describes an area: "40°E to 120°E, 10°S to 60°N". */
export function describeBounds(b: BBox): string {
  const lon = (v: number) => (Math.abs(v) < 0.005 ? '0°' : Math.abs(Math.abs(v) - 180) < 0.005 ? '180°' : `${Math.round(Math.abs(v))}°${v < 0 ? 'W' : 'E'}`);
  const lat = (v: number) => (Math.abs(v) < 0.005 ? '0°' : `${Math.round(Math.abs(v))}°${v < 0 ? 'S' : 'N'}`);
  return `${lon(b[0])} to ${lon(b[2])}, ${lat(b[1])} to ${lat(b[3])}`;
}

/** The page size an SVG from the server declares, in mm. */
export function pageSizeMm(svg: string): [number, number] | null {
  const m = /<svg[^>]*\swidth="([0-9.]+)mm"\s+height="([0-9.]+)mm"/.exec(svg);
  return m ? [Number(m[1]), Number(m[2])] : null;
}

/** Pixels a page of so many mm comes to at a dpi. */
export function pixelSize(mm: [number, number], dpi: number): [number, number] {
  return [Math.round((mm[0] / 25.4) * dpi), Math.round((mm[1] / 25.4) * dpi)];
}

/** The largest canvas this app asks a browser for: Chrome's limit on area. */
export const MAX_CANVAS_PIXELS = 268_000_000;
export const MAX_CANVAS_SIDE = 32_767;

/**
 * Draws an SVG page onto a canvas at its paper size and the dpi, and answers
 * the PNG. The SVG is given its size in pixels first, so the browser draws it
 * sharp at that size rather than scaling up a small picture.
 */
export async function rasterize(svg: string, dpi: number): Promise<Blob> {
  const mm = pageSizeMm(svg);
  if (!mm) throw new Error('the page has no paper size');
  const [w, h] = pixelSize(mm, dpi);
  if (w * h > MAX_CANVAS_PIXELS || w > MAX_CANVAS_SIDE || h > MAX_CANVAS_SIDE) {
    throw new Error(`${w} × ${h} pixels is more than a browser can draw. Pick 150 dpi or SVG`);
  }
  const sized = svg.replace(/(<svg[^>]*\s)width="[0-9.]+mm"\s+height="[0-9.]+mm"/, `$1width="${w}" height="${h}"`);
  const url = URL.createObjectURL(new Blob([sized], { type: 'image/svg+xml' }));
  try {
    const img = new Image();
    img.src = url;
    await img.decode();
    const canvas = document.createElement('canvas');
    canvas.width = w;
    canvas.height = h;
    const ctx = canvas.getContext('2d');
    if (!ctx) throw new Error(`this browser cannot make a canvas of ${w} × ${h} pixels. Pick 150 dpi or SVG`);
    ctx.drawImage(img, 0, 0, w, h);
    const blob = await new Promise<Blob | null>((resolve) => canvas.toBlob(resolve, 'image/png'));
    canvas.width = canvas.height = 0; // give the memory back now
    if (!blob) throw new Error(`this browser could not write a picture of ${w} × ${h} pixels. Pick 150 dpi or SVG`);
    return blob;
  } finally {
    URL.revokeObjectURL(url);
  }
}
