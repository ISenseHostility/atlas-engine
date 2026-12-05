import { hexToRGB } from '../shading';

export const STAGE_TEXT: Record<string, string> = {
  supercontinent: 'Shaping the supercontinent',
  plates: 'Rifting it into plates',
  drift: 'Drifting the plates',
  surface: 'Adding surface detail',
  sealevel: 'Setting the sea level',
  climate1: 'Working out a first climate',
  erosion: 'Eroding the land',
  climate: 'Working out the final climate',
  hydrology: 'Tracing rivers and lakes',
  biomes: 'Classifying biomes',
  habitability: 'Scoring habitability',
  resources: 'Finding resources',
  nature: 'Mapping hazards and ecosystems',
  trade1: 'Working out the trade of open borders',
  trade: 'Working out the trade as the diplomacy lets it run',
  countries: 'Drawing countries',
  history: 'Writing the history',
  faiths: 'Spreading the faiths',
  chronicle: 'Writing the chronicle',
};

export const ELEVATION = { min: -12000, max: 12000 };

export type RGBA = [number, number, number, number];
export const opaque = (hex: string): RGBA => [...hexToRGB(hex), 255];
export const CATEGORY: Record<string, { title: string; items: { id: number; name: string; color: string }[] }> = {
  crust: {
    title: 'Crust type',
    items: [
      { id: 0, name: 'Oceanic', color: '#2f5f96' },
      { id: 1, name: 'Continental', color: '#cba46c' },
    ],
  },
  boundary: {
    title: 'Plate boundaries',
    items: [
      { id: 1, name: 'Convergent', color: '#e2573f' },
      { id: 2, name: 'Divergent', color: '#4fb3d9' },
      { id: 3, name: 'Transform', color: '#e8c84a' },
    ],
  },
  orogeny: {
    title: 'Mountain building',
    items: [
      { id: 1, name: 'Andean margin', color: '#e08a3c' },
      { id: 2, name: 'Continental collision', color: '#c8507a' },
      { id: 3, name: 'Island arc', color: '#3fb6a8' },
      { id: 4, name: 'Rift', color: '#e6cf5a' },
      { id: 5, name: 'Hotspot', color: '#b46ad6' },
    ],
  },
};

/** The four habitability factors, by their id in the "limit" layer and their key in the stage's stats. */
export const LIMITS = [
  { id: 1, key: 'temperature', name: 'Temperature', color: '#e2573f' },
  { id: 2, key: 'water', name: 'Water', color: '#5cc0e6' },
  { id: 3, key: 'terrain', name: 'Terrain', color: '#7d4cc2' },
  { id: 4, key: 'food', name: 'Food', color: '#e8c84a' },
];
/** Land the habitability settings leave out, such as ice sheets. */
export const UNSCORED = { id: 5, name: 'Not scored (ice)', color: '#70757d' };

/** Degrees to radians. */
export const RAD = Math.PI / 180;
