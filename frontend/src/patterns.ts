// Patterns laid over a category layer, so its classes can be told apart by
// shape as well as by colour: trees on forest, tufts on grassland, dots on
// desert, waves on wetland, snowflakes on ice. A layer whose classes have no
// meaning to draw (cultures, plates) cycles through plain hatchings.
//
// The glyphs are SVG path data in a 32 × 32 tile. The shader reads them from
// an atlas drawn once on a canvas; the key draws the same paths as SVG.

export interface Glyph {
  name: string;
  /** Path data in a 32 × 32 tile. */
  d: string;
  /** Filled rather than stroked. */
  fill?: boolean;
  /** Stroke width in tile units. */
  width?: number;
}

export const GLYPHS: Glyph[] = [
  { name: 'dots', d: 'M8 8m-2.2 0a2.2 2.2 0 1 0 4.4 0a2.2 2.2 0 1 0 -4.4 0M24 24m-2.2 0a2.2 2.2 0 1 0 4.4 0a2.2 2.2 0 1 0 -4.4 0', fill: true },
  { name: 'grass', d: 'M8 23l-2-6M10 23v-8M12 23l2-6M20 13l-2-6M22 13v-8M24 13l2-6' },
  { name: 'tree', d: 'M16 6a6 6 0 1 1 -0.01 0M16 18v8' },
  { name: 'pine', d: 'M16 5l6 9h-3.5l4.5 8h-14l4.5-8h-3.5zM15 22h2v4h-2z', fill: true },
  { name: 'palm', d: 'M16 27V14M16 14c-3-4-8-4-10-1M16 14c3-4 8-4 10-1M16 14c-1-5 0-8 1-9M16 14c-5-1-8 2-8 5M16 14c5-1 8 2 8 5' },
  { name: 'snow', d: 'M16 8v16M9.1 12l13.8 8M9.1 20l13.8-8' },
  { name: 'waves', d: 'M5 12q2.75-3 5.5 0t5.5 0 5.5 0 5.5 0M5 21q2.75-3 5.5 0t5.5 0 5.5 0 5.5 0' },
  { name: 'hatch', d: 'M-4 12L12 -4M-4 28L28 -4M4 36L36 4M20 36L36 20', width: 1.8 },
  { name: 'crosshatch', d: 'M-4 20L20 -4M12 36L36 12M-4 12L20 36M12 -4L36 20', width: 1.6 },
  { name: 'mountain', d: 'M5 24l8-13 5 7 3-4 6 10' },
  { name: 'tundra', d: 'M9 6v5M6.5 8.5h5M23 21v5M20.5 23.5h5' },
  { name: 'shrub', d: 'M10 18m-3 0a3 3 0 1 0 6 0a3 3 0 1 0 -6 0M16.5 14.5m-3.5 0a3.5 3.5 0 1 0 7 0a3.5 3.5 0 1 0 -7 0M23 18m-3 0a3 3 0 1 0 6 0a3 3 0 1 0 -6 0' },
  { name: 'savanna', d: 'M16 26v-10M8 15q8-6 16 0zM6 27l-1-3M8 27v-4M26 27l1-3' },
  { name: 'vlines', d: 'M8 -2v36M24 -2v36', width: 1.8 },
  { name: 'hlines', d: 'M-2 8h36M-2 24h36', width: 1.8 },
  { name: 'rings', d: 'M16 10a6 6 0 1 1 -0.01 0' },
];

export const GLYPH = Object.fromEntries(GLYPHS.map((g, i) => [g.name, i])) as Record<string, number>;

/** The hatchings a layer without meaningful classes cycles through. */
const PLAIN = ['hatch', 'vlines', 'crosshatch', 'hlines', 'rings', 'dots'].map((n) => GLYPH[n]);

/** A glyph for each id, cycling through the plain hatchings; -1 for none. */
export const cyclePattern = (id: number): number => (id <= 0 ? -1 : PLAIN[(id - 1) % PLAIN.length]);

/** The glyph for a biome, read from its name, so a custom table keeps working. -1 for none (water). */
export function biomePattern(name: string): number {
  const n = name.toLowerCase();
  if (/ocean|shelf|lake/.test(n)) return -1;
  if (/ice|snow|glacier/.test(n)) return GLYPH.snow;
  if (/wetland|swamp|marsh|bog|mangrove|fen/.test(n)) return GLYPH.waves;
  if (/alpine|mountain/.test(n)) return GLYPH.mountain;
  if (/tundra/.test(n)) return GLYPH.tundra;
  if (/desert|dune|sand/.test(n)) return GLYPH.dots;
  if (/savanna/.test(n)) return GLYPH.savanna;
  if (/tropical|jungle/.test(n)) return GLYPH.palm;
  if (/boreal|taiga|conifer|pine|temperate rainforest/.test(n)) return GLYPH.pine;
  if (/forest|wood/.test(n)) return GLYPH.tree;
  if (/shrub|mediterranean|scrub|chaparral/.test(n)) return GLYPH.shrub;
  if (/grass|steppe|prairie|meadow/.test(n)) return GLYPH.grass;
  return GLYPH.hatch;
}

/** The glyph for a Köppen class, by its group and the letters after it. */
export function koppenPattern(code: string): number {
  if (code === 'Af' || code === 'Am') return GLYPH.palm;
  if (code === 'Aw' || code === 'As') return GLYPH.savanna;
  if (code.startsWith('BW')) return GLYPH.dots;
  if (code.startsWith('BS')) return GLYPH.grass;
  if (code.startsWith('Cs')) return GLYPH.shrub;
  if (code.startsWith('C')) return GLYPH.tree;
  if (code.startsWith('D')) return GLYPH.pine;
  if (code === 'ET') return GLYPH.tundra;
  if (code === 'EF') return GLYPH.snow;
  return GLYPH.hatch;
}

/** The glyphs of the limiting factor and of the resources, by key. */
export const LIMIT_PATTERNS: Record<string, number> = { temperature: GLYPH.snow, water: GLYPH.waves, terrain: GLYPH.mountain, food: GLYPH.grass };
export const RESOURCE_PATTERNS: Record<string, number> = { ore: GLYPH.crosshatch, coal: GLYPH.hatch, salt: GLYPH.dots, soil: GLYPH.grass };

/** A glyph as an SVG document, in a colour, for the key. */
export function glyphSVG(index: number, colour: string, size = 16): string {
  const g = GLYPHS[index];
  if (!g) return '';
  const paint = g.fill ? `fill="${colour}"` : `fill="none" stroke="${colour}" stroke-width="${g.width ?? 2}" stroke-linecap="round" stroke-linejoin="round"`;
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 32 32" width="${size}" height="${size}"><path d="${g.d}" ${paint}/></svg>`;
}

/** The same glyph as a CSS url(), to lay over a swatch. */
export const glyphCSS = (index: number, colour: string): string => `url("data:image/svg+xml,${encodeURIComponent(glyphSVG(index, colour))}")`;

/** Ink that reads on a colour: dark on light ground, light on dark. */
export function inkFor(hex: string): string {
  const n = parseInt(hex.replace('#', ''), 16);
  const lum = (0.299 * ((n >> 16) & 255) + 0.587 * ((n >> 8) & 255) + 0.114 * (n & 255)) / 255;
  return lum > 0.5 ? '#141414' : '#f2f2f2';
}

/** Tiles in the atlas, each way, and their size in pixels. */
export const ATLAS_TILES = 4;
export const ATLAS_TILE_PX = 64;

/** Draws every glyph, white on clear, into one canvas: ATLAS_TILES × ATLAS_TILES tiles, the first glyph top left. */
export function drawAtlas(canvas: HTMLCanvasElement): void {
  const px = ATLAS_TILE_PX;
  canvas.width = canvas.height = px * ATLAS_TILES;
  const ctx = canvas.getContext('2d')!;
  ctx.clearRect(0, 0, canvas.width, canvas.height);
  GLYPHS.forEach((g, i) => {
    ctx.save();
    ctx.translate((i % ATLAS_TILES) * px, Math.floor(i / ATLAS_TILES) * px);
    ctx.beginPath();
    ctx.rect(0, 0, px, px);
    ctx.clip();
    ctx.scale(px / 32, px / 32);
    const path = new Path2D(g.d);
    ctx.fillStyle = ctx.strokeStyle = '#ffffff';
    ctx.lineWidth = g.width ?? 2;
    ctx.lineCap = 'round';
    ctx.lineJoin = 'round';
    if (g.fill) ctx.fill(path);
    else ctx.stroke(path);
    ctx.restore();
  });
}
