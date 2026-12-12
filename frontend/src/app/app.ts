import { api, readFantasyFrom, type Bestiary, type JourneyLog, type JourneyProfile, type Manifest, type Params, type Plan, type River, type Road, type Schema } from '../api/client';
import type { CodexPart } from './codex';
import type { SkyPart } from './sky';
import type { Tour } from './tour';
import type { EditLine } from '../edits';
import { eraAt } from '../history';
import { RADIUS_KM, worldRadiusKm, type Town } from '../measure';
import { monthShown } from '../months';
import { DEFAULT_REGION } from '../region';
import { parseStrokes, Sketch, STRENGTH, type Stroke, type Tool as SculptTool } from '../sculpt';
import { readRecipe, type ParamValues } from '../state';
import type { Layer } from '../textures';
import type { EditTarget } from '../ui/editor';
import type { NoteTarget } from '../ui/notespanel';
import type { RoadAnswer } from '../ui/ruler';
import { GROUPS, type ViewState } from '../ui/stages';
import type { TimelineMode } from '../ui/timeline';
import type { Controls } from './controls';
import type { Display } from './display';
import { startView, type Link } from './link';
import type { Recent } from './recent';
import type { Places } from './places';
import type { ProbeData, ProbeReadout } from './probe';
import type { Run } from './run';
import type { Scene } from './scene';
import type { StatusLine } from './status';
import type { Tools } from './tools';

/** The settings a world is grown from. */
export type Recipe = { params: ParamValues; biomeTable: string | null };

/** What every part of the app shares: the settings, the world on screen and what is picked on it. */
export function createCore(schema: Schema) {
  const defaults: ParamValues = {};
  for (const spec of schema.params) defaults[spec.key] = spec.default;
  const params = readRecipe(location.search, location.hash, defaults);
  // Settings that decide the stored terrain; changing one leaves the opened file behind.
  const terrainKeys = new Set(schema.params.filter((s) => ['supercontinent', 'plates', 'drift', 'surface'].includes(s.stage)).map((s) => s.key));
  const view: ViewState = {
    view: 'globe',
    projection: 'equirect',
    layer: 'terrain',
    season: 'annual',
    month: null,
    exaggeration: 30,
    hillshade: 0.8,
    sunlight: 0.35,
    graticule: false,
    rivers: true,
    borders: false,
    roads: false,
    lanes: false,
    trade: false,
    names: true,
    sights: true,
    deposits: false,
    night: false,
    clock: null,
    clockPlaying: false,
    clockDay: 0,
    clouds: false,
    // Off until picked: choosing the Wind or Ocean currents layer switches its streaks on.
    flow: false,
    currents: false,
    flowStyle: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'arrows' : 'particles',
    textureSize: 2048,
    palette: 'standard',
    patterns: false,
  };
  const viewDefaults: ViewState = { ...view };
  // A shared link says what its page showed: the layer, the clock and the month are set before anything is drawn.
  const linkedView = startView({ schema, defaults, params, view });
  const reducedMotion = matchMedia('(prefers-reduced-motion: reduce)').matches;
  const world = { keys: {} as Record<string, string>, manifests: new Map<string, Manifest>(), liveMyr: [] as number[], liveSea: [] as number[] };
  const shown: { elevation: Layer | null; sea: number; radiusKm: number; wind: Layer | null; current: Layer | null; source: string; borders: boolean; countryLayer: boolean } = {
    elevation: null,
    sea: 0,
    // The radius of the planet in the picture; the shader's uRadius holds the same, in metres.
    radiusKm: RADIUS_KM,
    wind: null,
    current: null,
    source: '',
    borders: false,
    // Whether the shader holds this world's country layer, for borders or for the outline of a picked country.
    countryLayer: false,
  };
  // The measure tool: whether it is out, the towns picked, and the way by road and by sea between them.
  // avoid: the countries the way is told to keep out of, by id.
  // log: the same journey followed day by day through the weather from the clock's moment.
  const measure = { on: false, ends: [] as Town[], road: null as RoadAnswer | null, journey: null as JourneyProfile | null, avoid: [] as number[], log: null as JourneyLog | null };
  // Hand edits need a server that takes them: it lists the setting they travel in.
  const canEdit = schema.params.some((s) => s.key === 'edits' && s.kind === 'text');
  // The edit tool: whether it is out, what was picked, the names things had before they were renamed here, and the list of edits in words.
  const edit = { on: false, target: null as EditTarget | null, before: {} as Record<string, string>, lines: [] as EditLine[], linesFor: null as string | null };
  // The regional zoom: whether its tool is out, the middle of the square picked (degrees), how big and how fine, and the request on its way.
  // The Sculpt tool: the brush, and what is drawn but not yet in the recipe.
  const sculpt = {
    on: false,
    tool: 'land' as SculptTool,
    size: 6,
    strength: STRENGTH.mountains,
    sketch: Sketch.parse(String(params.sketch ?? '')),
    strokes: parseStrokes(String(params.brushes ?? '')),
    drawing: null as { id: number; stroke: Stroke | null; last: [number, number] | null } | null,
  };
  // The notes tool: whether it is out, and the note or the spot picked.
  const notes = { on: false, target: null as NoteTarget | null };
  const regionTool = { on: false, centre: null as [number, number] | null, sizeKm: DEFAULT_REGION.sizeKm, size: DEFAULT_REGION.size, busy: null as AbortController | null, error: '' };

  // What changes while the app is used, and is read by more than one part of it.
  const state = {
    biomeTable: null as string | null,
    // Set after opening a .planet file: ties requests to that upload's data.
    importId: null as string | null,
    // Whether the cloud textures for the picture on screen have loaded.
    cloudsReady: false,
    plan: null as Plan | null,
    job: null as { id: string; stop: () => void; started: number } | null,
    // Set while a run is being asked of the server, before there is a job.
    starting: false,
    frameIndex: null as number | null,
    // What the timeline replays, and the stop it stands on in the history: an era, or null for the present.
    timelineMode: 'drift' as TimelineMode,
    eraIndex: null as number | null,
    // The beasts and plants of the world on screen, once asked for: data is null where the server has none.
    bestiary: null as { key: string; data: Bestiary | null; failed?: boolean } | null,
    rivers: null as { key: string; data: River[] } | null,
    // The roads between the towns, and the sea lanes between the ports where the server lays them.
    roads: null as { key: string; data: Road[]; lanes: Road[] } | null,
    // The settings of the world on screen. A stage whose own settings differ is "changed".
    baseline: null as Recipe | null,
    pending: null as Recipe | null,
    // The step of the pipeline whose settings are open.
    selected: GROUPS[0].id,
    // A spot picked with a tap, as lon/lat in radians. A finger has no hover, so the spot stays read out until it is let go.
    pin: null as [number, number] | null,
    // The name written beside the pin when a search or a card put it there; '' for a spot picked by touch.
    pinLabel: '',
    // What the readout under the pointer can report about the picture on screen.
    probeData: {
      temp: null,
      rain: null,
      rainScale: 1,
      rainUnit: 'mm/yr',
      biome: null,
      zone: null,
      ice: null,
      people: null,
      wealth: null,
      tide: null,
      swing: null,
      sky: null,
      culture: null,
      score: null,
      limit: null,
      ore: null,
      coal: null,
      salt: null,
      soil: null,
      faith: null,
      volcano: null,
      earthquake: null,
      cyclone: null,
      flood: null,
      eco: null,
      country: null,
      plate: null,
      plateStage: '',
      climateStage: '',
    } as ProbeData,
  };
  const dropPin = () => {
    state.pin = null;
    state.pinLabel = '';
  };

  /** The history of the world on screen, once its stage has run. */
  const historyNow = () => world.manifests.get('history')?.history;
  /** The past era drawn, or null when the countries of today are. */
  const eraShown = () => (state.timelineMode === 'history' ? eraAt(historyNow(), state.eraIndex) : null);
  /** Whether the planet shows the finished world as it is today: no drift frame, no era of the past. */
  const atPresent = () => state.frameIndex === null && eraShown() === null;
  /** What to say when a tool needs the world of today: where to move the timeline. */
  const toPresent = (what: string) => (state.frameIndex !== null ? `Move the timeline to “Finished world” to ${what}.` : `Move the history to “Now” to ${what}.`);

  /** The radius of the world on screen, in km. */
  const radiusKm = () => worldRadiusKm(world.manifests.values(), params.planetRadius);
  /** The month drawn: the one picked on the scrubber, while this world's final climate has its twelve months. */
  const monthNow = () => monthShown(view.month, world.manifests.get('climate')?.months);

  const requestParams = (): Params => ({
    ...params,
    ...(state.biomeTable ? { biomeTable: JSON.parse(state.biomeTable) } : {}),
    ...(state.importId ? { importId: state.importId } : {}),
  });

  // The requests that turn on monsters and fantasy races read the switches off the recipe as it stands.
  readFantasyFrom(() => params);

  const manifest = (stage: string) => world.manifests.get(stage);
  /**
   * The trade to show: the one read from the diplomacy once the world is
   * finished, and until then the first pass, of open borders.
   */
  const tradeStage = (): string => (world.manifests.get('trade') || !world.manifests.get('trade1') ? 'trade' : 'trade1');
  const tradeNow = () => world.manifests.get(tradeStage());
  const layerURL = (stage: string, layer: string) => api.layerURL(world.keys[stage], layer, view.textureSize);

  return {
    schema,
    defaults,
    params,
    terrainKeys,
    canEdit,
    view,
    viewDefaults,
    linkedView,
    reducedMotion,
    world,
    shown,
    measure,
    edit,
    sculpt,
    regionTool,
    notes,
    state,
    dropPin,
    historyNow,
    eraShown,
    atPresent,
    toPresent,
    radiusKm,
    monthNow,
    requestParams,
    manifest,
    tradeStage,
    tradeNow,
    layerURL,
  };
}

export type Core = ReturnType<typeof createCore>;

/**
 * The app: what is shared, and the parts built on it. A part reaches the
 * others through this object, and only once the page is set up, so the order
 * the parts are made in matters only for the listeners they add.
 */
export interface App extends Core {
  status: StatusLine;
  scene: Scene;
  probe: ProbeReadout;
  places: Places;
  tools: Tools;
  display: Display;
  run: Run;
  controls: Controls;
  link: Link;
  recent: Recent;
  tour: Tour;
  sky: SkyPart;
  codex: CodexPart;
}
