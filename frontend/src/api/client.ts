// REST + WebSocket client for the Go server. The browser never computes
// simulation data: it asks for textures by stage key and shades them.

import type { ClimateChart } from '../climatechart';
import type { RegionProbe } from '../region';

export interface ParamSpec {
  key: string;
  label: string;
  stage: string;
  /** A bool is a switch: 0 for off, 1 for on. */
  kind: 'text' | 'int' | 'number' | 'bool';
  min: number;
  max: number;
  step: number;
  default: string | number;
  advanced?: boolean;
  /** Never shown in the settings panel; it still belongs to the recipe and the link. */
  hidden?: boolean;
  hint?: string;
}

export type Params = Record<string, string | number | unknown>;

/** A starting point: settings that give a kind of world. Picking one puts every other setting back to its default. */
export interface Preset {
  id: string;
  name: string;
  about: string;
  params: Record<string, string | number>;
}

export interface Schema {
  params: ParamSpec[];
  defaults: Params;
  presets?: Preset[];
  stages: string[];
  final: string;
  engine: string;
  arch: string;
}

export interface Plan {
  params: Params;
  order: string[];
  keys: Record<string, string>;
  cached: Record<string, boolean>;
}

export interface LayerInfo {
  name: string;
  format: 'gray16' | 'gray8' | 'rgb8';
  min: number;
  max: number;
  unit?: string;
  categorical?: boolean;
  log?: boolean;
  level: number;
}

export interface PlateRow {
  id: number;
  continental: boolean;
  alive: boolean;
  cells: number;
  lon: number;
  lat: number;
  velEast: number;
  velNorth: number;
  speedCmYr: number;
}

export interface BiomeDef {
  id: number;
  name: string;
  color: string;
}

/** How much of each resource something holds. For a country: its share of the world's total, in percent. */
export interface ResourceShares {
  ore: number;
  coal: number;
  salt: number;
  soil: number;
}

export interface CountryRow {
  id: number;
  /** Stays the same for this country however its neighbours change; hand edits name it by this. */
  key?: string;
  name: string;
  /** The capital's name. */
  capital: string;
  /** What the capital's name says in its language, when it says something. */
  capitalMeaning?: string;
  /** The capital's own key. */
  capitalKey?: string;
  /** True when the capital has a harbour. */
  capitalPort?: boolean;
  /** True when the capital was put there by hand. */
  pinned?: boolean;
  /** Its share of the world's ore, coal, salt and good soil, percent. */
  resources?: ResourceShares;
  /** Where the country's name stands: deep inside it, degrees. */
  labelLon: number;
  labelLat: number;
  /** The capital's position, degrees. */
  lon: number;
  lat: number;
  areaKm2: number;
  /** Area-weighted mean habitability, 0 to 1. */
  habitability: number;
  /** Colour index; land neighbours never share one. */
  color: number;
  /** People in the country, and in its capital. */
  population: number;
  capitalPopulation: number;
  /** The id of the culture whose language the country speaks, 0 for none. */
  culture: number;
  /** The ids of the countries it shares a land border with, longest border first. */
  neighbours?: number[];
  /** True when it has no coast. */
  landlocked?: boolean;
  /** Its highest point. */
  peak?: { key?: string; name: string; meaning?: string; lon: number; lat: number; /** Metres above the sea. */ height: number; /** The mountain range it stands in, if that has a name. */ range?: string };
  /** The named river that runs furthest through it. */
  river?: { name: string; /** Km inside the country. */ km: number; /** Km in all. */ totalKm: number; lon: number; lat: number };
}

/** One stretch of a way between two towns: by road, or over the sea between two harbours. */
export interface RouteLeg {
  mode: 'road' | 'sea';
  km: number;
  /** lon°, lat° per vertex. */
  points: [number, number][];
}

/** The way between two towns, by road and, where there are ports, by sea. */
export interface Route {
  /** False when nothing links them. */
  found: boolean;
  /** The whole way: roadKm + seaKm. */
  km: number;
  /** How much of it is road and how much sea. An older server sends neither: the way is all road then. */
  roadKm?: number;
  seaKm?: number;
  /** The whole way, lon°, lat° per vertex. */
  points: [number, number][];
  /** The same way in stretches, each by road or by sea. */
  legs?: RouteLeg[];
  /** The towns passed on the way, by their number: the capitals in table order, then the cities. */
  via: number[];
}

/** A journey between two towns: the heights along the way, what it passes, and the days it takes month by month. */
export interface JourneyProfile {
  found: boolean;
  km: number;
  roadKm: number;
  seaKm: number;
  /** Points along the way; h is metres above the sea, 0 at sea. */
  samples: { km: number; h: number; biome: number; sea?: boolean; lon: number; lat: number }[];
  /** Towns ("town"), the highest point ("top"), rivers ("river") and borders crossed ("border", named for the country entered), in order. */
  marks: { km: number; kind: string; name: string; h: number }[];
  climbM: number;
  dropM: number;
  highestM: number;
  /** With nothing in the way but the hills. */
  fairDays: number;
  /** Twelve, the first the month after the northern spring equinox; null where the climate has no months. */
  months: JourneyMonth[] | null;
  best: number;
  worst: number;
  /** Whether the months carry the afternoons and the nights along the way. Missing on an older server, as is all below. */
  nights?: boolean;
  /** The country the journey begins in, 0 for none. */
  home?: number;
  /** The borders crossed, in order. */
  borders?: BorderCrossing[];
  /** The sea legs, in order. */
  sailings?: Sailing[];
  /** The countries the way was told to keep out of. */
  avoided?: number[];
}

/** A stretch of the world with beasts and plants of its own: a landmass, a part of a great one, or the seas of one half of the world. */
export interface Realm {
  /** The value in the realms layer. */
  id: number;
  name: string;
  sea?: boolean;
  areaKm2: number;
  lon: number;
  lat: number;
  /** The countries with land in it, the largest share first. */
  countries: number[];
  /** How many kinds live in it. */
  species: number;
}

/** One kind of beast or plant. */
export interface Species {
  id: number;
  /** What the people who live among it call it, in lower case, and what that says in their language. */
  name: string;
  meaning?: string;
  /** That people: its culture's id and name. */
  culture: number;
  people?: string;
  /** What it is, in plain words: "grey antelope". */
  common: string;
  /** beast, bird, fish, reptile, insect, tree, plant or monster. */
  kind: string;
  plant?: boolean;
  /** A thing out of a tale: a dragon, a troll, a kraken. */
  monster?: boolean;
  /** 0 harmless, 1 a nuisance, 2 dangerous, 3 deadly. */
  danger: number;
  /** What people have of it. */
  use: string;
  /** The key of where it lives. */
  habitat: string;
  realms: number[];
  areaKm2: number;
  countries: number[];
  /** People hunt it out of the country they live in: the share of its range it is gone from, and the countries it is gone from. */
  hunted?: boolean;
  huntedPct?: number;
  goneFrom?: number[];
  /** A herd people keep or a crop they sow, and the cultures that keep it, the first to tame it first. */
  domestic?: boolean;
  kept?: number[];
}

/** The beasts and plants of a whole world. */
export interface Bestiary {
  realms: Realm[];
  habitats: { id: number; key: string; name: string; sea?: boolean }[];
  species: Species[];
  /** The herds people keep and the crops they sow, and the lairs of the monsters. Missing on an older server. */
  stock?: Species[];
  lairs?: Lair[];
}

/** One manner of people: humans, or a people of the tales. */
export interface Race {
  key: string;
  /** "dwarf", "dwarves", "dwarven". */
  name: string;
  plural: string;
  adjective: string;
  /** A long life among them, in years, and how they are built. */
  years: number;
  stature: string;
  /** What they live in, and what the others say of them. */
  homes: string;
  known: string;
  /** Set for a race made for this world: the country it arose in, its senses, its food, how it breeds and what its country made of it. */
  made?: boolean;
  cradle?: string;
  senses?: string;
  diet?: string;
  breeding?: string;
  adaptations?: string[];
}

/** The races of a world: those it has, the humans first, and the race of each culture by its key. */
export interface Peoples {
  races: Race[];
  peoples: { culture: number; name: string; race: string }[];
  /** The races of each country's people, the most numerous first. Missing on an older server. */
  countries?: { country: number; races: RaceShare[] }[];
}

/** The beasts and plants of one place, or of one country, the widest ranging first. */
export interface WildlifeAt {
  lon?: number;
  lat?: number;
  country?: number;
  realm?: string;
  habitat?: string;
  species: Species[];
  /** The herds and crops kept there, the kinds hunted out of the place, and the lairs near it or in the country. Missing on an older server. */
  stock?: Species[];
  gone?: Species[];
  lairs?: Lair[];
}

/** The weather of one day at one place, as the server makes it from the climate. */
export interface WeatherDay {
  /** The day of the clock, from 0, and the month of the climate it falls in, 0 to 11. */
  day: number;
  month: number;
  /** The day in a word, by its key ("rain", "gale"…), and the same as the weather layer's id. */
  sky: string;
  skyId: number;
  /** How much of the sky is covered, 0 to 1. */
  cloud: number;
  /** The afternoon and the cold before dawn, °C. */
  highC: number;
  lowC: number;
  /** What falls, as water, mm; snow says it falls as snow. */
  rainMm: number;
  snow?: boolean;
  /** The wind, m/s, and where it blows from, degrees clockwise from north. */
  windMs: number;
  windFrom: number;
  sea?: boolean;
  /** The sea is frozen over. */
  ice?: boolean;
}

/** The weather of a run of days at one place. */
export interface Forecast {
  lon: number;
  lat: number;
  sea?: boolean;
  yearDays: number;
  days: WeatherDay[];
}

/** One day of a journey followed day by day. */
export interface JourneyLogDay {
  day: number;
  fromKm: number;
  toKm: number;
  lon: number;
  lat: number;
  sea?: boolean;
  weather: WeatherDay;
  /** What cost the most time: snow, mud, heat, sea ice, storms, calm, headwind, fog, tide or harbour. */
  note?: string;
  port?: string;
}

/** A sea leg as it was sailed; times are days at longitude 0. */
export interface JourneyLogSailing {
  port: string;
  lon: number;
  reach: number;
  sail: number;
  /** The water the ship sailed on, metres above the lowest low water; null where the tide is not waited for. */
  highM: number | null;
  heldDays: number;
  held?: string;
}

/** A journey begun at a moment of the clock and followed through each day's weather. */
export interface JourneyLog {
  start: number;
  arrive: number;
  days: number;
  done: boolean;
  tideDays: number;
  heldDays: number;
  entries: JourneyLogDay[];
  sailings: JourneyLogSailing[];
}

/** One month of a journey: how long it takes, and how warm the afternoons and how cold the nights are along the way, °C. */
export interface JourneyMonth {
  days: number;
  note?: string;
  closed?: boolean;
  /** The means over the whole way. */
  dayC?: number;
  nightC?: number;
  /** The warmest afternoon and the coldest night met anywhere on it. */
  hotC?: number;
  coldC?: number;
}

/** A border a journey crosses. */
export interface BorderCrossing {
  km: number;
  /** Country ids; from is 0 for land no country holds. */
  from: number;
  to: number;
  fromName?: string;
  toName: string;
  lon: number;
  lat: number;
  /** The traveller lands there from a ship. */
  sea?: boolean;
  /** How the country the journey began in stands to the one entered; missing for home and for no dealings. */
  relation?: RelationKind;
  /** The two countries quarrel over land along this border. */
  disputed?: boolean;
}

/** One sea leg of a journey: where the ship is boarded, and how long the way to the quay is. */
export interface Sailing {
  km: number;
  /** The port town's number, -1 for a harbour of no listed port. */
  site: number;
  port: string;
  lon: number;
  lat: number;
  /** The tide at the harbour at springs, metres from low water to high. */
  rangeM: number;
  seaKm: number;
  /** The journey as far as the quay: in fair weather, and in each month. */
  fairDays: number;
  days?: number[];
}

/** A people with a language of its own; several countries may share one. */
export interface CultureRow {
  id: number;
  key?: string;
  name: string;
  areaKm2: number;
  speakers: number;
  /** The hearth it spread from, degrees. */
  lon?: number;
  lat?: number;
  /** The language family it belongs to, 1 and up; 0 or missing on an older server. */
  family?: number;
  /** The culture it branched from, 0 for the family's homeland, and how long ago. */
  parent?: number;
  splitYearsAgo?: number;
}

/** A language family: cultures whose languages come from one proto-language. */
export interface FamilyRow {
  id: number;
  name: string;
  /** The culture the others branched from, and all of them in the order they branched. */
  homeland: number;
  cultures: number[];
}

/** One root of a language and the idea it stands for. */
export interface Word {
  root: string;
  means: string;
}

export type SightKind = 'peak' | 'volcano' | 'trench' | 'waterfall' | 'canyon' | 'strait' | 'pass' | 'delta' | 'lake';

/** A notable natural place, pinned on the map. */
export interface SightRow {
  kind: SightKind;
  key?: string;
  name: string;
  lon: number;
  lat: number;
  /** One line: its figure and what makes it notable. */
  note: string;
  /** The greatest of its kind: shown from far out. */
  major: boolean;
  /** What its name says in its language, when it says something. */
  meaning?: string;
}

/** A settlement other than a capital. */
export interface CityRow {
  key?: string;
  name: string;
  lon: number;
  lat: number;
  /** The id of the country it lies in, 0 for none. */
  country: number;
  /** People in the city itself. */
  population: number;
  /** True when it has a harbour. */
  port?: boolean;
  /** What its name says in its language, when it says something. */
  meaning?: string;
  /** True when the town was put there by hand. */
  placed?: boolean;
}

/** A town's harbour. */
export interface PortRow {
  /** The town's number, as in the route: the capitals in table order, then the cities. */
  site: number;
  /** Where the harbour lies, degrees. */
  lon: number;
  lat: number;
  /** How good a harbour it is, 0 to 1. */
  harbour: number;
}

export type DepositKind = 'ore' | 'coal' | 'salt';

/** A named place where a resource is dug. */
export interface DepositRow {
  key: string;
  kind: DepositKind;
  /** What is dug there: iron, copper, gold, silver or tin for ore; else the kind. */
  what: string;
  name: string;
  lon: number;
  lat: number;
  /** 0 to 1. */
  richness: number;
  /** The id of the country it lies in, 0 for none. */
  country: number;
  /** The ids of the two countries that both lie within reach of it. */
  contested?: [number, number];
  /** One line about it. */
  note: string;
  /** What its name says in its language, when it says something. */
  meaning?: string;
}

/** One kind of resource on the Resources layer. */
export interface ResourceDef {
  id: number;
  key: string;
  name: string;
  color: string;
}

/** One religion of the faiths stage. */
export interface FaithRow {
  id: number;
  name: string;
  parent: number;
  root: number;
  step: number;
  yearsAgo: number;
  hearth: number;
  lon: number;
  lat: number;
  provinces: number;
  people: number;
}

export interface CountryFaith {
  id: number;
  faith: number;
  pct: number;
  others: number[];
}

/** One state's hold on a town, in years ago; toYearsAgo is 0 for a hold that lasts to the present. */
export interface Holder {
  polity: number;
  name: string;
  fromYearsAgo: number;
  toYearsAgo: number;
}

/** How one of today's countries came to be. */
export interface Lineage {
  country: number;
  foundedYearsAgo: number;
  /** "dawn", "rise", "split" or "collapse". */
  origin: string;
  /** The polity it came out of, 0 for none. */
  parent: number;
  parentName?: string;
  /** Who has held its capital, the oldest first. */
  seat: Holder[];
  /** The other states that have held its land, most first. */
  rulers: string[];
  /** Its largest share of all the land, when, and its share today, percent. */
  peakPct: number;
  peakYearsAgo: number;
  nowPct: number;
  text: string;
  events: { era: number; yearsAgo: number; kind: string; text: string; lon: number; lat: number }[];
}

/** What a town has been through. */
export interface TownPast {
  name: string;
  lon: number;
  lat: number;
  country: number;
  foundedYearsAgo: number;
  /** It stood when the chronicle begins. */
  ancient?: boolean;
  holders: Holder[];
  seatOf?: string[];
  /** Indices into the chronicle's disasters. */
  disasters?: number[];
  /** The faith whose holy city it is. */
  holy?: number;
  text: string;
  storied: number;
  /** The people in it today, the most it ever held, and how long ago that was (0: it is at its largest now). Missing on an older server. */
  people?: number;
  peakPeople?: number;
  peakYearsAgo?: number;
}

export interface Disaster {
  kind: string;
  /** The era whose events it is told with. */
  era: number;
  yearsAgo: number;
  province: number;
  town: string;
  lon: number;
  lat: number;
  polity: number;
  severity: number;
  reached?: number[];
  /** What it brought on the state it struck: "conquest", "war", "split" or "collapse"; missing for nothing. */
  outcome?: string;
  /** The other state of that change: the conqueror, the taker of the town, or the part that broke away. */
  other?: number;
  text: string;
  ruin: number;
}

export interface Ruin {
  kind: string;
  name: string;
  lon: number;
  lat: number;
  province: number;
  yearsAgo: number;
  note: string;
  /** The most people a lost town held; missing for a ruin that was no town. */
  people?: number;
}

export interface HolyPlace {
  faith: number;
  /** "city", or the kind of sight it is. */
  kind: string;
  name: string;
  lon: number;
  lat: number;
  province: number;
  site: number;
  note: string;
  lost?: boolean;
}

export interface PilgrimRoute {
  faith: number;
  from: string;
  to: string;
  km: number;
  seaKm: number;
  points: [number, number][];
}

export interface CultureMonths {
  culture: number;
  names: { name: string; meaning: string }[];
}

export type RelationKind = 'ally' | 'friend' | 'neutral' | 'tense' | 'rival';

/** How two countries of today stand to each other. */
export interface Relation {
  /** Country ids, a below b. */
  a: number;
  b: number;
  /** −100, sworn enemies, to 100, the closest of allies. */
  score: number;
  kind: RelationKind;
  /** The reasons that weigh most, the weightiest first. */
  why: string[];
}

/** Land one country holds and another claims. */
export interface Dispute {
  /** Its value in the diplomacy layer; 0 for one the layer has no room for. */
  id: number;
  holder: number;
  claimant: number;
  provinces: number[];
  name: string;
  lon: number;
  lat: number;
  areaKm2: number;
  people: number;
  /** The mine, coalfield or saltworks it is about. */
  deposit?: string;
  reason: string;
}

export interface DiplomacyData {
  relations: Relation[];
  disputes: Dispute[];
  blocs: { id: number; name: string; members: number[] }[];
  /** By country id - 1. */
  countries: { id: number; bloc: number; allies: number[]; rivals: number[]; text: string }[];
}

/** A language as it is spoken in one country. */
export interface Dialect {
  /** Its value in the dialect layer. */
  id: number;
  culture: number;
  country: number;
  name: string;
  speakers: number;
  /** The speech of the land the language comes from: the others are measured by it. */
  standard?: boolean;
  words: { means: string; standard: string; local: string }[];
  note: string;
}

/** A piece of a country where another language than the country's own is spoken. */
export interface Minority {
  name: string;
  lon: number;
  lat: number;
  country: number;
  culture: number;
  areaKm2: number;
  people: number;
  /** Its share of the country's people, percent. */
  pct: number;
  /** The largest country that has the language for its own. */
  kin?: number;
  note: string;
}

export interface TonguesData {
  /** By country id - 1: the languages spoken there, the most spoken first. */
  countries: { id: number; languages: { culture: number; people: number; pct: number; dialect: number }[]; text: string }[];
  minorities: Minority[];
  dialects: Dialect[];
}

/** The chronicle stage: the history tied to the map of today. */
export interface ChronicleData {
  /** Who speaks what; the "dialect" layer draws it. Missing on an older server. */
  tongues?: TonguesData;
  /** How the countries stand to each other; the "diplomacy" layer draws it. Missing on an older server. */
  diplomacy?: DiplomacyData;
  /** By country id - 1. */
  lineage: Lineage[];
  /** By province, as the history has them. */
  towns: TownPast[];
  disasters: Disaster[];
  ruins: Ruin[];
  holy: HolyPlace[];
  routes: PilgrimRoute[];
  months: CultureMonths[];
  tides: { site: number; name: string; lon: number; lat: number; rangeM: number }[];
}

export interface FaithsData {
  faiths: FaithRow[];
  steps: { yearsAgo: number; events: HistoryEvent[] | null }[];
  countries: CountryFaith[];
}

/** One good that moves between countries. */
export interface TradeGood {
  key: string;
  name: string;
  color: string;
}

/** One leg of the trade network; volume is in percent of a good's world output. */
export interface TradeLink {
  ends: [number, number];
  sea: boolean;
  points: [number, number][];
  volume: number;
  good: string;
}

export interface GoodAmount {
  good: string;
  amount: number;
}

/** What one country sells and buys. */
export interface CountryTrade {
  id: number;
  exports: GoodAmount[];
  imports: GoodAmount[];
  partners: number[];
  balance: number;
  /** How well off its people are: an index with the world's mean at 100. Missing on an older server. */
  wealth?: number;
  /** What crosses it on its way between two others, in percent of each good's world output, summed. */
  transit?: number;
  /** Its rivals, by id: it trades little with them and its goods do not cross their land. Only in the trade read from the diplomacy. */
  shunned?: number[];
  /** The neighbours the road to which a quarrel over land has closed, by id. */
  closed?: number[];
}

/** The road between two neighbours' capitals that a quarrel over land has closed. */
export interface ClosedRoad {
  ends: [number, number];
  points: [number, number][];
  /** What they quarrel over: a town on the disputed land, or a deposit. */
  over: string;
}

/** What the trade means to one town. Towns come by site: the capitals in table order, then the cities. */
export interface TownTrade {
  site: number;
  country: number;
  name: string;
  lon: number;
  lat: number;
  capital?: boolean;
  port?: boolean;
  /** What passes through it, in percent of each good's world output, summed; and the good it handles most of. */
  traffic: number;
  good?: string;
  /** The town's own wealth index. */
  wealth: number;
  /** One of the busiest market towns of the world. */
  hub?: boolean;
}

export interface TradeData {
  /** round: the goods take a longer way than the shortest, round a rival's land or a closed road. */
  flows: { from: number; to: number; good: string; amount: number; round?: boolean }[];
  links: TradeLink[];
  countries: CountryTrade[];
  /** Missing on an older server. */
  towns?: TownTrade[];
  /** Whether this trade was worked out with the diplomacy of today; false for the first pass, of open borders. Missing on an older server. */
  diplomatic?: boolean;
  /** The roads closed by a quarrel over land. */
  closed?: ClosedRoad[];
  stats?: { rivalries?: number; closedRoads?: number; detourPct?: number; seaPct?: number };
}

/** One moon: how long it takes to go round, in the planet's own days and in hours; how heavy it is beside the first; its tide beside that of Earth's Moon. */
export interface Moon {
  days: number;
  hours: number;
  size: number;
  tide: number;
}

/** How the planet's people can count time, and how strong its tides are (Earth: 1.46). */
export interface Calendar {
  dayHours: number;
  yearHours: number;
  /** The planet's own days in a year. */
  yearDays: number;
  moons: Moon[];
  /** Whole months in a year, how long one is, and the days of the year left over. */
  months: number;
  monthDays: number;
  oddDays: number;
  tide: number;
}

/** One class on the Hazards or the Ecosystems layer. */
export interface NatureDef {
  id: number;
  key: string;
  name: string;
  color: string;
  about: string;
}

export type PlaceKind = 'ocean' | 'sea' | 'lake' | 'river' | 'range' | 'desert' | 'island' | 'continent';

/** A named piece of geography. */
export interface FeatureRow {
  kind: PlaceKind;
  key?: string;
  name: string;
  lon: number;
  lat: number;
  /** Area in km², or for a river its length in km. */
  size: number;
  /** For a river or a range: the line its name runs along, lon°, lat° per vertex. */
  path?: [number, number][];
  /** What its name says in its language, when it says something. */
  meaning?: string;
}

/** One Köppen climate class. */
export interface KoppenClass {
  id: number;
  code: string;
  name: string;
  color: string;
}

/** One stretch of road or of sea lane: lon°, lat° per vertex. */
export interface Road {
  points: [number, number][];
}

/** The roads between the towns and, from a server that lays them, the sea lanes between the ports. */
export interface RoadNet {
  roads: Road[];
  lanes?: Road[];
}

/** A town and the land of its country nearest to it: what the history hands from state to state. */
export interface ProvinceRow {
  name: string;
  lon: number;
  lat: number;
  /** The country it lies in today. */
  country: number;
  culture: number;
  areaKm2: number;
  /** People living on its land today. */
  people: number;
  /** The first era a state held it. */
  settled: number;
  /** The era its town was founded in. Missing on an older server: the town then stands from the settling on. */
  founded?: number;
}

/** A town that stood for a while in the past and is gone today. */
export interface LostTown {
  name: string;
  lon: number;
  lat: number;
  province: number;
  /** The first and the last era it stood in. */
  from: number;
  to: number;
  /** The most people it held. */
  peak: number;
  /** "dwindled", "war", "disaster", "mine" or "march" (an outpost in the wild, left when its state gave the land up). */
  cause: string;
  /** The polity that lost it in a war, or that gave up the march it stood in. */
  of?: number;
  /** What a mining town dug: "silver", "coal", "salt". */
  what?: string;
}

/** A state that held land at some time in the history. Polity k is today's country k, for every country of today. */
export interface PolityRow {
  id: number;
  name: string;
  culture: number;
  /** Colour index; no two polities that ever bordered each other share one. */
  color: number;
  /** The country of today it is, 0 for a state that is gone. */
  country: number;
  empire?: boolean;
  /** The first and the last era it held land. */
  from: number;
  to: number;
  /** Who rules it today, or ruled it last, with the title; that ruler's house; and how many rulers it has had. Missing on an older server. */
  ruler?: string;
  house?: string;
  reigns?: number;
}

/** One ruler of one state. */
export interface Reign {
  /** "Ysa III". */
  name: string;
  /** "Queen". */
  title: string;
  /** "the Conqueror"; missing for most. */
  epithet?: string;
  house?: string;
  fromYearsAgo: number;
  /** 0 for one who rules today. */
  toYearsAgo: number;
  deeds?: string[];
}

/** One state in one era. */
export interface EraState {
  /** Its value in the era's layer. */
  id: number;
  polity: number;
  /** The province it sat in. */
  capital: number;
  labelLon: number;
  labelLat: number;
  areaKm2: number;
  /** People living on its land in that era (on an older server: today). */
  people: number;
  provinces: number;
  /** Who ruled it then, with the title. Missing on an older server. */
  ruler?: string;
}

export type HistoryEventKind = 'rise' | 'settle' | 'conquest' | 'split' | 'collapse' | 'unite' | 'war' | 'colony' | 'mine' | 'leave' | 'faith' | 'schism';

/** A stretch of land no country holds today that a state of the past held for a while, with the outpost it kept there. */
export interface MarchRow {
  name: string;
  lon: number;
  lat: number;
  culture: number;
  areaKm2: number;
  /** The first and the last era a state held it. */
  from: number;
  to: number;
}

/** Something that happened between the era before and this one. */
export interface HistoryEvent {
  kind: HistoryEventKind;
  text: string;
  lon: number;
  lat: number;
  polities: number[];
}

export interface EraRow {
  yearsAgo: number;
  states: EraState[];
  events: HistoryEvent[] | null;
  /** The polity holding each province in this era, 0 for none. Missing on an older server. */
  owner?: number[];
  /** The polity holding each march in this era, 0 for none. Missing on an older server. */
  marches?: number[];
  /** The people in each province's town in this era, 0 for a town not yet founded. Missing on an older server. */
  towns?: number[];
  /** Everyone living under a state in this era. */
  people?: number;
}

/** How the countries of today came to be: eras, oldest first; the last is the present. */
export interface HistoryData {
  stepYears: number;
  provinces: ProvinceRow[];
  polities: PolityRow[];
  eras: EraRow[];
  /** The towns of the past that are gone. Missing on an older server. */
  lost?: LostTown[];
  /** The land beyond today's countries that states of the past held. Missing on an older server. */
  marches?: MarchRow[];
}

export interface Manifest {
  stage: string;
  key: string;
  level: number;
  layers: LayerInfo[];
  /** The planet's radius in km. An older server sends none: 6371 then. */
  radiusKm?: number;
  /** The final climate: 12 when it holds a temperature and a rain layer per month. */
  months?: number;
  seaLevel?: number;
  normalExaggeration: number;
  plates?: PlateRow[];
  frames?: { count: number; width: number; myr: number[]; seaLevel: number[]; layers: string[] };
  stats?: Record<string, unknown>;
  biomes?: BiomeDef[];
  countries?: CountryRow[];
  cities?: CityRow[];
  features?: FeatureRow[];
  cultures?: CultureRow[];
  /** The language families, and each culture's words by culture id - 1. */
  families?: FamilyRow[];
  glossaries?: Word[][];
  sights?: SightRow[];
  ports?: PortRow[];
  deposits?: DepositRow[];
  /** The resources stage: the kinds its "resource" layer draws, ids 1 and up. */
  resources?: ResourceDef[];
  /** The nature stage: the classes of its "hazard" and "ecosystem" layers, ids 1 and up. */
  hazards?: NatureDef[];
  /** The nature stage: the moons and the calendar. Missing on an older server. */
  calendar?: Calendar;
  /** The trade stage: its goods, and who sells what to whom. */
  goods?: TradeGood[];
  /** The faiths stage: one layer per era ("faith00"…), the last the present. */
  faiths?: FaithsData;
  /** The chronicle stage. Missing on an older server. */
  chronicle?: ChronicleData;
  trade?: TradeData;
  ecosystems?: NatureDef[];
  koppen?: KoppenClass[];
  /** The history stage: its eras, one layer each ("era00", "era01"…). */
  history?: HistoryData;
}

export interface JobEvent {
  type: 'queued' | 'started' | 'cached' | 'progress' | 'frame' | 'done' | 'error' | 'cancelled' | 'finished';
  stage?: string;
  key?: string;
  frac: number;
  msg?: string;
  n: number;
  myr: number;
  /** A live frame's sea level, m. */
  seaLevel?: number;
  error?: string;
}

export interface River {
  order: number;
  points: [number, number, number][];
}

export interface ImportResult {
  kind: 'full' | 'recipe';
  params: Params;
  plan: Plan;
  warning?: string;
}

/** The street plan of one town of a region, in metres east and south of its top left corner; north is up. */
export interface TownPlan {
  name: string;
  country?: string;
  capital?: boolean;
  port?: boolean;
  population: number;
  /** The town's wealth index, 100 for the world's mean; 0 when not known. */
  wealth: number;
  /** The side of the square the plan is drawn on, m. */
  sizeM: number;
  /** "stone", "palisade" or "" for an open town. */
  walls: string;
  wall: [number, number][][];
  towers: [number, number][];
  /** "sea" or "lake" when the town lies on one; shore is the outline of that water. */
  water?: string;
  shore: [number, number][];
  piers: [[number, number], [number, number]][];
  river: [number, number][];
  riverM?: number;
  bridges: { a: [number, number]; b: [number, number] }[];
  market: [number, number];
  marketM: number;
  streets: { points: [number, number][]; outside?: boolean }[];
  /** old marks a block of the old town: the streets the town was founded with. */
  blocks: { district: string; points: [number, number][]; old?: boolean }[];
  places: { kind: string; name: string; x: number; y: number }[];
  districts: Record<string, number>;
  note: string;
  /** What the chronicle knows of the town: when it was founded, and whether it stood when the history begins. Missing without a history. */
  foundedYearsAgo?: number;
  ancient?: boolean;
  /** How far the old town reaches from the market, m, and how many blocks stand in it. Missing for a town that has not outgrown its first streets. */
  oldM?: number;
  oldBlocks?: number;
  /** The people who keep a quarter of their own in the town. */
  quarter?: string;
  /** The race whose town it is, where they build after their own manner: "elf". Missing for a town of humans. */
  race?: string;
  /** Its inns, shops and temples by name, and a few people worth knowing. Missing on an older server. */
  venues?: PlanVenue[];
  notables?: PlanPerson[];
}

/** A house a town is known for: an inn, a shop or a temple. */
export interface PlanVenue {
  /** "inn", "shop" or "temple". */
  kind: string;
  name: string;
  /** What it is in a few words, and what a visitor is told of it. */
  what: string;
  note: string;
  keeper?: string;
  district?: string;
  /** Where it stands on the plan, m from its top left corner. */
  x: number;
  y: number;
}

/** Someone worth knowing in a town. */
export interface PlanPerson {
  name: string;
  role: string;
  note: string;
  /** The house or place they are found at. */
  at?: string;
}

/** Where a monster keeps itself. */
export interface Lair {
  id: number;
  /** The place, and the monster with it: "the red dragon of Kelmar Crag". */
  name: string;
  title: string;
  species: number;
  monster: string;
  called: string;
  danger: number;
  lon: number;
  lat: number;
  /** The country it lies in, 0 for the wild. */
  country: number;
  realm: number;
  /** The lost town it lairs in, and when that was left. */
  ruin?: string;
  yearsAgo?: number;
  /** The nearest town of today, where the tale is told. */
  town?: string;
  tale: string;
}

/** A lair as it lies on a region's raster. */
export interface RegionLair extends Lair {
  x: number;
  y: number;
}

/** The share of a country's people who are of one race. */
export interface RaceShare {
  race: string;
  pct: number;
}

/** The sign for one letter of a script, as the d of an SVG path of strokes. */
export interface Glyph {
  latin: string;
  path: string;
}

/** The writing of one family of languages. */
export interface Script {
  id: number;
  name: string;
  family: string;
  /** "runes", "round", "seal", "notch" or "hanging". */
  style: string;
  direction: 'ltr' | 'rtl';
  advance: number;
  stroke: number;
  cultures: number[];
  glyphs: Glyph[];
  note: string;
}

/** A star a people has a name for. */
export interface NamedStar {
  star: number;
  name: string;
  meaning: string;
}

/** A constellation as one people sees it. */
export interface SkyFigure {
  name: string;
  meaning: string;
  stars: number[];
  lines: [number, number][];
  ra: number;
  dec: number;
  /** The world's star passes through it in the course of a year. */
  road: boolean;
  roadLon: number;
}

/** The night sky as one culture knows it. */
export interface SkyLore {
  culture: number;
  people: string;
  family: number;
  figures: SkyFigure[];
  pole: NamedStar | null;
  bright: NamedStar[];
  band: string;
  bandMeaning: string;
}

/** The stars of a world and what its peoples make of them. */
export interface Sky {
  stars: { id: number; ra: number; dec: number; mag: number; hue: string }[];
  tiltDeg: number;
  lore: SkyLore[];
}

/** One thing a chapter of the lore tells of. */
export interface LoreEntry {
  title: string;
  sub?: string;
  facts?: [string, string][];
  lines?: string[];
  /** The country it belongs to, and where it lies, in degrees, when it lies somewhere. */
  country?: number;
  lon?: number;
  lat?: number;
}

/** A chapter of the lore: a subject, with everything the world has of it. */
export interface LoreChapter {
  key: string;
  title: string;
  intro: string;
  entries: LoreEntry[];
}

/** The chapters the lore of a world has. */
export interface LoreIndex {
  chapters: { key: string; title: string; intro: string; entries: number }[];
  stats: Record<string, number>;
}

/** What one chapter says of one country. */
export interface LoreSection {
  key: string;
  title: string;
  facts?: [string, string][];
  lines?: string[];
}

/** What the lore says of one country. */
export interface LoreOf {
  country: number;
  name: string;
  sections: LoreSection[];
}

/** A sky chart in words. */
export interface SkyReading {
  starUp: boolean;
  twilight: boolean;
  starIn: string;
  up: string[];
  moons: string[];
  poleAltDeg: number;
}

/** What a sky chart is asked for: where, when and in whose names. */
export interface SkyChartAsk {
  place: string;
  /** Degrees north. */
  lat: number;
  /** Days from a northern spring equinox. */
  day: number;
  /** The hour there, as a share of the day: 0 midnight. */
  time: number;
  culture: number;
  width?: number;
}

/** A thing placed on a region's raster: x, y in its pixels. */
interface RegionPlace {
  name: string;
  x: number;
  y: number;
}

/** A square of the planet worked out again on a fine raster. */
export interface RegionData {
  id: string;
  lon: number;
  lat: number;
  sizeKm: number;
  size: number;
  kmPerPixel: number;
  radiusKm: number;
  /** The world's own cell spacing, km. */
  worldKm: number;
  corners: [number, number][];
  layers: string[];
  biomes: BiomeDef[];
  countries: boolean;
  /** Every vertex: x, y and the discharge in m³/s. */
  rivers: { points: [number, number, number][] }[];
  towns: (RegionPlace & {
    country?: string;
    capital?: boolean;
    port?: boolean;
    population: number;
    wealth?: number;
    /** The town's number as the route finder counts them. Missing on an older server. */
    site?: number;
    /** What the chronicle knows of it; missing without a history. */
    foundedYearsAgo?: number;
    ancient?: boolean;
    peakPeople?: number;
    peakYearsAgo?: number;
    past?: string;
  })[];
  /** True when the region was cut from a world whose history is written. */
  history?: boolean;
  /** The places the history left empty: lost towns ("town", "mine"), the courts of fallen states ("seat"), what a disaster left ("disaster"). */
  ruins?: (RegionPlace & { kind: string; note: string; yearsAgo: number; people?: number })[];
  roads: [number, number][][];
  lanes: [number, number][][];
  sights: (RegionPlace & { kind: string; note: string; fine?: boolean; major?: boolean })[];
  labels: (RegionPlace & { kind: string })[];
  /** What the region is furnished with; missing on an older server. */
  villages?: (RegionPlace & { country?: string; population: number })[];
  tracks?: [number, number][][];
  bridges?: { x: number; y: number; track?: boolean; flow: number }[];
  stats: {
    villages?: number;
    farmKm2?: number;
    bridges?: number;
    ruins?: number;
    landPct: number;
    worldLandPct: number;
    highest: number;
    highestX: number;
    highestY: number;
    deepest: number;
    lakes: number;
    islands: number;
    riverKm: number;
    fineSights: number;
    finer: number;
    biomePct: Record<string, number>;
  };
}

async function unwrap<T>(resp: Response): Promise<T> {
  if (!resp.ok) {
    let message = `The server answered ${resp.status}.`;
    try {
      const body = await resp.json();
      if (body?.error) message = body.error;
    } catch {
      // not JSON: keep the status message
    }
    throw new Error(message);
  }
  return resp.json() as Promise<T>;
}

function post<T>(path: string, body: unknown): Promise<T> {
  return fetch(path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  }).then((r) => unwrap<T>(r));
}

/** What the seed explorer learns of a seed (see backend/internal/explore). */
export interface ExploreStats {
  landPct: number;
  continents: number;
  islands: number;
  largestPct: number;
  inlandSeas: number;
  mountainPct: number;
}

export interface Explored {
  seed: string;
  stats: ExploreStats;
  /** A 320 × 160 picture, as a data: URL. */
  thumb: string;
}

/** The notes on the planet, for an export: no stage reads them, so the server has only what it is told here. */
const notesQuery = (notes: string): string => (notes ? `&notes=${encodeURIComponent(notes)}` : '');

/**
 * Whether the world on screen has monsters and fantasy races, and how many
 * kinds live in a place. No stage reads the monsters or the kinds, nor the
 * races of a map drawn before its history, so the server is told with every
 * request that turns on them. Where the history makes the map the races are
 * part of the world itself, and the server holds to the recipe's own setting
 * whatever it is told. The app says where the recipe is to be read.
 */
let recipe: () => Record<string, unknown> = () => ({});
export const readFantasyFrom = (params: () => Record<string, unknown>): void => {
  recipe = params;
};
const switchedOn = (value: unknown): boolean => value === undefined || Number(value) !== 0;
export const fantasy = (): { monsters: boolean; races: boolean; kinds: number | null; strange?: number; made?: boolean } => {
  const kinds = Number(recipe().speciesRichness);
  const strange = Number(recipe().strangeLife);
  // An older server has no such setting: nothing is said of it then.
  const f: { monsters: boolean; races: boolean; kinds: number | null; strange?: number; made?: boolean } = {
    monsters: switchedOn(recipe().monsters),
    races: switchedOn(recipe().fantasyRaces),
    kinds: Number.isFinite(kinds) && kinds > 0 ? kinds : null,
  };
  // Life made for the world is said only where there is some.
  if (Number.isFinite(strange) && strange > 0) f.strange = strange;
  // So are peoples made for the world, which stand in for those of the tales: races=2.
  if (f.races && Number(recipe().madeRaces) > 0) f.made = true;
  return f;
};
/** The three as a query, always in full: the server may hold the world as it was drawn with other ones. */
export const fantasyQuery = (): string => {
  const f = fantasy();
  return `&monsters=${f.monsters ? 1 : 0}&races=${f.races ? (f.made ? 2 : 1) : 0}${f.kinds === null ? '' : `&kinds=${f.kinds}`}${f.strange ? `&strange=${f.strange}` : ''}`;
};
/** A mark of the three, for the keys of what was fetched under them. */
export const fantasyTag = (): string => {
  const f = fantasy();
  return `${f.monsters ? '' : '/no-monsters'}${f.races ? (f.made ? '/own-races' : '') : '/no-races'}${f.kinds === null ? '' : `/x${f.kinds}`}${f.strange ? `/s${f.strange}` : ''}`;
};
/** The same query to open a URL that has none yet. */
const fantasyOnly = (): string => fantasyQuery().replace(/^&/, '?');

export const api = {
  schema: () => fetch('/api/schema').then((r) => unwrap<Schema>(r)),
  plan: (params: Params) => post<Plan>('/api/plan', params),
  /** A seed looked over cheaply: a small picture of the world it makes, and its sums. */
  explore: (params: Params, signal?: AbortSignal) =>
    fetch('/api/explore', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(params), signal }).then((r) =>
      unwrap<Explored>(r),
    ),
  startJob: (params: Params, through: string) =>
    post<{ jobId: string; keys: Record<string, string>; params: Params }>('/api/jobs', { ...params, through }),
  cancel: (jobId: string) => fetch(`/api/jobs/${jobId}`, { method: 'DELETE' }),
  manifest: (key: string) => fetch(`/api/stages/${key}/manifest`).then((r) => unwrap<Manifest>(r)),
  rivers: (key: string) => fetch(`/api/stages/${key}/rivers`).then((r) => unwrap<{ rivers: River[] }>(r)),
  roads: (key: string) => fetch(`/api/stages/${key}/roads`).then((r) => unwrap<RoadNet>(r)),
  /** The twelve months at the cell nearest a point of a final climate, degrees. */
  climate: (key: string, lon: number, lat: number, signal?: AbortSignal) =>
    fetch(`/api/stages/${key}/climate?lon=${lon.toFixed(3)}&lat=${lat.toFixed(3)}`, { signal }).then((r) => unwrap<ClimateChart>(r)),
  /** The rulers of one state of the history (history stage key), the first first. */
  reigns: (key: string, polity: number) => fetch(`/api/stages/${key}/reigns?polity=${polity}`).then((r) => unwrap<{ polity: number; name: string; reigns: Reign[] }>(r)),
  /** The flag of a country (countries stage key) or of a state of the history (history stage key), as SVG. */
  flagURL: (key: string, id: number, width = 120, lettered = false) => `/api/stages/${key}/flags/${id}.svg?w=${width}${lettered ? '&script=1' : ''}`,
  /** The writing systems of a world, one to a family of its languages. key is any stage's of a world with countries. Missing on an older server. */
  scripts: (key: string) => fetch(`/api/stages/${key}/scripts`).then((r) => unwrap<{ scripts: Script[]; em: number }>(r)),
  /** The night sky of a world: its stars and what each culture sees in them. Missing on an older server. */
  sky: (key: string) => fetch(`/api/stages/${key}/sky`).then((r) => unwrap<Sky>(r)),
  /** The sky over a place at an hour, as an SVG chart. */
  skyChartURL: (key: string, a: SkyChartAsk) =>
    `/api/stages/${key}/sky?chart=1&lat=${a.lat.toFixed(2)}&day=${a.day.toFixed(3)}&time=${a.time.toFixed(4)}&culture=${a.culture}&place=${encodeURIComponent(a.place)}${a.width ? `&w=${a.width}` : ''}`,
  /** The same sky in words. */
  skyRead: (key: string, a: SkyChartAsk, signal?: AbortSignal) =>
    fetch(`/api/stages/${key}/sky?chart=read&lat=${a.lat.toFixed(2)}&day=${a.day.toFixed(3)}&time=${a.time.toFixed(4)}&culture=${a.culture}`, { signal }).then((r) => unwrap<SkyReading>(r)),
  /** avoid: the ids of countries the way keeps out of. */
  route: (key: string, from: number, to: number, avoid: number[] = []) =>
    fetch(`/api/stages/${key}/route?from=${from}&to=${to}${avoid.length ? `&avoid=${avoid.join(',')}` : ''}`).then((r) => unwrap<Route>(r)),
  /** The journey between two towns: heights, marks and days by month. Missing on an older server. */
  profile: (key: string, from: number, to: number, avoid: number[] = []) =>
    fetch(`/api/stages/${key}/profile?from=${from}&to=${to}${avoid.length ? `&avoid=${avoid.join(',')}` : ''}`).then((r) => unwrap<JourneyProfile>(r)),
  /** The same journey day by day from a moment of the clock, in days at longitude 0. Missing on an older server. */
  journey: (key: string, from: number, to: number, start: number, avoid: number[] = []) =>
    fetch(`/api/stages/${key}/journey?from=${from}&to=${to}&start=${start.toFixed(4)}${avoid.length ? `&avoid=${avoid.join(',')}` : ''}`).then((r) => unwrap<JourneyLog>(r)),
  /** The beasts and plants of a world, by the key of its countries. Missing on an older server. */
  wildlife: (key: string) => fetch(`/api/stages/${key}/wildlife${fantasyOnly()}`).then((r) => unwrap<Bestiary>(r)),
  /** The races of a world's cultures, by the key of its countries. Missing on an older server. */
  peoples: (key: string) => fetch(`/api/stages/${key}/peoples${fantasyOnly()}`).then((r) => unwrap<Peoples>(r)),
  /** Those that live at a place, degrees. */
  wildlifeAt: (key: string, lon: number, lat: number) => fetch(`/api/stages/${key}/wildlife?lon=${lon.toFixed(2)}&lat=${lat.toFixed(2)}${fantasyQuery()}`).then((r) => unwrap<WildlifeAt>(r)),
  /** Those of a country, by its id. */
  wildlifeOf: (key: string, country: number) => fetch(`/api/stages/${key}/wildlife?country=${country}${fantasyQuery()}`).then((r) => unwrap<WildlifeAt>(r)),
  /** The realms as a layer of categories. */
  /** The lore of a world: its chapters, one chapter, and what it says of a country. */
  lore: (key: string) => fetch(`/api/stages/${key}/lore${fantasyOnly()}`).then((r) => unwrap<LoreIndex>(r)),
  loreChapter: (key: string, chapter: string) => fetch(`/api/stages/${key}/lore/${encodeURIComponent(chapter)}${fantasyOnly()}`).then((r) => unwrap<LoreChapter>(r)),
  loreOf: (key: string, country: number) => fetch(`/api/stages/${key}/lore?country=${country}${fantasyQuery()}`).then((r) => unwrap<LoreOf>(r)),
  wildlifeLayerURL: (key: string, size: number) => `/api/stages/${key}/wildlife/layer?size=${size}`,
  /** The weather at a place for some days from a day of the clock on. key is any stage's of the world. */
  weather: (key: string, lon: number, lat: number, day: number, days = 1) =>
    fetch(`/api/stages/${key}/weather?lon=${lon.toFixed(2)}&lat=${lat.toFixed(2)}&day=${Math.max(0, Math.round(day))}&days=${days}`).then((r) => unwrap<Forecast>(r)),
  /** The sky of one day over the whole planet, as a layer of categories. withKey names what else of the world is known, so the picture is asked for again once the hazards are. */
  weatherLayerURL: (key: string, day: number, size: number, withKey = '') =>
    `/api/stages/${key}/weather/layer?day=${Math.max(0, Math.round(day))}&size=${size}${withKey ? `&with=${withKey}` : ''}`,
  heightmapURL: (key: string, size: number) => `/api/export/heightmap?key=${key}&size=${size}`,
  vectorURL: (key: string, format: 'svg' | 'geojson') => `/api/export/vector?key=${key}&format=${format}`,
  /** The world as a book of its countries. */
  gazetteerURL: (key: string, format: 'html' | 'md', notes = '') => `/api/export/gazetteer?key=${key}&format=${format}${notesQuery(notes)}${fantasyQuery()}`,
  /** The world as a folder of linked pages, in a ZIP. */
  siteURL: (key: string, notes = '') => `/api/export/site?key=${key}${notesQuery(notes)}${fantasyQuery()}`,
  /** The world as map tiles for a web map, down to a zoom, in a ZIP. */
  tilesURL: (key: string, zoom = 5) => `/api/export/tiles?key=${key}&zoom=${zoom}`,
  layerURL: (key: string, layer: string, size: number) => `/api/stages/${key}/layers/${layer}?size=${size}`,
  frameURL: (key: string, n: number, layer: string) => `/api/stages/${key}/frames/${n}?layer=${layer}`,
  /** The world as a file: the .planet save, the recipe, or the .world of everything generated. */
  exportURL: (key: string, kind: 'full' | 'recipe' | 'world', frames: boolean, notes = '') =>
    `/api/export?key=${key}&kind=${kind}${frames ? '&frames=1' : ''}${notesQuery(notes)}${fantasyQuery()}`,
  defaultBiomeTable: () => fetch('/api/biomes/default').then((r) => r.text()),
  habitabilitySettings: () => fetch('/api/habitability/default').then((r) => r.text()),

  /** Works out a region of the world a stage key names. lon, lat in degrees, sizeKm across, size pixels a side. */
  region: (key: string, lon: number, lat: number, sizeKm: number, size: number, signal?: AbortSignal) =>
    fetch(`/api/regions${fantasyOnly()}`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ key, lon, lat, sizeKm, size }),
      signal,
    }).then((r) => unwrap<RegionData>(r)),
  regionLayerURL: (id: string, layer: string) => `/api/regions/${id}/layers/${layer}`,
  regionHeightmapURL: (id: string) => `/api/regions/${id}/heightmap`,
  /** The region as the sky sees it, for a relief model: a 16-bit PNG scaled like the heightmap, the sea flat at 0 m and a lake at its water's level. */
  regionSurfaceURL: (id: string) => `/api/regions/${id}/surface`,
  /** A region as a page for print, in one of the atlas styles. */
  regionAtlasURL: (id: string, style: 'parchment' | 'ink' | 'hex', title: string) => `/api/regions/${id}/atlas?style=${style}&title=${encodeURIComponent(title)}`,
  /** The key to a region's hex map: a row for every numbered hex, as CSV or JSON. */
  /** The key to a region's hex map, or as md the booklet of its encounters and rumours. */
  regionHexKeyURL: (id: string, format: 'csv' | 'json' | 'md') => `/api/regions/${id}/hexkey?format=${format}${fantasyQuery()}`,
  /** The street plan of town n of a region, counted as in the region's list of towns. */
  regionTownPlan: (id: string, n: number, signal?: AbortSignal) => fetch(`/api/regions/${id}/towns/${n}/plan`, { signal }).then((r) => unwrap<TownPlan>(r)),
  /** The lairs of monsters that lie on a region, each where it is on the raster. Missing on an older server. */
  regionLairs: (id: string, signal?: AbortSignal) => fetch(`/api/regions/${id}/lairs${fantasyOnly()}`, { signal }).then((r) => unwrap<{ lairs: RegionLair[] }>(r)),
  regionProbe: (id: string, x: number, y: number, signal?: AbortSignal) =>
    fetch(`/api/regions/${id}/probe?x=${x}&y=${y}`, { signal }).then((r) => unwrap<RegionProbe>(r)),

  importFile(file: Blob, name: string): Promise<ImportResult> {
    const form = new FormData();
    form.append('file', file, name);
    return fetch('/api/import', { method: 'POST', body: form }).then((r) => unwrap<ImportResult>(r));
  },

  /** Follows a job's progress stream. Returns a function that stops listening. */
  events(jobId: string, onEvent: (e: JobEvent) => void, onClose: () => void): () => void {
    const scheme = location.protocol === 'https:' ? 'wss' : 'ws';
    const ws = new WebSocket(`${scheme}://${location.host}/api/jobs/${jobId}/events`);
    ws.onmessage = (m) => onEvent(JSON.parse(m.data as string) as JobEvent);
    ws.onclose = onClose;
    return () => {
      ws.onclose = null;
      ws.close();
    };
  },
};
