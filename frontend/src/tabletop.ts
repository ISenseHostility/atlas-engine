// The tabletop pack: a region as scenes for a virtual tabletop. A scene is
// a picture and the size of a square of its grid; this file works those out
// and writes them down in the two forms the tabletops read, and packs the
// lot into a ZIP. It draws nothing and asks the server nothing.

/** A picture laid out on a grid of squares: so many squares, each so many pixels and so far across. */
export interface SceneGrid {
  /** Squares along a side of the picture. */
  cells: number;
  /** Pixels to a square in the picture. */
  pixels: number;
  /** How far a square is across, and in what: "km" or "m". */
  distance: number;
  units: string;
  /** The part of the drawing's side the picture shows, where it is trimmed to whole squares; 1 when left out. */
  cover?: number;
}

/** The side of a scene's picture in pixels: a whole number of squares. */
export const sceneSide = (g: SceneGrid): number => g.cells * g.pixels;

/**
 * The grid of a region's scene: squares as wide as the hexes of its hex map,
 * so a day's travel counts the same on both, on a picture of at most `most`
 * pixels a side: large enough to read, and light enough for a tabletop to load.
 */
export function regionGrid(sizeKm: number, hexKm: number, most = 3072): SceneGrid {
  const cells = Math.max(4, Math.round(sizeKm / hexKm));
  return { cells, pixels: Math.max(16, Math.floor(most / cells)), distance: Math.round((sizeKm / cells) * 100) / 100, units: 'km' };
}

/** The squares a town's plan may be cut into, m: the smallest that keeps the plan to 60 squares a side. */
const TOWN_SQUARES = [5, 10, 20, 25, 50, 100, 200, 250, 500];

/**
 * The grid of a town plan's scene, on a picture of at most `most` pixels a
 * side. A square is a round number of metres, so the picture is the middle
 * of the plan, trimmed to whole squares: less than a square is lost, and
 * that from the fields around the town.
 */
export function townGrid(sizeM: number, most = 3000): SceneGrid {
  const square = TOWN_SQUARES.find((m) => sizeM / m <= 60) ?? TOWN_SQUARES[TOWN_SQUARES.length - 1];
  const cells = Math.max(1, Math.min(60, Math.floor(sizeM / square + 1e-9)));
  return { cells, pixels: Math.max(16, Math.floor(most / cells)), distance: square, units: 'm', cover: Math.min(1, (cells * square) / sizeM) };
}

/**
 * A scene as Foundry Virtual Tabletop imports it (version 10 and later):
 * right-click a scene, Import Data. The picture is named, not held: it is
 * uploaded beside the scene, and `image` is the path it then has. Foundry
 * wants squares of 50 pixels or more, so a scene of smaller ones is laid out
 * larger than its picture, which Foundry stretches to fit.
 */
export function foundryScene(name: string, image: string, g: SceneGrid): Record<string, unknown> {
  const size = Math.max(50, g.pixels);
  return {
    name,
    width: g.cells * size,
    height: g.cells * size,
    padding: 0,
    backgroundColor: '#1b1b1b',
    background: { src: image },
    grid: { type: 1, size, distance: g.distance, units: g.units, color: '#000000', alpha: 0.2 },
    tokenVision: false,
    fogExploration: false,
    globalLight: true,
    navigation: true,
  };
}

/**
 * A scene as a Universal VTT file (.dd2vtt), which carries its picture: the
 * form Fantasy Grounds reads, and Foundry, Roll20 and others with an
 * importer. pngBase64 is the picture, sceneSide(g) pixels a side.
 */
export function universalVTT(pngBase64: string, g: SceneGrid): Record<string, unknown> {
  return {
    format: 0.3,
    resolution: { map_origin: { x: 0, y: 0 }, map_size: { x: g.cells, y: g.cells }, pixels_per_grid: g.pixels },
    line_of_sight: [],
    objects_line_of_sight: [],
    portals: [],
    environment: { baked_lighting: true, ambient_light: 'ffffffff' },
    lights: [],
    image: pngBase64,
  };
}

/** Bytes as base64, a piece at a time so a large picture does not overflow the stack. */
export function base64(bytes: Uint8Array): string {
  let text = '';
  for (let i = 0; i < bytes.length; i += 0x8000) text += String.fromCharCode(...bytes.subarray(i, i + 0x8000));
  return btoa(text);
}

/** A name as part of a file's name: its letters and digits, the rest dashes. */
export function fileSlug(name: string, fallback = 'place'): string {
  const s = name
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '')
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-|-$/g, '')
    .slice(0, 40);
  return s || fallback;
}

/** What the pack says of itself: what each file is, and how it gets into a tabletop. */
export function packReadme(o: { title: string; sizeKm: number; region: SceneGrid; towns: { name: string; file: string; grid: SceneGrid; contents?: boolean }[]; tables: boolean }): string {
  const lines = [
    `Tabletop pack: ${o.title}`,
    '',
    `A region ${o.sizeKm} km across, for a virtual tabletop. Made with Atlas Engine.`,
    '',
    'region.png            The map. One square of the grid is ' + `${o.region.distance} ${o.region.units} across; the picture is ${o.region.cells} squares a side, ${o.region.pixels} pixels to a square.`,
    'region.dd2vtt         The same as a Universal VTT scene, with the picture inside it and the grid set.',
    'region.foundry.json   The same as a Foundry VTT scene, without the picture.',
    'hex-map.svg           The region as a numbered hex map, to print or to show the players.',
  ];
  if (o.tables) {
    lines.push('hexkey.csv            A row for every numbered hex: its ground, river, road, settlement, ruin, hazards.', 'hex-tables.md         A d6 of encounters and the rumours of every hex, by the numbers on the hex map.');
  }
  if (o.towns.length > 0) {
    lines.push('', 'towns/                The street plan of each town as a scene of its own:');
    for (const t of o.towns) lines.push(`  ${t.file}  ${t.name}: a square is ${t.grid.distance} ${t.grid.units}, ${t.grid.cells} squares a side`);
    lines.push('  Each comes as .png, .dd2vtt and .foundry.json like the region, and as .svg, the drawing itself.');
    if (o.towns.some((t) => t.contents)) lines.push("  The .md beside a plan lists the town's inns, shops and temples by the numbers on the plan, and a few people worth knowing.");
  }
  lines.push(
    '',
    'Foundry VTT (10 or later)',
    '  1. Upload the .png to your world, for example to worlds/<your world>/scenes/.',
    '  2. Make a new scene, right-click it in the sidebar and choose Import Data; pick the .foundry.json.',
    '  3. Open the scene\'s settings and point its background at the picture you uploaded.',
    '  The grid, its scale and the size of the scene are set already. With the module',
    '  "Universal Battlemap Importer" the .dd2vtt does all three steps in one.',
    '',
    'Fantasy Grounds Unity, and others that read Universal VTT',
    '  Import the .dd2vtt: it holds the picture and the grid.',
    '',
    'Roll20, Owlbear Rodeo and any other tabletop',
    `  Upload the .png and set the grid by hand: ${o.region.cells} squares across the region's picture, ${o.region.distance} ${o.region.units} to a square.`,
    '',
  );
  return lines.join('\r\n');
}

// ---- ZIP ---------------------------------------------------------------------

let crcTable: Uint32Array | null = null;

/** The CRC-32 of some bytes, as a ZIP keeps it. */
export function crc32(data: Uint8Array): number {
  if (!crcTable) {
    crcTable = new Uint32Array(256);
    for (let n = 0; n < 256; n++) {
      let c = n;
      for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
      crcTable[n] = c >>> 0;
    }
  }
  let c = 0xffffffff;
  for (let i = 0; i < data.length; i++) c = crcTable[(c ^ data[i]) & 0xff] ^ (c >>> 8);
  return (c ^ 0xffffffff) >>> 0;
}

/** A file for a ZIP: its path with forward slashes, and its bytes or text. */
export interface PackFile {
  name: string;
  data: Uint8Array | string;
}

/**
 * A ZIP of the files, stored as they are: the pictures are packed already
 * and the rest is small. when is the date the files carry.
 */
export function zipStore(files: PackFile[], when = new Date()): Uint8Array {
  const enc = new TextEncoder();
  const time = (when.getHours() << 11) | (when.getMinutes() << 5) | (when.getSeconds() >> 1);
  const date = ((Math.max(1980, when.getFullYear()) - 1980) << 9) | ((when.getMonth() + 1) << 5) | when.getDate();
  const entries = files.map((f) => ({ name: enc.encode(f.name), data: typeof f.data === 'string' ? enc.encode(f.data) : f.data }));
  let size = 22;
  for (const e of entries) size += 30 + 46 + 2 * e.name.length + e.data.length;
  const out = new Uint8Array(size);
  const view = new DataView(out.buffer);
  const directory: { at: number; crc: number; e: (typeof entries)[number] }[] = [];
  let at = 0;
  for (const e of entries) {
    const crc = crc32(e.data);
    directory.push({ at, crc, e });
    view.setUint32(at, 0x04034b50, true);
    view.setUint16(at + 4, 20, true);
    view.setUint16(at + 6, 0x0800, true); // names are UTF-8
    view.setUint16(at + 10, time, true);
    view.setUint16(at + 12, date, true);
    view.setUint32(at + 14, crc, true);
    view.setUint32(at + 18, e.data.length, true);
    view.setUint32(at + 22, e.data.length, true);
    view.setUint16(at + 26, e.name.length, true);
    out.set(e.name, at + 30);
    out.set(e.data, at + 30 + e.name.length);
    at += 30 + e.name.length + e.data.length;
  }
  const start = at;
  for (const d of directory) {
    view.setUint32(at, 0x02014b50, true);
    view.setUint16(at + 4, 20, true);
    view.setUint16(at + 6, 20, true);
    view.setUint16(at + 8, 0x0800, true);
    view.setUint16(at + 12, time, true);
    view.setUint16(at + 14, date, true);
    view.setUint32(at + 16, d.crc, true);
    view.setUint32(at + 20, d.e.data.length, true);
    view.setUint32(at + 24, d.e.data.length, true);
    view.setUint16(at + 28, d.e.name.length, true);
    view.setUint32(at + 42, d.at, true);
    out.set(d.e.name, at + 46);
    at += 46 + d.e.name.length;
  }
  view.setUint32(at, 0x06054b50, true);
  view.setUint16(at + 8, entries.length, true);
  view.setUint16(at + 10, entries.length, true);
  view.setUint32(at + 12, at - start, true);
  view.setUint32(at + 16, start, true);
  return out;
}
