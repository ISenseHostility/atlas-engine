import { skySummary } from '../calendar';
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
  /** Draw the trade network: who sells what to whom, by land and by sea. */
  trade: boolean;
  /** Write the names of seas, ranges, rivers and other geography on the planet. */
  names: boolean;
  /** Pin the notable natural places: summits, volcanoes, trenches, falls and the like. */
  sights: boolean;
  /** Pin the deposits: the named mines, coalfields and saltworks. */
  deposits: boolean;
  /** A dark night side with a sharp edge to the day, and the lights of the towns on it. */
  night: boolean;
  /** The hour at longitude 0 as a part of the day, 0 at midnight and 0.5 at noon; null lets the star follow the view. Read only with the night side on. */
  clock: number | null;
  /** Whether the clock is running. */
  clockPlaying: boolean;
  /** The day the clock is on, counted from 0: it moves the moons through their phases and the tides with them. */
  clockDay: number;
  /** Clouds from the rainfall, drifting with the wind, with their shadows. */
  clouds: boolean;
  /** Draw moving air on top of the layer. */
  flow: boolean;
  /** Draw the ocean currents on top of the layer. */
  currents: boolean;
  flowStyle: 'particles' | 'arrows';
  textureSize: number;
  /** The colours: the usual ones, or a palette safe for colour-blind eyes. */
  palette: 'standard' | 'cvd';
  /** Lay glyphs (trees, tufts, dots, waves…) over category layers, so classes differ in shape as well as colour. */
  patterns: boolean;
}

/** value → label, in menu order. */
export const LAYERS: [string, string][] = [
  ['terrain', 'Terrain'],
  ['biomes', 'Biomes'],
  ['realms', 'Beasts and plants'],
  ['habitability', 'Habitability'],
  ['limit', 'Limiting factor'],
  ['countries', 'Countries'],
  ['culture', 'Cultures'],
  ['languages', 'Languages and dialects'],
  ['religion', 'Religion'],
  ['diplomacy', 'Diplomacy'],
  ['population', 'Population'],
  ['resources', 'Resources'],
  ['wealth', 'Wealth'],
  ['hazards', 'Natural hazards'],
  ['ecosystems', 'Reefs, kelp and permafrost'],
  ['tides', 'Tides'],
  ['weather', 'Weather of the day'],
  ['temperature', 'Temperature'],
  ['swing', 'Daily swing'],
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
    id: 'nature',
    title: 'Hazards and ecosystems',
    stages: ['nature'],
    about:
      'Finds the dangers of each place, volcanoes behind the trenches, earthquakes along the plate edges, cyclones off warm tropical seas, floods on the plains of great rivers, and the living shores: coral reefs, kelp forests, mangroves, and the permafrost of the cold lands. The moons raise the tides: a near moon with a short month pulls hard, and wide shelves and narrowing bays pile the water up, leaving tidal flats. The Tides layer shows them, with the calendar the moons give.',
  },
  {
    id: 'trade',
    title: 'Trade',
    stages: ['trade1', 'trade'],
    about:
      'Works out what the countries sell each other: grain, timber, fish, ore, coal and salt go from where the land yields more than its people need to where it yields less, the more between near partners, and over the sea more cheaply than over land. From that it reckons who is well off: the Wealth layer shows it, and rings the market towns the most goods pass through. The Trade switch draws the routes. It runs twice: first with every border open, which the history and the diplomacy read; then, last of all, as that diplomacy lets it run. Rivals trade little with each other, goods go round a rival’s land, and a quarrel over land closes the road between two capitals.',
  },
  {
    id: 'history',
    title: 'History',
    stages: ['history'],
    about:
      'Plays out how the countries of today came to be, forward from the first states: they rise in the cradles of the cultures, spread over the land, conquer each other, break apart and gather into empires that fall again. Only the ending is fixed: each piece of land has its era to pass to the country that holds it today, and until then anyone may hold it, so countries rise late out of older states, hold land that is another’s now, and states of the past push into what is wilderness today. The land has its say: rich states conquer more, neighbours go to war over ore, coal and salt, trading towns found colonies over the sea that later go their own way, mining towns stand until the seams give out, and an eruption, a plague or a famine can weaken a state enough to fall or lose land. Every state has its rulers, and every era its own towns. The timeline replays it.',
  },
  {
    id: 'faiths',
    title: 'Faiths',
    stages: ['faiths'],
    about:
      'Tells how religions rose and spread through the history: the first faiths are preached in the seats of the first great states, others begin when a ruler takes up a new teaching, a state draws its land to its own faith, and now and then the followers in one state break away. The Religion layer follows the timeline.',
  },
  {
    id: 'chronicle',
    title: 'Chronicle',
    stages: ['chronicle'],
    about:
      'Ties the history to the map of today. Every country gets its lineage: when it was founded, what it broke away from, who held its capital before. Every town gets a past, and the disasters of the history are told where they struck. Fallen states, lost towns and old mines leave ruins, each faith gets its holy city and the ways its pilgrims take, and each people names the months in its own words. It also reads off who stands with whom today, which land is disputed, and who speaks what where.',
  },
];

export const groupOf = (stage: string): Group | undefined => GROUPS.find((g) => g.stages.includes(stage));

/** The steps a server with these stages runs: an older one has no resources stage, and so no such step. */
export const groupsFor = (stages: string[], all: Group[] = GROUPS): Group[] => all.filter((g) => g.stages.some((s) => stages.includes(s)));

/** The layers a server with these stages can fill: the Resources layer needs the resources stage. */
const LAYER_STAGE: Record<string, string> = { realms: 'countries', resources: 'resources', hazards: 'nature', ecosystems: 'nature', tides: 'nature', religion: 'faiths', wealth: 'trade', diplomacy: 'chronicle', languages: 'chronicle' };
export const layersFor = (stages: string[]): [string, string][] => LAYERS.filter(([id]) => !LAYER_STAGE[id] || stages.includes(LAYER_STAGE[id]));

const n = (v: string | number | undefined, digits = 0): string => (typeof v === 'number' ? v.toFixed(digits) : '–');
/** Like n(), without a trailing ".0". */
const trim = (v: string | number | undefined, digits: number): string => n(v, digits).replace(/\.0+$/, '');

/** One line under a step's name: its most telling settings. */
export function summarize(id: string, p: ParamValues, customBiomes: boolean): string {
  switch (id) {
    case 'supercontinent':
      return `${trim(p.landPct, 1)}% land${Number(p.holdSeaLevel) ? ' at the start' : ''} · ${n(p.cratonCount)} cratons`;
    case 'plates':
      return `${n(p.continentalPlates)} blocks · ${n(p.oceanicPlates)} ocean plates · slabs ${trim(p.speedMin, 1)}–${trim(p.speedMax, 1)} cm/yr`;
    case 'drift':
      return `${n(p.driftSteps)} steps · ${trim(Number(p.driftSteps) * Number(p.myrPerStep), 1)} Myr`;
    case 'surface':
      if (p.sketch) return `Level ${n(p.surfaceLevel)} · land as sketched${p.brushes ? ' · with brush strokes' : ''}`;
      return (
        (Number(p.holdSeaLevel) ? `Level ${n(p.surfaceLevel)} · sea level held from the start` : `Level ${n(p.surfaceLevel)} · sea level for ${trim(p.landPct, 1)}% land`) +
        (p.brushes ? ' · with brush strokes' : '')
      );
    case 'climate':
      return `${trim(p.axialTilt, 1)}° tilt · star ${n(p.starStrength, 2)}×${Number(p.eccentricity) > 0 ? ` · orbit e ${trim(p.eccentricity, 3)}` : ''}${Number(p.monthlyRain) ? ' · rain month by month' : ''}`;
    case 'erosion':
      return `${n(p.erosionIterations)} passes · talus ${trim(p.talusAngle, 1)}°${Number(p.iceSeaLevel) ? ' · ice lowers the sea' : ''}`;
    case 'hydrology':
      return `Rivers from ${n(p.riverThreshold)} m³/s`;
    case 'biomes':
      return customBiomes ? 'Your rules table' : 'Built-in rules table';
    case 'habitability':
      return `Coast +${n(Number(p.coastBonus) * 100)}% · plate hazard −${n(Number(p.hazardPenalty) * 100)}%`;
    case 'resources':
      return `Abundance ${trim(p.resourceAbundance, 1)}×`;
    case 'trade':
      return 'Grain, timber, fish, ore, coal, salt · wealth · rivals trade less';
    case 'nature':
      return `Volcanoes, quakes, cyclones, floods · ${skySummary(Number(p.moons ?? 1), Number(p.moonMonth ?? 29.5)).toLowerCase()}`;
    case 'countries':
      return `${n(p.countryCount)} countries · ${n(p.worldPopulation)} million people`;
    case 'faiths':
      return `${n(p.faithCount)} first faiths`;
    case 'chronicle':
      return 'Lineages, ruins, holy places · diplomacy · languages';
    case 'history':
      if (Number(p.historyCenturies) <= 0) return 'No history';
      return `${n(p.historyCenturies)} centuries · turmoil ${n(p.historyTurmoil, 2)} · ${Number(p.disasters ?? 0.5) > 0 ? `disasters ${n(p.disasters ?? 0.5, 2)}` : 'no disasters'}`;
    default:
      return '';
  }
}
