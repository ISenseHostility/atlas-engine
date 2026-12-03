import type { ParamValues } from '../state';

/**
 * What a pipeline stage is doing right now. "changed" means its own settings
 * differ from the world on screen; "torun" means something above it changed.
 */
export type Status = 'ready' | 'changed' | 'torun' | 'running' | 'failed';

export const STATUS_TEXT: Record<Status, string> = {
  ready: 'Cached',
  changed: 'Changed',
  torun: 'To run',
  running: 'Running',
  failed: 'Failed',
};

export interface ViewState {
  view: 'globe' | 'map';
  projection: 'equirect' | 'mollweide' | 'robinson';
  layer: string;
  season: 'annual' | 'A' | 'B';
  /** The month picked on the scrubber, 0 to 11, or null for none. Picking one also sets the season to its half-year. */
  month: number | null;
  exaggeration: number;
  hillshade: number;
  sunlight: number;
  graticule: boolean;
  rivers: boolean;
  /** Draw country borders and capitals on top of the layer. */
  borders: boolean;
  /** Draw the roads between towns on top of the layer. */
  roads: boolean;
  /** Draw the sea lanes between ports on top of the layer. */
  lanes: boolean;
  /** Write the names of seas, ranges, rivers and other geography on the planet. */
  names: boolean;
  /** Pin the notable natural places: summits, volcanoes, trenches, falls and the like. */
  sights: boolean;
  /** Pin the deposits: the named mines, coalfields and saltworks. */
  deposits: boolean;
  /** A dark night side with a sharp edge to the day, and the lights of the towns on it. */
  night: boolean;
  /** Draw moving air on top of the layer. */
  flow: boolean;
  /** Draw the ocean currents on top of the layer. */
  currents: boolean;
  flowStyle: 'particles' | 'arrows';
  textureSize: number;
}

/** value → label, in menu order. */
export const LAYERS: [string, string][] = [
  ['terrain', 'Terrain'],
  ['biomes', 'Biomes'],
  ['habitability', 'Habitability'],
  ['limit', 'Limiting factor'],
  ['countries', 'Countries'],
  ['culture', 'Cultures'],
  ['population', 'Population'],
  ['resources', 'Resources'],
  ['temperature', 'Temperature'],
  ['precipitation', 'Precipitation'],
  ['koppen', 'Climate zones'],
  ['ice', 'Ice sheets'],
  ['wind', 'Wind'],
  ['currents', 'Ocean currents'],
  ['plate', 'Plates'],
  ['crust', 'Crust type'],
  ['boundary', 'Plate boundaries'],
  ['orogeny', 'Mountain building'],
  ['age', 'Ocean floor age'],
];

export interface Group {
  id: string;
  title: string;
  /** Server stages this step covers; its status is the worst of theirs. */
  stages: string[];
  about: string;
}

/**
 * The steps a person sees. Some cover two server stages. At start-up the list
 * is cut down to the steps the server runs: see groupsFor().
 */
export const GROUPS: Group[] = [
  { id: 'supercontinent', title: 'Supercontinent', stages: ['supercontinent'], about: 'Lays one great landmass of old continental cores on an ocean world.' },
  { id: 'plates', title: 'Plates', stages: ['plates'], about: 'Splits the supercontinent along rifts and sets how each plate moves.' },
  { id: 'drift', title: 'Drift', stages: ['drift'], about: 'Moves the plates through time, raising mountains where they meet and opening oceans where they part.' },
  { id: 'surface', title: 'Surface and sea level', stages: ['surface', 'sealevel'], about: 'Adds fine terrain detail, then floods the world until the chosen share of land is left.' },
  { id: 'climate', title: 'Climate', stages: ['climate1', 'climate'], about: 'Works out temperature, winds, currents and rainfall for each season.' },
  { id: 'erosion', title: 'Erosion', stages: ['erosion'], about: 'Lets rain and rivers wear the mountains down and carve valleys.' },
  { id: 'hydrology', title: 'Rivers and lakes', stages: ['hydrology'], about: 'Traces where the water runs and where it pools.' },
  { id: 'biomes', title: 'Biomes', stages: ['biomes'], about: 'Sorts every place into a biome from its temperature and rainfall, using a rules table.' },
  {
    id: 'habitability',
    title: 'Habitability',
    stages: ['habitability'],
    about: 'Scores how well people could settle and feed themselves on each piece of land, from its climate, water, terrain and biome.',
  },
  {
    id: 'resources',
    title: 'Resources',
    stages: ['resources'],
    about: 'Finds what the land holds: ores in the mountain belts and old shields, coal under wet lowlands, salt in closed basins and on dry coasts, good soil on floodplains and by volcanoes.',
  },
  {
    id: 'countries',
    title: 'Countries',
    stages: ['countries'],
    about:
      'Divides the land into countries: each grows from the best land around its capital until it meets a neighbour, a mountain range, a great river or the sea. Peoples with their own languages spread first, and a country keeps to its own. Then the stage counts the people, lays roads between the towns, names the seas, ranges and rivers, and pins the sights.',
  },
  {
    id: 'history',
    title: 'History',
    stages: ['history'],
    about:
      'Writes how the countries of today came to be: the first states rise in the cradles of the cultures, spread over the land, conquer each other, break apart and gather into empires that fall again, until the map is the one of today. The timeline replays it.',
  },
];

export const groupOf = (stage: string): Group | undefined => GROUPS.find((g) => g.stages.includes(stage));

/** The steps a server with these stages runs: an older one has no resources stage, and so no such step. */
export const groupsFor = (stages: string[], all: Group[] = GROUPS): Group[] => all.filter((g) => g.stages.some((s) => stages.includes(s)));

/** The layers a server with these stages can fill: the Resources layer needs the resources stage. */
export const layersFor = (stages: string[]): [string, string][] => LAYERS.filter(([id]) => id !== 'resources' || stages.includes('resources'));

const n = (v: string | number | undefined, digits = 0): string => (typeof v === 'number' ? v.toFixed(digits) : '–');
/** Like n(), without a trailing ".0". */
const trim = (v: string | number | undefined, digits: number): string => n(v, digits).replace(/\.0+$/, '');

/** One line under a step's name: its most telling settings. */
export function summarize(id: string, p: ParamValues, customBiomes: boolean): string {
  switch (id) {
    case 'supercontinent':
      return `${trim(p.landPct, 1)}% land${Number(p.holdSeaLevel) ? ' at the start' : ''} · ${n(p.cratonCount)} cratons`;
    case 'plates':
      return `${n(p.continentalPlates)} + ${n(p.oceanicPlates)} plates · ${trim(p.speedMin, 1)}–${trim(p.speedMax, 1)} cm/yr`;
    case 'drift':
      return `${n(p.driftSteps)} steps · ${trim(Number(p.driftSteps) * Number(p.myrPerStep), 1)} Myr`;
    case 'surface':
      return Number(p.holdSeaLevel) ? `Level ${n(p.surfaceLevel)} · sea level held from the start` : `Level ${n(p.surfaceLevel)} · sea level for ${trim(p.landPct, 1)}% land`;
    case 'climate':
      return `${trim(p.axialTilt, 1)}° tilt · star ${n(p.starStrength, 2)}×`;
    case 'erosion':
      return `${n(p.erosionIterations)} passes · talus ${trim(p.talusAngle, 1)}°`;
    case 'hydrology':
      return `Rivers from ${n(p.riverThreshold)} m³/s`;
    case 'biomes':
      return customBiomes ? 'Your rules table' : 'Built-in rules table';
    case 'habitability':
      return `Coast +${n(Number(p.coastBonus) * 100)}% · plate hazard −${n(Number(p.hazardPenalty) * 100)}%`;
    case 'resources':
      return `Abundance ${trim(p.resourceAbundance, 1)}×`;
    case 'countries':
      return `${n(p.countryCount)} countries · ${n(p.worldPopulation)} million people`;
    case 'history':
      return Number(p.historyCenturies) > 0 ? `${n(p.historyCenturies)} centuries · turmoil ${n(p.historyTurmoil, 2)}` : 'No history';
    default:
      return '';
  }
}
