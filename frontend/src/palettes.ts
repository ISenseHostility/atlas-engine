// The colour-blind safe palette. Categories are recoloured along the two
// axes that every common colour vision deficiency keeps apart, blue against
// orange-yellow, and by lightness; the Okabe–Ito colours anchor the small
// sets. The two ramps that run through red and green (precipitation, and
// the temperature's middle) get ramps that change in lightness throughout.

export type PaletteName = 'standard' | 'cvd';

/** Okabe and Ito's eight colours. */
export const OKABE_ITO = {
  black: '#000000',
  orange: '#E69F00',
  sky: '#56B4E9',
  green: '#009E73',
  yellow: '#F0E442',
  blue: '#0072B2',
  vermillion: '#D55E00',
  purple: '#CC79A7',
};

/** The colour stops of the ramps the shader draws, low to high, as the key shows them. */
export const RAMPS: Record<'temperature' | 'precipitation', Record<PaletteName, string[]>> = {
  temperature: {
    standard: ['#451f85', '#3d78d1', '#ccebe0', '#f7d45c', '#b8211a'],
    cvd: ['#2a186c', '#2f6db5', '#f2f0eb', '#e6a03c', '#8c2d04'],
  },
  precipitation: {
    standard: ['#debd85', '#dbd68f', '#73b873', '#217a99', '#331f80'],
    cvd: ['#fff3c4', '#c7e3b4', '#41b6c4', '#2c7fb8', '#1c2766'],
  },
};

/** Colours of the limiting factor, by key. */
export const CVD_LIMITS: Record<string, string> = { temperature: OKABE_ITO.vermillion, water: OKABE_ITO.sky, terrain: OKABE_ITO.purple, food: OKABE_ITO.yellow };
/** Colours of the resources, by key. */
export const CVD_RESOURCES: Record<string, string> = { ore: OKABE_ITO.orange, coal: '#2a2a2a', salt: '#f4f4f4', soil: OKABE_ITO.blue };
/** Colours of the plate layers, by layer and id. */
export const CVD_CATEGORY: Record<string, Record<number, string>> = {
  crust: { 0: OKABE_ITO.blue, 1: OKABE_ITO.orange },
  boundary: { 1: OKABE_ITO.vermillion, 2: OKABE_ITO.sky, 3: OKABE_ITO.yellow },
  orogeny: { 1: OKABE_ITO.orange, 2: OKABE_ITO.vermillion, 3: OKABE_ITO.sky, 4: OKABE_ITO.yellow, 5: OKABE_ITO.purple },
};

/** A biome's colour in the safe palette, read from its name: dry ground on the yellow-orange side, wooded ground in bluish greens, cold ground grey. */
export function cvdBiome(name: string, standard: string): string {
  const n = name.toLowerCase();
  if (/ocean|shelf|lake/.test(n)) return standard;
  if (/ice sheet|glacier/.test(n)) return '#ffffff';
  if (/perennial sea ice/.test(n)) return '#e8eef2';
  if (/sea ice/.test(n)) return '#d4dde3';
  if (/alpine/.test(n)) return '#8a8a8a';
  if (/tundra/.test(n)) return '#c4c4c4';
  if (/hot desert/.test(n)) return '#f7e38a';
  if (/desert/.test(n)) return '#e4d8b4';
  if (/steppe/.test(n)) return '#f0c060';
  if (/savanna/.test(n)) return '#e69f00';
  if (/mediterranean|shrub/.test(n)) return '#b2702a';
  if (/grass/.test(n)) return '#f6d39a';
  if (/wetland|swamp|marsh|mangrove/.test(n)) return '#9cc8e4';
  // Wooded ground in bluish greens, apart from the sea's blues by hue and from the dry side by both.
  if (/tropical rainforest/.test(n)) return '#00463a';
  if (/tropical/.test(n)) return '#009e73';
  if (/boreal/.test(n)) return '#2d5d62';
  if (/temperate rainforest/.test(n)) return '#11705c';
  if (/forest/.test(n)) return '#5fbf9f';
  return standard;
}

/** A Köppen class's colour in the safe palette: A blue, B orange to yellow, C sky, D purple, E grey; the later letters set the lightness. */
export function cvdKoppen(code: string, standard: string): string {
  const base: Record<string, [number, number, number]> = {
    A: [0, 70, 160],
    B: [230, 159, 0],
    C: [86, 180, 233],
    D: [150, 80, 150],
    E: [150, 150, 150],
  };
  const rgb = base[code[0]];
  if (!rgb) return standard;
  // How far toward white: by the second and third letters.
  const second = 'fmwsWShk'.indexOf(code[1] ?? '');
  const third = 'habcd'.indexOf(code[2] ?? '');
  let t = 0.1 + 0.12 * Math.max(0, second) + 0.1 * Math.max(0, third);
  if (code === 'EF') t = 0.85;
  if (code === 'ET') t = 0.45;
  t = Math.min(0.8, t);
  const mix = (c: number) => Math.round(c + (255 - c) * t);
  return `#${rgb.map((c) => mix(c).toString(16).padStart(2, '0')).join('')}`;
}
