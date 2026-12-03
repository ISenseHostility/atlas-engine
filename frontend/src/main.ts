import '@fontsource-variable/inter/wght.css';
import './style.css';

import * as THREE from 'three';
import { api, type JobEvent, type Manifest, type Params, type Plan, type River, type Road, type Schema } from './api/client';
import { atlasFileName, atlasURL, rasterize, visibleBounds } from './atlas';
import { createAtlasDialog } from './ui/atlasdialog';
import { capturePicture } from './capture';
import { chartCaption, chartSpot, climateChartSVG, type ClimateChart } from './climatechart';
import { addCapital, cleanName, describeEdits, moveCapital, parseEdits, rename, serialiseEdits, type EditLine, type Edits } from './edits';
import { Globe } from './globe/globe';
import { Map2D } from './map2d/map2d';
import { FlowOverlay } from './overlays/flow';
import { crossesEdge, globeProjector, mapProjector, type Projector } from './overlays/projector';
import {
  bordersVisible,
  cardExtras,
  countriesLegend,
  countryColor,
  countryFacts,
  countryReadout,
  COUNTRY_UNCLAIMED,
  COUNTRY_WATER,
  cultureColor,
  formatPeople,
  labelShows,
  mapLabels,
  placeNear,
  sightNear,
  toHex,
  withPortFlags,
  type MapLabel,
} from './countries';
import { eraAt, eraFlags, eraLayer, eraLegend, eraPalette, eraReadout, eraRows, presentPalette, timelineEras } from './history';
import { lightsTexture } from './lights';
import { greatCircle, listTowns, nearestTown, RADIUS_KM, routeLegs, worldRadiusKm, type Town } from './measure';
import { MONTH_RAIN_SCALE, monthDeclination, monthLayer, monthRainLabels, MONTHS, monthSeason, monthShown } from './months';
import { LabelOverlay } from './overlays/labels';
import { MeasureOverlay } from './overlays/measure';
import { RegionOverlay } from './overlays/region';
import { SculptOverlay } from './overlays/sculpt';
import { arcDeg, extend, parseStrokes, Sketch, STRENGTH, strokesText, type Stroke, type Tool as SculptTool } from './sculpt';
import { TradeOverlay } from './overlays/trade';
import { tradeRows } from './trade';
import { countryFaithText, faithColor, faithLayer, faithLegend, faithStep, withFaithEvents } from './faiths';
import { CapitalOverlay, LaneOverlay, PlateOverlay, RiverOverlay, RoadOverlay } from './overlays/rivers';
import { DEFAULT_REGION, regionOutline, regionSizes, worldCellKm } from './region';
import { namedNear, namedThings, thingsByKey, type Named } from './renames';
import { CVD_ECOSYSTEMS, CVD_HAZARDS, ECO_PATTERNS, HAZARD_KEYS, HAZARD_PATTERNS, hazardReadout, natureLegend } from './nature';
import { depositNear, RESOURCE_KEYS, resourceLegend, resourceReadout } from './resources';
import { createUniforms, hexToRGB, Mode, paletteTexture, patternMapTexture, plateColor } from './shading';
import { biomePattern, cyclePattern, drawAtlas, koppenPattern, LIMIT_PATTERNS, RESOURCE_PATTERNS } from './patterns';
import { CVD_CATEGORY, CVD_LIMITS, CVD_RESOURCES, cvdBiome, cvdKoppen, RAMPS } from './palettes';
import { buildIndex, scaleFor, search, type Found } from './search';
import { applyPreset, decodeRecipe, presetOf, readRecipe, recipeURL, type ParamValues } from './state';
import { sampleCategory, sampleScalar, TextureStore, type Layer } from './textures';
import { Card } from './ui/card';
import { h } from './ui/controls';
import { Editor, type EditTarget } from './ui/editor';
import { Finder } from './ui/finder';
import { fillIcons, ICONS } from './ui/icons';
import { Legend } from './ui/legend';
import { attachMenu } from './ui/menu';
import { Pipeline } from './ui/pipeline';
import { formatWhole, Probe } from './ui/probe';
import { RegionPanel } from './ui/regionpanel';
import { SculptPanel } from './ui/sculptpanel';
import { createSeedExplorer } from './ui/explorer';
import { RegionView } from './ui/regionview';
import { Ruler, type RoadAnswer } from './ui/ruler';
import { Settings } from './ui/settings';
import { GROUPS, groupOf, groupsFor, layersFor, summarize, type Group, type Status, type ViewState } from './ui/stages';
import { Timeline, yearsAgo, type TimelineMode } from './ui/timeline';
import { Toolbar } from './ui/toolbar';
import { landShares } from './zones';

const STAGE_TEXT: Record<string, string> = {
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
  trade: 'Working out the trade',
  countries: 'Drawing countries',
  history: 'Writing the history',
  faiths: 'Spreading the faiths',
};

const ELEVATION = { min: -12000, max: 12000 };
const el = <T extends HTMLElement>(id: string) => document.getElementById(id) as T;

type RGBA = [number, number, number, number];
const opaque = (hex: string): RGBA => [...hexToRGB(hex), 255];
const CATEGORY: Record<string, { title: string; items: { id: number; name: string; color: string }[] }> = {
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
const LIMITS = [
  { id: 1, key: 'temperature', name: 'Temperature', color: '#e2573f' },
  { id: 2, key: 'water', name: 'Water', color: '#5cc0e6' },
  { id: 3, key: 'terrain', name: 'Terrain', color: '#7d4cc2' },
  { id: 4, key: 'food', name: 'Food', color: '#e8c84a' },
];
/** Land the habitability settings leave out, such as ice sheets. */
const UNSCORED = { id: 5, name: 'Not scored (ice)', color: '#70757d' };

async function boot(): Promise<void> {
  fillIcons();
  const statusEl = el<HTMLParagraphElement>('status');
  const progressEl = el<HTMLDivElement>('progress');
  const pillEl = el<HTMLParagraphElement>('pill');
  let statusTimer: number | undefined;
  /** The note over the planet. seconds > 0 clears it again after that long. */
  const setStatus = (text: string, tone: 'info' | 'error' = 'info', seconds = 0) => {
    window.clearTimeout(statusTimer);
    statusEl.textContent = text;
    statusEl.dataset.tone = tone;
    if (seconds > 0) {
      statusTimer = window.setTimeout(() => {
        if (statusEl.textContent === text) statusEl.textContent = '';
      }, seconds * 1000);
    }
  };
  /** The short line in the top bar: where the pipeline stands. */
  const setPill = (state: 'idle' | 'ready' | 'pending' | 'running' | 'error', text: string) => {
    pillEl.dataset.state = state;
    el('pill-text').textContent = text;
  };
  const setProgress = (frac: number | null) => {
    progressEl.hidden = frac === null;
    (progressEl.firstElementChild as HTMLElement).style.width = `${Math.round((frac ?? 0) * 100)}%`;
  };

  let schema: Schema;
  try {
    schema = await api.schema();
  } catch {
    setPill('error', 'Server not answering');
    setStatus('The planet server is not answering. Start it, then reload this page.', 'error');
    return;
  }

  // The pipeline shows the steps this server runs: an older one has no resources stage.
  GROUPS.splice(0, GROUPS.length, ...groupsFor(schema.stages));

  // ---- state ---------------------------------------------------------------
  const defaults: ParamValues = {};
  for (const spec of schema.params) defaults[spec.key] = spec.default;
  const params = readRecipe(location.search, location.hash, defaults);
  let biomeTable: string | null = null;
  // Set after opening a .planet file: ties requests to that upload's data.
  let importId: string | null = null;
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
  const reducedMotion = matchMedia('(prefers-reduced-motion: reduce)').matches;
  // Whether the cloud textures for the picture on screen have loaded.
  let cloudsReady = false;
  const world = { keys: {} as Record<string, string>, manifests: new Map<string, Manifest>(), liveMyr: [] as number[], liveSea: [] as number[] };
  let plan: Plan | null = null;
  let job: { id: string; stop: () => void; started: number } | null = null;
  let frameIndex: number | null = null;
  // What the timeline replays, and the stop it stands on in the history: an era, or null for the present.
  let timelineMode: TimelineMode = 'drift';
  let eraIndex: number | null = null;
  let rivers: { key: string; data: River[] } | null = null;
  // The roads between the towns, and the sea lanes between the ports where the server lays them.
  let roads: { key: string; data: Road[]; lanes: Road[] } | null = null;
  // The settings of the world on screen. A stage whose own settings differ is "changed".
  type Recipe = { params: ParamValues; biomeTable: string | null };
  let baseline: Recipe | null = null;
  let pending: Recipe | null = null;
  let selected = GROUPS[0].id;
  let liveNote = '';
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
  const measure = { on: false, ends: [] as Town[], road: null as RoadAnswer | null };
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
  const regionTool = { on: false, centre: null as [number, number] | null, sizeKm: DEFAULT_REGION.sizeKm, size: DEFAULT_REGION.size, busy: null as AbortController | null, error: '' };
  const RAD = Math.PI / 180;

  /** The history of the world on screen, once its stage has run. */
  const historyNow = () => world.manifests.get('history')?.history;
  /** The past era drawn, or null when the countries of today are. */
  const eraShown = () => (timelineMode === 'history' ? eraAt(historyNow(), eraIndex) : null);
  /** Whether the planet shows the finished world as it is today: no drift frame, no era of the past. */
  const atPresent = () => frameIndex === null && eraShown() === null;
  /** What to say when a tool needs the world of today: where to move the timeline. */
  const toPresent = (what: string) => (frameIndex !== null ? `Move the timeline to “Finished world” to ${what}.` : `Move the history to “Now” to ${what}.`);

  /** The radius of the world on screen, in km. */
  const radiusKm = () => worldRadiusKm(world.manifests.values(), params.planetRadius);
  /** The month drawn: the one picked on the scrubber, while this world's final climate has its twelve months. */
  const monthNow = () => monthShown(view.month, world.manifests.get('climate')?.months);

  const requestParams = (): Params => ({
    ...params,
    ...(biomeTable ? { biomeTable: JSON.parse(biomeTable) } : {}),
    ...(importId ? { importId } : {}),
  });

  // ---- rendering -----------------------------------------------------------
  const canvas = el<HTMLCanvasElement>('view');
  const renderer = new THREE.WebGLRenderer({ canvas, antialias: true });
  renderer.setPixelRatio(Math.min(devicePixelRatio, 2));
  const uniforms = createUniforms();
  // The glyphs laid over category layers, drawn once.
  {
    const atlas = document.createElement('canvas');
    drawAtlas(atlas);
    const texture = new THREE.CanvasTexture(atlas);
    texture.generateMipmaps = false;
    texture.minFilter = texture.magFilter = THREE.LinearFilter;
    uniforms.uPatternAtlas.value = texture;
  }
  const globe = new Globe(canvas, uniforms);
  const map = new Map2D(canvas, uniforms);
  const store = new TextureStore(renderer.extensions.has('OES_texture_float_linear'));
  const riverOverlay = new RiverOverlay();
  const plateOverlay = new PlateOverlay();
  const capitalOverlay = new CapitalOverlay();
  const roadOverlay = new RoadOverlay();
  const laneOverlay = new LaneOverlay();
  const tradeOverlay = new TradeOverlay();
  const measureOverlay = new MeasureOverlay();
  const regionOverlay = new RegionOverlay();
  const sculptOverlay = new SculptOverlay();
  // Names sit in their own layer between the picture and the controls.
  const labelRoot = document.createElement('div');
  labelRoot.className = 'map-labels';
  canvas.after(labelRoot);
  const labelOverlay = new LabelOverlay(labelRoot);
  const NO_LABELS: MapLabel[] = [];
  let named: { key: string; political: boolean; places: boolean; sights: boolean; deposits: boolean; labels: MapLabel[] } | null = null;
  const windOverlay = new FlowOverlay('#f6f1e3');
  const currentOverlay = new FlowOverlay('#7fe0f5');
  const resolution = new THREE.Vector2(1, 1);
  // Pointing at a legend entry outlines every area of that kind.
  const legend = new Legend(el('legend'), (id) => {
    uniforms.uHighlight.value = id ?? -1;
  });

  /** How far the globe's surface stands off the sphere at a point, as a fraction of the radius. */
  const lift = (lon: number, lat: number) =>
    shown.elevation ? (Math.max(sampleScalar(shown.elevation, lon, lat) - shown.sea, 0) * view.exaggeration) / (shown.radiusKm * 1000) : 0;

  const projector = (): Projector => (view.view === 'map' ? mapProjector(map.projection, map.lon0) : globeProjector(lift));

  function rebuildOverlays(): void {
    const parent = view.view === 'globe' ? globe.overlays : map.overlays;
    parent.add(riverOverlay.group, laneOverlay.group, tradeOverlay.group, roadOverlay.group, plateOverlay.group, capitalOverlay.group, measureOverlay.group, regionOverlay.group, sculptOverlay.group, windOverlay.group, currentOverlay.group);
    const proj = projector();
    const final = frameIndex === null;

    if (view.rivers && final && rivers && rivers.key === world.keys.hydrology && shown.source === 'erosion') {
      riverOverlay.build(rivers.data, proj, resolution);
      // Lines drawn over the planet take no light from its star: with a night side they are held back, so they do not glow in the dark.
      if (view.night) riverOverlay.setOpacity(0.38);
    } else {
      riverOverlay.clear();
    }
    const plates = (world.manifests.get('drift') ?? world.manifests.get('plates'))?.plates;
    if (plates && final && (view.layer === 'plate' || view.layer === 'boundary')) plateOverlay.build(plates, proj, resolution);
    else plateOverlay.clear();
    const political = world.manifests.get('countries');
    const finished = final && shown.source === 'erosion';
    // In an era of the past its states are named and their seats ringed; the towns of today are not there yet.
    const era = eraShown();
    const past = era !== null ? historyNow() : undefined;
    const states = past ? eraRows(past, era!) : (political?.countries ?? []);
    const townsNow = past ? [] : (political?.cities ?? []);
    // The measure tool needs the towns, the roads and the sea routes in sight, whatever the switches say.
    const measuring = measure.on && finished && !past && !!political?.countries;
    // The edit tool renames towns and countries, so those are in sight too.
    const editing = edit.on && finished && !past && !!political?.countries;
    const net = finished && roads && roads.key === world.keys.countries ? roads : null;
    if ((view.roads || measuring) && net) roadOverlay.build(net.data, proj, resolution);
    else roadOverlay.clear();
    if ((view.lanes || measuring) && net?.lanes.length) {
      laneOverlay.build(net.lanes, proj, resolution);
      if (view.night) laneOverlay.setOpacity(0.38);
    } else {
      laneOverlay.clear();
    }
    const trade = world.manifests.get('trade');
    if (view.trade && finished && !past && trade?.trade && trade.goods) tradeOverlay.build(trade.trade.links, trade.goods, proj, resolution);
    else tradeOverlay.clear();
    if (measuring && measure.ends.length) {
      const [a, b] = measure.ends;
      const legs = typeof measure.road === 'object' && measure.road ? routeLegs(measure.road) : [];
      measureOverlay.build(measure.ends, b ? greatCircle(a, b) : [], legs, proj, resolution);
    } else {
      measureOverlay.clear();
    }
    if (regionTool.on && regionTool.centre) {
      const [lon, lat] = regionTool.centre;
      regionOverlay.build(regionOutline(lon, lat, regionSizeKm(), radiusKm()), proj, resolution);
    } else {
      regionOverlay.clear();
    }
    if (sculpt.on) {
      const live = sculpt.drawing?.stroke;
      sculptOverlay.build(sculpt.sketch, live ? [...sculpt.strokes, live] : sculpt.strokes, proj, resolution);
    } else {
      sculptOverlay.clear();
    }
    // Countries and towns are named with their borders; the geography by its own switch.
    const withBorders = !!political?.countries && final && (shown.borders || measuring || editing);
    const withPlaces = !!political?.features && finished && view.names;
    const withSights = !!political?.sights && finished && view.sights;
    const withDeposits = !!political?.deposits?.length && finished && view.deposits;
    if (withBorders) capitalOverlay.build(states, townsNow, proj, resolution);
    else capitalOverlay.clear();
    if (political && (withBorders || withPlaces || withSights || withDeposits)) {
      // The same list for the same world, era and switches, so the names are only rebuilt when one of those changes.
      const key = `${political.key}/${era ?? 'now'}`;
      if (named?.key !== key || named.political !== withBorders || named.places !== withPlaces || named.sights !== withSights || named.deposits !== withDeposits) {
        const labels = mapLabels(
          withBorders ? states : [],
          withBorders ? townsNow : [],
          withPlaces ? political.features! : [],
          withSights ? political.sights! : [],
          political.radiusKm,
          // Deposits are named for the countries of today.
          withDeposits && !past ? political.deposits! : [],
        );
        named = { key, political: withBorders, places: withPlaces, sights: withSights, deposits: withDeposits, labels };
      }
      labelOverlay.set(named.labels);
    } else {
      labelOverlay.set(NO_LABELS);
    }

    const drawFlow = (overlay: FlowOverlay, on: boolean, vector: Layer | null) => {
      if (!on || !vector) overlay.clear();
      else if (view.flowStyle === 'particles') overlay.buildParticles(vector, proj);
      else overlay.buildArrows(vector, proj);
    };
    drawFlow(windOverlay, view.flow, shown.wind);
    drawFlow(currentOverlay, view.currents, shown.current);
  }

  /** Dashed lines keep their dashes the same length on screen: before each frame they are told the scale of the view. */
  function setDashes(): void {
    const scale = view.view === 'globe' ? globe.pixelsPerDegree() : map.pixelsPerDegree();
    laneOverlay.setScale(scale);
    measureOverlay.setScale(scale);
  }

  let overlayQueued = false;
  const queueOverlays = () => {
    if (overlayQueued) return;
    overlayQueued = true;
    requestAnimationFrame(() => {
      overlayQueued = false;
      rebuildOverlays();
    });
  };
  map.onMove = queueOverlays;

  function applyView(): void {
    uniforms.uExaggeration.value = view.exaggeration;
    uniforms.uShade.value = view.hillshade;
    uniforms.uSunAmount.value = view.sunlight;
    uniforms.uGraticule.value = view.graticule ? 1 : 0;
    uniforms.uNight.value = view.night ? 1 : 0;
    uniforms.uCvd.value = view.palette === 'cvd' ? 1 : 0;
    uniforms.uPatterns.value = view.patterns ? 1 : 0;
    uniforms.uClouds.value = view.clouds && cloudsReady ? 1 : 0;
    applySun();
    globe.night = map.night = view.night;
    globe.controls.enabled = view.view === 'globe';
    map.active = view.view === 'map';
    if (map.projection !== view.projection) map.setProjection(view.projection);
  }

  /** Where the star stands: over the equator for the year, at the tilt for a half-year, and where a picked month has it. */
  function applySun(): void {
    const tilt = (Number(params.axialTilt) * Math.PI) / 180;
    const month = monthNow();
    const e = Number(params.eccentricity) || 0;
    const peri = ((Number(params.perihelion) || 0) * Math.PI) / 180;
    globe.declination = month !== null ? monthDeclination(tilt, month, e, peri) : view.season === 'A' ? tilt : view.season === 'B' ? -tilt : 0;
    map.declination = globe.declination;
  }

  function resize(): void {
    const w = canvas.clientWidth;
    const h = canvas.clientHeight;
    if (w === 0 || h === 0) return;
    renderer.setSize(w, h, false);
    resolution.set(w, h);
    globe.resize(w, h);
    map.resize(w, h);
    riverOverlay.setResolution(resolution);
    plateOverlay.setResolution(resolution);
    capitalOverlay.setResolution(resolution);
    roadOverlay.setResolution(resolution);
    laneOverlay.setResolution(resolution);
    tradeOverlay.setResolution(resolution);
    measureOverlay.setResolution(resolution);
    regionOverlay.setResolution(resolution);
    sculptOverlay.setResolution(resolution);
  }
  new ResizeObserver(resize).observe(canvas.parentElement!);
  resize();

  // ---- the readout under the pointer -----------------------------------------
  const probe = new Probe(el('probe'));
  const PROBE_SIZE = 1024; // plenty for a readout, and small to download
  type ProbeData = {
    temp: Layer | null;
    rain: Layer | null;
    rainScale: number;
    /** 'mm/yr', or 'mm/month' when a month is read. */
    rainUnit: string;
    biome: Layer | null;
    zone: Layer | null;
    ice: Layer | null;
    people: Layer | null;
    culture: Layer | null;
    score: Layer | null;
    limit: Layer | null;
    /** How much of each resource there is, 0 to 1; only loaded on the Resources layer. */
    ore: Layer | null;
    coal: Layer | null;
    salt: Layer | null;
    soil: Layer | null;
    faith: Layer | null;
    volcano: Layer | null;
    earthquake: Layer | null;
    cyclone: Layer | null;
    flood: Layer | null;
    eco: Layer | null;
    country: Layer | null;
    plate: Layer | null;
    plateStage: string;
    climateStage: string;
  };
  let probeData: ProbeData = {
    temp: null,
    rain: null,
    rainScale: 1,
    rainUnit: 'mm/yr',
    biome: null,
    zone: null,
    ice: null,
    people: null,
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
  };
  let pointer: { x: number; y: number } | null = null;
  // A spot picked with a tap, as lon/lat in radians. A finger has no hover, so the spot stays read out until it is let go.
  let pin: [number, number] | null = null;
  // The name written beside the pin when a search or a card put it there; '' for a spot picked by touch.
  let pinLabel = '';
  const pinEl = el('pin');
  const dropPin = () => {
    pin = null;
    pinLabel = '';
  };

  /** lon/lat under a point given in canvas pixels, or null off the planet. */
  const pick = (x: number, y: number) =>
    view.view === 'map' ? map.pick(x, y) : globe.pick(new THREE.Vector2((x / canvas.clientWidth) * 2 - 1, 1 - (y / canvas.clientHeight) * 2), lift);

  /** Where the pinned spot is on screen right now, in canvas pixels, or null when it is out of sight. */
  const pinScreen = () => {
    if (!pin || !shown.elevation) return null;
    return view.view === 'globe' ? globe.screen(pin[0], pin[1], lift(pin[0], pin[1]) + 0.012) : map.screen(pin[0], pin[1]);
  };

  // ---- climate charts: the year at a place, asked of the server one place at a time ----
  const charts = new Map<string, ClimateChart | null>();
  const chartLoads = new Map<string, Promise<ClimateChart | null>>();
  /** The chart of the final climate at a place, degrees; null where there is none (no months, or the server could not say). */
  function loadChart(lonDeg: number, latDeg: number): Promise<ClimateChart | null> {
    const key = world.keys.climate;
    if (!key || manifest('climate')?.months !== MONTHS) return Promise.resolve(null);
    const spot = `${key}/${chartSpot(lonDeg, latDeg)}`;
    if (charts.has(spot)) return Promise.resolve(charts.get(spot)!);
    let load = chartLoads.get(spot);
    if (!load) {
      load = api.climate(key, lonDeg, latDeg).then(
        (c) => c,
        () => null,
      );
      chartLoads.set(spot, load);
      void load.then((c) => {
        chartLoads.delete(spot);
        // A few hundred charts are plenty to keep: the oldest go first.
        if (charts.size > 500) charts.delete(charts.keys().next().value!);
        charts.set(spot, c);
      });
    }
    return load;
  }
  let chartTimer: number | undefined;
  let chartWanted = '';
  /** The chart for the readout: at once when it is known, else asked for once the pointer rests (undefined meanwhile). */
  function probeChart(lonDeg: number, latDeg: number): ClimateChart | null | undefined {
    const key = world.keys.climate;
    if (!key || manifest('climate')?.months !== MONTHS) return null;
    const spot = `${key}/${chartSpot(lonDeg, latDeg)}`;
    if (charts.has(spot)) return charts.get(spot)!;
    if (chartWanted !== spot) {
      chartWanted = spot;
      window.clearTimeout(chartTimer);
      chartTimer = window.setTimeout(() => {
        if (chartWanted === spot) void loadChart(lonDeg, latDeg).then(() => queueProbe());
      }, 140);
    }
    return undefined;
  }

  function readProbe(): void {
    const { elevation, sea } = shown;
    const hovered = pointer ? pick(pointer.x, pointer.y) : null;
    const at = hovered ?? pin;
    if (!at || !elevation) return probe.hide();
    const [lon, lat] = at;
    const rows: [string, string][] = [];
    const height = sampleScalar(elevation, lon, lat) - sea;
    rows.push([height >= 0 ? 'Height' : 'Depth', `${formatWhole(Math.abs(height))} m`]);
    if (probeData.temp) rows.push(['Temperature', `${formatWhole(sampleScalar(probeData.temp, lon, lat))} °C`]);
    if (probeData.rain) rows.push(['Rain', `${formatWhole(Math.max(0, sampleScalar(probeData.rain, lon, lat)) * probeData.rainScale)} ${probeData.rainUnit}`]);
    if (probeData.biome) {
      const id = sampleCategory(probeData.biome, lon, lat);
      const biome = world.manifests.get('biomes')?.biomes?.find((b) => b.id === id);
      if (biome) rows.push(['Biome', biome.name]);
    }
    if (probeData.zone && height >= 0) {
      const id = sampleCategory(probeData.zone, lon, lat);
      const zone = world.manifests.get(probeData.climateStage)?.koppen?.find((k) => k.id === id);
      if (zone) rows.push(['Climate', `${zone.code} · ${zone.name}`]);
    }
    if (probeData.ice && height >= 0) {
      const ice = sampleScalar(probeData.ice, lon, lat);
      if (ice > 1) rows.push(['Ice', `${formatWhole(ice)} m thick`]);
    }
    if (probeData.score && probeData.limit && height >= 0) {
      const id = sampleCategory(probeData.limit, lon, lat);
      const factor = LIMITS.find((l) => l.id === id);
      if (factor) {
        const score = Math.min(1, Math.max(0, sampleScalar(probeData.score, lon, lat)));
        rows.push(['Habitability', `${score.toFixed(2)} · limited by ${factor.name.toLowerCase()}`]);
      } else if (id === UNSCORED.id) {
        rows.push(['Habitability', 'not scored']);
      }
    }
    if (height >= 0 && RESOURCE_KEYS.every((key) => probeData[key])) {
      const amounts = Object.fromEntries(RESOURCE_KEYS.map((key) => [key, sampleScalar(probeData[key]!, lon, lat)]));
      rows.push(['Resources', resourceReadout(amounts)]);
    }
    if (HAZARD_KEYS.every((key) => probeData[key])) {
      const risk = Object.fromEntries(HAZARD_KEYS.map((key) => [key, sampleScalar(probeData[key]!, lon, lat)]));
      rows.push(['Hazards', hazardReadout(risk)]);
    }
    if (probeData.faith && height >= 0) {
      const id = sampleCategory(probeData.faith, lon, lat);
      const faith = world.manifests.get('faiths')?.faiths?.faiths[id - 1];
      if (faith && id > 0 && id < 255) rows.push(['Faith', faith.name]);
    }
    if (probeData.eco) {
      const id = sampleCategory(probeData.eco, lon, lat);
      const eco = world.manifests.get('nature')?.ecosystems?.find((d) => d.id === id);
      if (eco) rows.push(['Ecosystem', eco.name]);
    }
    const era = eraShown();
    const past = era !== null ? historyNow() : undefined;
    if (probeData.country && height >= 0 && past) {
      // The layer read is that of the era: its states, and their seats.
      const text = eraReadout(past, era!, sampleCategory(probeData.country, lon, lat));
      if (text) rows.push(['State', text]);
      const place = placeNear((lon * 180) / Math.PI, (lat * 180) / Math.PI, eraRows(past, era!), []);
      if (place) rows.push(['Seat', place.replace(/ · capital of /, ' · seat of ')]);
    } else if (probeData.country && height >= 0) {
      const political = world.manifests.get('countries');
      const text = countryReadout(sampleCategory(probeData.country, lon, lat), political?.countries ?? []);
      if (text) rows.push(['Country', text]);
      const place = placeNear((lon * 180) / Math.PI, (lat * 180) / Math.PI, political?.countries ?? [], political?.cities ?? []);
      if (place) rows.push(['City', place]);
    }
    if (probeData.culture && height >= 0) {
      const id = sampleCategory(probeData.culture, lon, lat);
      const culture = world.manifests.get('countries')?.cultures?.find((c) => c.id === id);
      rows.push(['Culture', culture ? `${culture.name} · ${formatPeople(culture.speakers)} speakers` : 'none']);
    }
    if (view.sights && frameIndex === null) {
      const sight = sightNear((lon * 180) / Math.PI, (lat * 180) / Math.PI, world.manifests.get('countries')?.sights ?? []);
      if (sight) rows.push(['Sight', sight]);
    }
    if (view.deposits && atPresent()) {
      const political = world.manifests.get('countries');
      const deposit = depositNear((lon * 180) / Math.PI, (lat * 180) / Math.PI, political?.deposits ?? [], political?.countries ?? []);
      if (deposit) rows.push(['Deposit', deposit]);
    }
    if (probeData.people && height >= 0) {
      const density = Math.max(0, sampleScalar(probeData.people, lon, lat));
      rows.push(['People', `${density >= 10 ? formatWhole(density) : density.toFixed(density >= 1 ? 1 : 2)} per km²`]);
    }
    if (probeData.plate) {
      const id = sampleCategory(probeData.plate, lon, lat);
      const plate = world.manifests.get(probeData.plateStage)?.plates?.find((p) => p.id === id);
      rows.push(['Plate', plate ? `${id} · ${plate.continental ? 'continental' : 'oceanic'}` : String(id)]);
    }
    probe.show(lon, lat, rows, !hovered);
    // The year at this place, while the world on screen is the finished one.
    const chart = frameIndex === null ? probeChart(lon / RAD, lat / RAD) : null;
    if (chart === null) probe.setChart('', null);
    else if (chart) probe.setChart(`${chart.lon},${chart.lat}`, climateChartSVG(chart), chartCaption(chart));
  }

  let probeQueued = false;
  const queueProbe = () => {
    if (probeQueued) return;
    probeQueued = true;
    requestAnimationFrame(() => {
      probeQueued = false;
      readProbe();
    });
  };
  canvas.addEventListener('pointermove', (e) => {
    pointer = e.pointerType === 'touch' ? null : { x: e.offsetX, y: e.offsetY };
    queueProbe();
  });
  canvas.addEventListener('pointerleave', () => {
    pointer = null;
    queueProbe();
  });

  // A tap pins the spot under the finger; a tap on the pin, or on its readout, lets it go.
  let tap: { id: number; x: number; y: number; at: number } | null = null;
  let fingers = 0;
  canvas.addEventListener('pointerdown', (e) => {
    if (e.pointerType !== 'touch') return;
    fingers++;
    tap = fingers === 1 ? { id: e.pointerId, x: e.clientX, y: e.clientY, at: e.timeStamp } : null;
  });
  const liftFinger = (e: PointerEvent) => {
    if (e.pointerType !== 'touch') return;
    fingers = Math.max(0, fingers - 1);
    const began = tap;
    if (!began || began.id !== e.pointerId) return;
    tap = null;
    // A drag or a long press is not a tap.
    if (e.type !== 'pointerup' || e.timeStamp - began.at > 500 || Math.hypot(e.clientX - began.x, e.clientY - began.y) > 10) return;
    const box = canvas.getBoundingClientRect();
    const x = e.clientX - box.left;
    const y = e.clientY - box.top;
    if (measure.on || edit.on) {
      clickAt(x, y);
      return;
    }
    const old = pinScreen();
    const letGo = !!old && Math.hypot(old[0] - x, old[1] - y) < 28;
    dropPin();
    if (!letGo) {
      pin = pick(x, y);
      clickAt(x, y);
    }
    queueProbe();
  };
  canvas.addEventListener('pointerup', liftFinger);
  canvas.addEventListener('pointercancel', liftFinger);
  el('probe').addEventListener('click', () => {
    dropPin();
    queueProbe();
  });

  // With a mouse, a click that is not the end of a drag picks what is under it.
  let press: { x: number; y: number; at: number } | null = null;
  canvas.addEventListener('pointerdown', (e) => {
    press = e.pointerType !== 'touch' && e.button === 0 ? { x: e.clientX, y: e.clientY, at: e.timeStamp } : null;
  });
  canvas.addEventListener('pointerup', (e) => {
    const began = press;
    press = null;
    if (!began || e.pointerType === 'touch' || e.timeStamp - began.at > 700 || Math.hypot(e.clientX - began.x, e.clientY - began.y) > 5) return;
    const box = canvas.getBoundingClientRect();
    // A place the search marked has been seen by now.
    if (pinLabel) dropPin();
    clickAt(e.clientX - box.left, e.clientY - box.top);
    queueProbe();
  });

  function renderFrame(): void {
    // A glyph tile is about 22 pixels across wherever the view stands.
    uniforms.uPatternScale.value = Math.max(scaleNow(), 0.01) / 22;
    // The clouds drift on; with reduced motion they hold still.
    if (view.clouds && !reducedMotion) uniforms.uCloudTime.value = performance.now() / 1000;
    windOverlay.update();
    currentOverlay.update();
    setDashes();
    if (view.view === 'globe') globe.render(renderer);
    else map.render(renderer);
    // After the render, so the names follow the camera as it stands in this frame.
    if (view.view === 'globe') labelOverlay.update((lon, lat) => globe.screen(lon, lat, lift(lon, lat) + 0.012), globe.pixelsPerDegree(), canvas.clientWidth, canvas.clientHeight);
    else labelOverlay.update((lon, lat) => map.screen(lon, lat), map.pixelsPerDegree(), canvas.clientWidth, canvas.clientHeight, (a, b) => crossesEdge(a, b, map.lon0));
    const at = pinScreen();
    pinEl.hidden = !at;
    if (pinEl.dataset.label !== pinLabel) pinEl.dataset.label = pinLabel;
    if (at) pinEl.style.transform = `translate(${Math.round(at[0])}px, ${Math.round(at[1])}px)`;
  }
  renderer.setAnimationLoop(renderFrame);

  // ---- choosing what to draw -----------------------------------------------
  const manifest = (stage: string) => world.manifests.get(stage);
  const layerURL = (stage: string, layer: string) => api.layerURL(world.keys[stage], layer, view.textureSize);

  // ---- places: a country's card, the search, the measure tool, the night lights --
  const stageEl = el('stage');
  const scaleNow = () => (view.view === 'globe' ? globe.pixelsPerDegree() : map.pixelsPerDegree());

  const noLights = uniforms.uLights.value as THREE.Texture;
  let lamps: { key: string; roads: boolean; texture: THREE.Texture } | null = null;
  /** The lamplight of this world's night side, drawn once per world. */
  function lamplight(political: Manifest, people: Layer): THREE.Texture {
    const withRoads = roads?.key === political.key;
    if (lamps?.key !== political.key || lamps.roads !== withRoads) {
      lamps?.texture.dispose();
      const peak = Math.max(((political.stats ?? {}) as { peakDensity?: number }).peakDensity ?? 0, 1);
      const texture = lightsTexture({ people, peakDensity: peak, countries: political.countries ?? [], cities: political.cities ?? [], roads: withRoads ? roads!.data : [] });
      lamps = { key: political.key, roads: withRoads, texture };
    }
    return lamps.texture;
  }

  /** Turns the view to a place and, unless told not to, rings it and writes its name beside it. Degrees. */
  function showPlace(lonDeg: number, latDeg: number, name: string, span: number, mark = true): void {
    const w = canvas.clientWidth;
    const hgt = canvas.clientHeight;
    // An area is fitted into the view; a town is looked at from close by, or from where the view is if that is closer still.
    const scale = span > 0 ? scaleFor(span, w, hgt) : Math.max(scaleNow(), scaleFor(0, w, hgt));
    if (view.view === 'globe') globe.flyTo(lonDeg * RAD, latDeg * RAD, scale);
    else map.flyTo(lonDeg * RAD, latDeg * RAD, scale);
    if (mark) {
      pin = [lonDeg * RAD, latDeg * RAD];
      pinLabel = name;
    }
    queueProbe();
  }

  let names: { key: string; index: Found[] } | null = null;
  /** Every name on this world, or null before the countries stage has run. */
  function placeIndex(): Found[] | null {
    const political = manifest('countries');
    if (!political?.countries) return null;
    if (names?.key !== political.key) names = { key: political.key, index: buildIndex(political) };
    return names.index;
  }

  const card = new Card(el('card'), {
    goTo: (spot) => showPlace(spot.lon, spot.lat, spot.name, 0),
    openCountry: (id) => openCountry(id, true),
    close: () => closeCard(),
    rename: (what, id) => {
      const thing = namedNow()?.list.find((n) => (what === 'country' ? n.country === id : n.capitalOf === id));
      if (!thing) return;
      setEditing(true);
      if (edit.on) pickThing(thing, what === 'capital' ? [thing.lon, thing.lat] : null);
    },
  });

  /** Opens a country's card and outlines the country. fly also turns the view to it. */
  function openCountry(id: number, fly = false): void {
    // A card tells of a country of today; in an era of the past the map shows other states.
    if (!atPresent()) return closeCard();
    const political = manifest('countries');
    const facts = political?.countries ? countryFacts(id, political.countries, political.cities, political.cultures, 5, cardExtras(political)) : null;
    if (!facts) return closeCard();
    const row = political!.countries!.find((r) => r.id === id);
    card.show(facts, { country: canEdit && !!row?.key, capital: canEdit && !!row?.capitalKey }, api.flagURL(world.keys.countries, id, 72));
    // The faith most of its people hold.
    const faiths = manifest('faiths')?.faiths;
    const faith = faiths ? countryFaithText(faiths.countries[id - 1], faiths.faiths) : null;
    if (faith) card.addFacts([['Faith', faith[0], faith[1]]]);
    // What it sells and buys, where the trade is worked out.
    const trade = manifest('trade');
    if (trade?.trade && trade.goods) {
      const names = new Map(political!.countries!.map((r) => [r.id, r.name]));
      card.addFacts(tradeRows(trade.trade.countries[id - 1], trade.goods, (c) => names.get(c) ?? ''));
    }
    // The climate of its capital, once the server has read it.
    if (row) {
      void loadChart(row.lon, row.lat).then((chart) => {
        if (chart && card.country === id) card.setClimate(climateChartSVG(chart, 240, 104, `Climate at ${row.capital}`), chartCaption(chart), row.capital);
      });
    }
    // The outline is drawn from the country layer; when the shader does not hold it yet, the next redraw loads it.
    if (shown.countryLayer) uniforms.uSelected.value = id;
    else queueDisplay();
    if (fly) {
      const found = placeIndex()?.find((f) => f.country === id);
      if (found) showPlace(found.lon, found.lat, found.name, found.span, false);
    }
  }

  function closeCard(): void {
    if (card.country === null) return;
    card.hide();
    uniforms.uSelected.value = -1;
  }

  let townList: { key: string; list: Town[] } | null = null;
  function towns(): Town[] {
    const political = manifest('countries');
    if (!political?.countries) return [];
    if (townList?.key !== political.key) townList = { key: political.key, list: listTowns(political.countries, political.cities ?? []) };
    return townList.list;
  }

  const measureButton = el<HTMLButtonElement>('measure-toggle');
  const ruler = new Ruler(el('ruler'), {
    restart: () => {
      measure.ends = [];
      measure.road = null;
      paintRuler();
    },
    close: () => setMeasuring(false),
    goTo: (town) => showPlace(town.lon, town.lat, town.name, 0, false),
  });

  function paintRuler(): void {
    if (!measure.on) {
      ruler.hide();
    } else {
      const list = towns();
      const road = measure.road;
      const via = road && typeof road === 'object' && road.found ? road.via.map((site) => list[site]?.name ?? '').filter((name) => name !== '') : [];
      ruler.show(measure.ends, road, via, radiusKm());
    }
    queueOverlays();
  }

  function setMeasuring(on: boolean): void {
    if (on === measure.on) return;
    if (on && !manifest('countries')?.countries) {
      setStatus('Distances are measured between towns, and towns appear once the planet has been generated.', 'info', 8);
      return;
    }
    if (on && !atPresent()) {
      setStatus(toPresent('measure between its towns'), 'info', 8);
      return;
    }
    if (on) {
      setEditing(false);
      setRegioning(false);
      setSculpting(false);
    }
    measure.on = on;
    measure.ends = [];
    measure.road = null;
    measureButton.setAttribute('aria-pressed', String(on));
    stageEl.toggleAttribute('data-measure', on);
    if (on) {
      closeCard();
      dropPin();
    }
    paintRuler();
    queueProbe();
  }
  measureButton.addEventListener('click', () => setMeasuring(!measure.on));

  /** A click with the measure tool out: the town nearest the pointer becomes an end of the line. Degrees. */
  function measureAt(lonDeg: number, latDeg: number): void {
    // Within reach of the pointer: 40 pixels, and never more than a few degrees.
    const town = nearestTown(towns(), lonDeg, latDeg, Math.min(6, 40 / scaleNow()));
    if (!town) {
      setStatus('No town there. Pick a town, or a spot close to its ring.', 'info', 5);
      return;
    }
    if (measure.ends.length === 2) {
      measure.ends = [];
      measure.road = null;
    }
    if (measure.ends[0]?.site === town.site) return;
    measure.ends.push(town);
    if (measure.ends.length === 2) {
      const pair = measure.ends;
      measure.road = 'loading';
      api.route(world.keys.countries, pair[0].site, pair[1].site).then(
        (route) => {
          if (measure.ends !== pair) return; // other towns were picked meanwhile
          measure.road = route;
          paintRuler();
        },
        () => {
          if (measure.ends !== pair) return;
          measure.road = 'failed';
          paintRuler();
        },
      );
    }
    paintRuler();
  }

  // ---- the edit tool: names and capitals changed by hand ----------------------
  const editButton = el<HTMLButtonElement>('edit-toggle');
  /** The button is there once there are countries to edit, on a server that takes edits. */
  const syncEditButton = () => {
    editButton.hidden = !canEdit || !(edit.on || manifest('countries')?.countries);
  };

  let nameList: { key: string; list: Named[]; byKey: ReturnType<typeof thingsByKey> } | null = null;
  /** Everything on this world that has a name, or null before the countries stage has run. */
  function namedNow(): typeof nameList {
    const political = manifest('countries');
    if (!political?.countries) return null;
    if (nameList?.key !== political.key) {
      const list = namedThings(political);
      nameList = { key: political.key, list, byKey: thingsByKey(list) };
    }
    return nameList;
  }

  const editor = new Editor(el('editor'), {
    close: () => setEditing(false),
    cancel: () => pickNothing(),
    rename: (key, typed) => {
      const now = parseEdits(params.edits);
      const name = cleanName(typed);
      const generated = namedNow()?.byKey.get(key);
      if (now.names[key] === undefined) {
        // Nothing typed, or the name it has: there is nothing to change.
        if (name === '' || name === generated?.name) return pickNothing();
        if (generated) edit.before[key] = generated.name;
      }
      commitEdits(rename(now, key, name));
    },
    newCapital: (lon, lat) => commitEdits(addCapital(parseEdits(params.edits), lon, lat)),
    moveCapital: (id, lon, lat) => {
      const row = manifest('countries')?.countries?.find((r) => r.id === id);
      if (row) commitEdits(moveCapital(parseEdits(params.edits), row, lon, lat));
    },
    pickCountry: (id) => {
      const thing = namedNow()?.list.find((n) => n.country === id);
      if (thing) pickThing(thing, null);
    },
    apply: (next) => commitEdits(next),
  });

  function paintEditor(): void {
    if (!edit.on) return editor.hide();
    const political = manifest('countries');
    const text = String(params.edits ?? '');
    // While the countries are drawn again there is no table to read names from: the list stays as it was worded.
    if (political?.countries || edit.linesFor !== text) {
      edit.lines = describeEdits(parseEdits(text), { things: namedNow()?.byKey, capitals: political?.countries, before: edit.before });
      edit.linesFor = text;
    }
    editor.show({ target: edit.target, lines: edit.lines, busy: !!job || starting });
  }

  function pickNothing(): void {
    if (edit.target) dropPin();
    edit.target = null;
    paintEditor();
    queueProbe();
  }

  /** Picks a named thing for renaming. spot, in degrees, is ringed. */
  function pickThing(thing: Named, spot: [number, number] | null): void {
    edit.target = { type: 'thing', key: thing.key, kind: thing.kind, name: thing.name };
    dropPin();
    if (spot) pin = [spot[0] * RAD, spot[1] * RAD];
    paintEditor();
    queueProbe();
  }

  function setEditing(on: boolean): void {
    if (on === edit.on) return;
    if (on && !canEdit) return;
    if (on && !manifest('countries')?.countries) {
      setStatus('Names and capitals can be edited once the planet has been generated.', 'info', 8);
      return;
    }
    if (on && !atPresent()) {
      setStatus(toPresent('edit its names and capitals'), 'info', 8);
      return;
    }
    if (on) {
      setMeasuring(false);
      setRegioning(false);
      setSculpting(false);
    }
    if (edit.target) dropPin();
    edit.on = on;
    edit.target = null;
    editButton.setAttribute('aria-pressed', String(on));
    stageEl.toggleAttribute('data-edit', on);
    if (on) {
      closeCard();
      dropPin();
    }
    syncEditButton();
    paintEditor();
    queueOverlays();
    queueProbe();
  }
  editButton.addEventListener('click', () => setEditing(!edit.on));

  /** Writes the edits into the recipe and the address, and draws the countries again at once. */
  function commitEdits(next: Edits): void {
    if (job || starting) return;
    const text = serialiseEdits(next);
    if (text === params.edits) return pickNothing();
    params.edits = text;
    for (const key of Object.keys(edit.before)) if (next.names[key] === undefined) delete edit.before[key];
    history.replaceState(null, '', recipeURL(location.pathname, params, defaults));
    syncChrome();
    const run = generate();
    pickNothing();
    // If the run could not start, the buttons come back.
    void run.then(() => paintEditor());
  }

  /** After the settings were replaced from outside: what was picked and remembered belongs to the edits that were there. */
  function editsReplaced(): void {
    edit.before = {};
    edit.linesFor = null;
    if (edit.target) dropPin();
    edit.target = null;
    paintEditor();
  }

  /** Hand edits name the things of one world: under another seed they mean nothing. */
  function dropEdits(): void {
    if (typeof params.edits === 'string' && params.edits !== '') {
      params.edits = '';
      setStatus('The hand edits belonged to the old seed and were dropped.', 'info', 7);
    }
    editsReplaced();
  }

  /** A click with the edit tool out: the nearest name or town within reach, else the land under the pointer. Degrees. */
  function editAt(lonDeg: number, latDeg: number): void {
    const political = manifest('countries');
    const things = namedNow();
    if (!atPresent()) {
      setStatus(toPresent('edit its names and capitals'), 'info', 5);
      return;
    }
    if (!political?.countries || !things) {
      setStatus('The countries are not drawn yet. Wait for them, or press Generate.', 'info', 5);
      return;
    }
    // The same reach as the measure tool: 40 pixels, and never more than a few degrees.
    const scale = scaleNow();
    const hit = namedNear(things.list, lonDeg, latDeg, Math.min(6, 40 / scale), (n) => {
      // Only what is drawn can be clicked: a town always, the rest by its switch and at the scale its name shows from.
      if (n.label === 'capital' || n.label === 'city') return true;
      const on = n.label === 'sight' ? view.sights : n.label === 'deposit' ? view.deposits : view.names;
      return on && labelShows(n.label!, scale, n.extent, n.major);
    });
    if (hit) return pickThing(hit.thing, [hit.lon, hit.lat]);

    const lon = lonDeg * RAD;
    const lat = latDeg * RAD;
    const layer = probeData.country;
    const id = layer ? sampleCategory(layer, lon, lat) : -1;
    const dry = layer ? id > COUNTRY_WATER : !!shown.elevation && sampleScalar(shown.elevation, lon, lat) >= shown.sea;
    if (!dry) {
      setStatus('That is water. Click land, a name or a town.', 'info', 5);
      return pickNothing();
    }
    const row = id === COUNTRY_UNCLAIMED ? undefined : political.countries.find((r) => r.id === id);
    edit.target = { type: 'land', lon: lonDeg, lat: latDeg, country: row ? { id: row.id, name: row.name, canRename: !!row.key } : null };
    dropPin();
    pin = [lon, lat];
    paintEditor();
    queueProbe();
  }

  // ---- the regional zoom: a square of the planet worked out again at finer detail ----
  const regionButton = el<HTMLButtonElement>('region-toggle');
  const regionPanel = new RegionPanel(el('region-tool'), {
    close: () => setRegioning(false),
    change: (sizeKm, size) => {
      regionTool.sizeKm = sizeKm;
      regionTool.size = size;
      regionTool.error = '';
      paintRegionTool();
    },
    zoom: () => void zoomIntoRegion(),
    cancel: () => {
      regionTool.busy?.abort();
      regionTool.busy = null;
      paintRegionTool();
    },
  });
  const regionView = new RegionView(el('region-view'), {
    close: () => closeRegionView(),
    status: setStatus,
    download,
  });

  /** How far apart the cells of the world on screen lie, km. */
  const worldKm = () => worldCellKm(manifest('erosion')?.level ?? 8, radiusKm());

  /** The size picked, held to what this planet allows. */
  function regionSizeKm(): number {
    const sizes = regionSizes(radiusKm());
    const want = regionTool.sizeKm;
    return sizes.includes(want) ? want : sizes.reduce((best, km) => (Math.abs(km - want) < Math.abs(best - want) ? km : best), sizes[0]);
  }

  function paintRegionTool(): void {
    if (!regionTool.on) regionPanel.hide();
    else
      regionPanel.show({
        centre: regionTool.centre,
        sizeKm: regionSizeKm(),
        size: regionTool.size,
        radiusKm: radiusKm(),
        worldKm: worldKm(),
        busy: !!regionTool.busy,
        error: regionTool.error,
      });
    queueOverlays();
  }

  function setRegioning(on: boolean): void {
    if (on === regionTool.on) return;
    if (on && !(manifest('biomes') && world.keys.biomes)) {
      setStatus('A region is worked out from the finished world. Generate the planet through its biomes first.', 'info', 8);
      return;
    }
    if (on && !atPresent()) {
      setStatus(toPresent('zoom in on a region'), 'info', 8);
      return;
    }
    if (on) {
      setMeasuring(false);
      setEditing(false);
      setSculpting(false);
      closeCard();
      dropPin();
    } else {
      regionTool.busy?.abort();
      regionTool.busy = null;
    }
    regionTool.on = on;
    regionTool.error = '';
    regionButton.setAttribute('aria-pressed', String(on));
    stageEl.toggleAttribute('data-region', on);
    paintRegionTool();
    queueProbe();
  }
  regionButton.addEventListener('click', () => setRegioning(!regionTool.on));

  /** A click with the regional zoom out: the square moves there. Degrees. */
  function regionAt(lonDeg: number, latDeg: number): void {
    if (regionTool.busy) return;
    regionTool.centre = [lonDeg, latDeg];
    regionTool.error = '';
    paintRegionTool();
  }

  async function zoomIntoRegion(): Promise<void> {
    const centre = regionTool.centre;
    const key = world.keys.biomes;
    if (!centre || !key || regionTool.busy) return;
    const abort = new AbortController();
    regionTool.busy = abort;
    regionTool.error = '';
    paintRegionTool();
    try {
      const data = await api.region(key, centre[0], centre[1], regionSizeKm(), regionTool.size, abort.signal);
      if (regionTool.busy !== abort) return;
      regionView.open(data);
      stageEl.toggleAttribute('data-region-open', true);
    } catch (err) {
      if (!abort.signal.aborted) regionTool.error = err instanceof Error ? err.message : String(err);
    } finally {
      if (regionTool.busy === abort) regionTool.busy = null;
      paintRegionTool();
    }
  }

  function closeRegionView(): void {
    regionView.close();
    stageEl.removeAttribute('data-region-open');
    canvas.focus({ preventScroll: true });
  }

  /** A click or a tap on the planet, in canvas pixels: a town for the measure tool, a name or a spot for the edit tool, else the country under it. */
  // ---- the Sculpt tool: a sketch of the land, and strokes that shape the ground ----
  const sculptButton = el<HTMLButtonElement>('sculpt-toggle');
  const sculptPanel = new SculptPanel(el('sculpt-tool'), {
    close: () => setSculpting(false),
    tool: (tool) => {
      sculpt.tool = tool;
      if (tool !== 'land' && tool !== 'sea') sculpt.strength = STRENGTH[tool];
      paintSculptTool();
    },
    size: (deg) => {
      sculpt.size = deg;
    },
    strength: (m) => {
      sculpt.strength = m;
    },
    copyWorld: () => {
      const height = shown.elevation;
      if (!height) return;
      const sea = shown.sea;
      sculpt.sketch.copy((lon, lat) => sampleScalar(height, lon * RAD, lat * RAD) > sea);
      commitSculpt();
    },
    clearSketch: () => {
      sculpt.sketch = new Sketch();
      commitSculpt();
    },
    undoStroke: () => {
      sculpt.strokes.pop();
      commitSculpt();
    },
    clearStrokes: () => {
      sculpt.strokes = [];
      commitSculpt();
    },
  });

  function paintSculptTool(): void {
    if (!sculpt.on) sculptPanel.hide();
    else
      sculptPanel.show({
        tool: sculpt.tool,
        size: sculpt.size,
        strength: sculpt.strength,
        landFrac: sculpt.sketch.empty ? null : sculpt.sketch.landFrac(),
        strokes: sculpt.strokes.length,
        canCopy: !!shown.elevation,
        pending: pipeline.groupStatus('surface') === 'changed',
      });
    queueOverlays();
  }

  function setSculpting(on: boolean): void {
    if (on === sculpt.on) return;
    if (on) {
      setMeasuring(false);
      setEditing(false);
      setRegioning(false);
      closeCard();
      dropPin();
      // What the recipe holds now: a reset or a new world may have changed it.
      sculpt.sketch = Sketch.parse(String(params.sketch ?? ''));
      sculpt.strokes = parseStrokes(String(params.brushes ?? ''));
    }
    sculpt.on = on;
    sculpt.drawing = null;
    sculptButton.setAttribute('aria-pressed', String(on));
    stageEl.toggleAttribute('data-sculpt', on);
    paintSculptTool();
  }
  sculptButton.addEventListener('click', () => setSculpting(!sculpt.on));

  /** Writes what is drawn into the recipe and the address; Generate grows the world from it. */
  function commitSculpt(): void {
    const sketch = sculpt.sketch.text();
    const brushes = strokesText(sculpt.strokes);
    if (sketch !== params.sketch || brushes !== params.brushes) {
      params.sketch = sketch;
      params.brushes = brushes;
      importId = null;
      history.replaceState(null, '', recipeURL(location.pathname, params, defaults));
      syncChrome();
      queuePlan();
    }
    paintSculptTool();
  }

  /** One step of a drag with the Sculpt tool, at canvas pixels. */
  function sculptAt(x: number, y: number): void {
    const d = sculpt.drawing;
    const at = pick(x, y);
    if (!d || !at) return;
    const lon = at[0] / RAD;
    const lat = at[1] / RAD;
    if (sculpt.tool === 'land' || sculpt.tool === 'sea') {
      // Paint along the way from the last point, so a fast drag leaves no gaps.
      const from = d.last ?? [lon, lat];
      const steps = Math.max(1, Math.ceil(arcDeg(from[0], from[1], lon, lat) / Math.max(1, sculpt.size / 2)));
      let changed = false;
      for (let k = 1; k <= steps; k++) {
        const t = k / steps;
        changed = sculpt.sketch.paint(from[0] + (lon - from[0]) * t, from[1] + (lat - from[1]) * t, sculpt.size, sculpt.tool === 'land') || changed;
      }
      d.last = [lon, lat];
      if (changed) queueOverlays();
      return;
    }
    d.stroke ??= { k: sculpt.tool, r: sculpt.size / 2, s: sculpt.strength, p: [] };
    if (d.stroke.p.length < 400 && extend(d.stroke, lon, lat)) queueOverlays();
  }

  // A drag with the Sculpt tool out draws, rather than turning the planet:
  // caught on the way down, before the globe or the map hear of it. Hold
  // Shift (or use two fingers) to turn the planet as usual.
  canvas.parentElement!.addEventListener(
    'pointerdown',
    (e) => {
      if (!sculpt.on || e.target !== canvas || e.shiftKey || e.button !== 0 || sculpt.drawing) return;
      if (job || starting) {
        setStatus('Wait for the planet to finish before sculpting it.', 'info', 5);
        return;
      }
      e.stopPropagation();
      e.preventDefault();
      try {
        canvas.setPointerCapture(e.pointerId);
      } catch {
        // A pointer the browser no longer tracks: the drag still draws while it stays over the planet.
      }
      sculpt.drawing = { id: e.pointerId, stroke: null, last: null };
      const box = canvas.getBoundingClientRect();
      sculptAt(e.clientX - box.left, e.clientY - box.top);
    },
    { capture: true },
  );
  canvas.addEventListener('pointermove', (e) => {
    if (sculpt.drawing?.id !== e.pointerId) return;
    const box = canvas.getBoundingClientRect();
    sculptAt(e.clientX - box.left, e.clientY - box.top);
  });
  const endSculpt = (e: PointerEvent) => {
    const d = sculpt.drawing;
    if (d?.id !== e.pointerId) return;
    sculpt.drawing = null;
    if (d.stroke) sculpt.strokes.push(d.stroke);
    commitSculpt();
  };
  canvas.addEventListener('pointerup', endSculpt);
  canvas.addEventListener('pointercancel', endSculpt);

  function clickAt(x: number, y: number): void {
    const at = pick(x, y);
    if (regionTool.on) {
      if (at) regionAt(at[0] / RAD, at[1] / RAD);
      return;
    }
    if (measure.on) {
      if (at) measureAt(at[0] / RAD, at[1] / RAD);
      return;
    }
    if (edit.on) {
      if (at) editAt(at[0] / RAD, at[1] / RAD);
      return;
    }
    const layer = probeData.country;
    if (!at || !layer || !atPresent()) return closeCard();
    const id = sampleCategory(layer, at[0], at[1]);
    if (id <= COUNTRY_WATER || id === COUNTRY_UNCLAIMED) closeCard();
    else openCountry(id);
  }

  /** A new world has other countries and other towns: what was picked on the old one is let go. */
  function forgetPlaces(): void {
    closeCard();
    if (pinLabel) dropPin();
    shown.countryLayer = false;
    uniforms.uSelected.value = -1;
    measure.ends = [];
    measure.road = null;
    if (measure.on) paintRuler();
    if (edit.target) pickNothing();
  }

  const finder = new Finder(el('finder'), {
    search: (typed) => {
      const index = placeIndex();
      return index && search(index, typed);
    },
    go: (found) => {
      if (found.country !== undefined && !measure.on) {
        // A country is marked by its outline and its card, not by a ring.
        dropPin();
        openCountry(found.country);
        showPlace(found.lon, found.lat, found.name, found.span, false);
      } else {
        showPlace(found.lon, found.lat, found.name, found.span);
      }
    },
  });
  el('find').addEventListener('click', () => (finder.isOpen ? finder.close() : finder.open()));

  /** Sea level for a live drift frame the server sent no level with: the height that leaves the target land share above water. */
  function estimateSea(layer: Layer): number {
    const bins = new Float64Array(700);
    let total = 0;
    const values = layer.values!;
    for (let y = 0; y < layer.height; y++) {
      const weight = Math.cos(((y + 0.5) / layer.height - 0.5) * Math.PI);
      for (let x = 0; x < layer.width; x += 2) {
        const b = Math.max(0, Math.min(699, Math.floor((values[y * layer.width + x] + 8000) / 20)));
        bins[b] += weight;
        total += weight;
      }
    }
    let acc = 0;
    const target = total * (1 - Number(params.landPct) / 100);
    for (let b = 0; b < bins.length; b++) {
      if ((acc += bins[b]) >= target) return -8000 + (b + 1) * 20;
    }
    return 0;
  }

  let displayGeneration = 0;
  let notice = ''; // the "this layer is not available" line currently shown, if any

  async function updateDisplay(): Promise<void> {
    const generation = ++displayGeneration;
    // The month scrubber is there while this world's final climate has months, and the star follows the month.
    toolbar.setMonths(manifest('climate')?.months === MONTHS);
    applySun();
    const radius = radiusKm();
    const driftFrames = manifest('drift')?.frames;
    const frameCount = driftFrames ? driftFrames.count : world.liveMyr.length;
    const scrubbing = frameIndex !== null && world.keys.drift !== undefined && frameIndex < frameCount;
    // The history on the timeline: an era of the past is drawn from its own layer, and today in the history's colours.
    const history = timelineMode === 'history' && !scrubbing ? historyNow() : undefined;
    const era = history ? eraAt(history, eraIndex) : null;
    const eraURL = history && era !== null ? layerURL('history', eraLayer(era)) : null;

    let source = '';
    let elevationURL: string;
    let normalURL: string | null = null;
    let maskURL: string | null = null;
    let sea = Number.NaN;
    if (scrubbing) {
      source = 'frame';
      elevationURL = api.frameURL(world.keys.drift, frameIndex!, 'elevation');
      if (driftFrames) sea = driftFrames.seaLevel[frameIndex!];
      else sea = world.liveSea[frameIndex!] ?? Number.NaN;
    } else {
      source = ['erosion', 'surface', 'drift', 'plates', 'supercontinent'].find((s) => manifest(s)) ?? '';
      if (!source) return;
      elevationURL = layerURL(source, 'elevation');
      normalURL = layerURL(source, 'normals');
      if (source === 'erosion') sea = manifest('erosion')!.seaLevel ?? 0;
      else if (source === 'surface') sea = manifest('sealevel')?.seaLevel ?? manifest('drift')?.seaLevel ?? Number.NaN;
      else if (source === 'drift') sea = manifest('drift')!.seaLevel ?? Number.NaN;
      if (source === 'erosion' && manifest('hydrology')) maskURL = layerURL('hydrology', 'mask');
    }

    // The layer drawn on top of the terrain.
    const climate = manifest('climate') ? 'climate' : manifest('climate1') ? 'climate1' : '';
    const tectonic = manifest('drift') ? 'drift' : manifest('plates') ? 'plates' : '';
    const season = view.season;
    // A drift frame has no climate, and so no months.
    const month = scrubbing ? null : monthNow();
    let snow = false;
    let mode: number = Mode.terrain;
    let dataURL: string | null = null;
    let dataInfo = { min: 0, max: 1, log: false };
    let catURL: string | null = null;
    let windURL: string | null = null;
    let currentURL: string | null = null;
    let palette: Map<number, RGBA> | null = null;
    // The glyph laid over each category id, with Patterns on.
    let glyphs: Map<number, number> | null = null;
    const safe = view.palette === 'cvd';
    /** The key's glyph for an entry: only shown with Patterns on. */
    const keyGlyph = (g: number | undefined) => (view.patterns && g !== undefined && g >= 0 ? g : undefined);
    let missing = '';
    let landOnly = false;
    const frameOnly = 'Drift frames only show terrain, plates and crust type. Move the timeline to “Finished world” to see this layer.';
    // Called once the textures are in: some legends count what the layer holds.
    let drawLegend: (cat: Layer | null, elevation: Layer, sea: number) => void = () => legend.hide();

    switch (view.layer) {
      case 'terrain': {
        if (month !== null) {
          // The month's temperature says where the snow lies and where the sea is frozen over.
          snow = true;
          dataURL = layerURL('climate', monthLayer('temperature', month));
          dataInfo = { min: -80, max: 80, log: false };
        }
        // How much of the planet is land: exactly land %, unless the sea level was held from the start.
        const landPct = (manifest(source === 'surface' ? 'sealevel' : source)?.stats as { landPct?: number } | undefined)?.landPct;
        const land = landPct === undefined ? '' : ` · ${landPct.toFixed(1)}% land`;
        const title = month === null ? `Height above sea level${land}` : `Height above sea level · snow and sea ice of month ${month + 1}`;
        drawLegend = () =>
          // Colour stops sit where landColor() in shading.glsl puts them, on a 0 to 6 km scale.
          legend.ramp(title, ['#547f45 0%', '#80994f 5%', '#bdb370 15%', '#a1825e 30%', '#85706a 53%', '#dbdbdb 80%', '#f7f7f7 100%'], ['coast', '2 km', '4 km', '6 km']);
        break;
      }
      case 'biomes': {
        const biomes = manifest('biomes')?.biomes;
        if (!biomes || scrubbing) {
          missing = scrubbing ? frameOnly : 'Biomes appear once generation has finished.';
          break;
        }
        mode = Mode.biome;
        catURL = layerURL('biomes', 'biome');
        const biomeColour = (b: { name: string; color: string }) => (safe ? cvdBiome(b.name, b.color) : b.color);
        palette = new Map(biomes.map((b) => [b.id, [...hexToRGB(biomeColour(b)), /ocean|shelf/i.test(b.name) ? 0 : 255] as RGBA]));
        glyphs = new Map(biomes.map((b) => [b.id, biomePattern(b.name)]));
        const share = (manifest('biomes')?.stats?.sharePct ?? {}) as Record<string, number>;
        drawLegend = () =>
          legend.swatches(
            'Biomes',
            biomes
              .filter((b) => share[b.name] !== undefined)
              .map((b) => ({ id: b.id, name: b.name, color: biomeColour(b), note: `${share[b.name].toFixed(1)}%`, pattern: keyGlyph(biomePattern(b.name)) })),
          );
        break;
      }
      case 'habitability':
      case 'limit': {
        const habitability = manifest('habitability');
        if (!habitability || scrubbing) {
          missing = scrubbing ? frameOnly : 'Habitability appears once generation has finished.';
          break;
        }
        // The limit layer also tells the score layer where there is no score to draw.
        catURL = layerURL('habitability', 'limit');
        if (view.layer === 'habitability') {
          mode = Mode.habitability;
          dataURL = layerURL('habitability', 'habitability');
          dataInfo = { min: 0, max: 1, log: false };
          // The stops of habitabilityColor() in shading.glsl.
          drawLegend = () => legend.ramp('Habitability · grey has no score', ['#1c1714', '#4a2b17', '#8c4f1c', '#d68a2b', '#ffd67a'], ['0 · poor', '0.5', '1 · good']);
        } else {
          mode = Mode.category;
          const limitColour = (l: (typeof LIMITS)[number]) => (safe ? CVD_LIMITS[l.key] : l.color);
          palette = new Map([...LIMITS.map((l) => [l.id, opaque(limitColour(l))] as [number, RGBA]), [UNSCORED.id, opaque(UNSCORED.color)]]);
          glyphs = new Map(LIMITS.map((l) => [l.id, LIMIT_PATTERNS[l.key]]));
          const share = (habitability.stats?.limitedByPct ?? {}) as Record<string, number>;
          drawLegend = () =>
            legend.swatches('What holds each place back', [
              ...LIMITS.map((l) => ({
                id: l.id,
                name: l.name,
                color: limitColour(l),
                note: share[l.key] === undefined ? undefined : `${share[l.key].toFixed(1)}%`,
                pattern: keyGlyph(LIMIT_PATTERNS[l.key]),
              })),
              UNSCORED,
            ]);
        }
        break;
      }
      case 'countries': {
        const countries = manifest('countries');
        if (!countries?.countries || scrubbing) {
          missing = scrubbing ? frameOnly : 'Countries appear once generation has finished.';
          break;
        }
        mode = Mode.category;
        if (history && era !== null) {
          // The states of an era, in the colours they keep through the whole history.
          catURL = eraURL;
          palette = new Map([...eraPalette(history, era)].map(([id, rgb]) => [id, [...rgb, 255] as RGBA]));
          const when = yearsAgo(history.eras[era].yearsAgo);
          const flags = eraFlags(history, era).map((f) => ({ name: f.name, url: api.flagURL(world.keys.history, f.id, 54) }));
          drawLegend = () => legend.summary(`States · ${when}`, eraLegend(history, era), flags);
          break;
        }
        catURL = layerURL('countries', 'country');
        // Water and unclaimed land stay out of the palette, so they draw as muted terrain.
        // Replaying the history, today's countries take the colours the history gave them, so a state keeps its colour to the end.
        const colours = history ? presentPalette(history) : null;
        palette = new Map(countries.countries.map((c) => [c.id, [...(colours?.get(c.id) ?? countryColor(c.color)), 255] as RGBA]));
        const stats = (countries.stats ?? {}) as Parameters<typeof countriesLegend>[0];
        // The flags of the most populous countries.
        const flags = [...countries.countries]
          .sort((a, b) => b.population - a.population)
          .slice(0, 8)
          .map((c) => ({ name: c.name, url: api.flagURL(world.keys.countries, c.id, 54) }));
        drawLegend = () => legend.summary('Countries', countriesLegend(stats), flags);
        break;
      }
      case 'religion': {
        const data = manifest('faiths')?.faiths;
        if (!data?.steps.length || scrubbing) {
          missing = scrubbing ? frameOnly : 'Faiths appear once generation has finished.';
          break;
        }
        mode = Mode.category;
        const step = faithStep(data, era);
        catURL = layerURL('faiths', faithLayer(step));
        // Water and land no faith has reached stay out of the palette, so they draw as muted terrain.
        palette = new Map(data.faiths.map((f) => [f.id, [...faithColor(f.id, data.faiths), 255] as RGBA]));
        glyphs = new Map(data.faiths.map((f) => [f.id, cyclePattern(f.root)]));
        const when = yearsAgo(data.steps[step].yearsAgo);
        drawLegend = () =>
          legend.swatches(
            `Faiths · ${when}`,
            faithLegend(data, step).map((item) => ({ ...item, pattern: keyGlyph(glyphs!.get(item.id)) })),
          );
        break;
      }
      case 'culture': {
        const cultures = manifest('countries')?.cultures;
        if (!cultures?.length || scrubbing) {
          missing = scrubbing ? frameOnly : 'Cultures appear once generation has finished.';
          break;
        }
        mode = Mode.category;
        catURL = layerURL('countries', 'culture');
        // Water and land no people lives on stay out of the palette, so they draw as muted terrain.
        palette = new Map(cultures.map((c) => [c.id, [...cultureColor(c.id), 255] as RGBA]));
        glyphs = new Map(cultures.map((c) => [c.id, cyclePattern(c.id)]));
        const all = cultures.reduce((sum, c) => sum + c.speakers, 0) || 1;
        drawLegend = () =>
          legend.swatches(
            'Cultures and their languages · share of the people',
            cultures.map((c) => ({ id: c.id, name: c.name, color: toHex(cultureColor(c.id)), note: `${((100 * c.speakers) / all).toFixed(1)}%`, pattern: keyGlyph(cyclePattern(c.id)) })),
          );
        break;
      }
      case 'population': {
        const countries = manifest('countries');
        if (!countries?.layers.some((l) => l.name === 'population') || scrubbing) {
          missing = scrubbing ? frameOnly : 'Population appears once generation has finished.';
          break;
        }
        mode = Mode.population;
        dataURL = layerURL('countries', 'population');
        dataInfo = { min: 0, max: 4, log: true };
        const stats = (countries.stats ?? {}) as { population?: number; peakDensity?: number };
        const peak = Math.max(stats.peakDensity ?? 0, 1);
        uniforms.uRange.value.set(0, peak);
        // The scale is logarithmic: its middle is the square root of its top.
        const middle = Math.sqrt(1 + peak) - 1;
        const perKm2 = (v: number) => (v >= 10 ? formatWhole(v) : v.toFixed(1));
        drawLegend = () =>
          legend.ramp(`People per km² · ${formatPeople(stats.population ?? 0)} in all`, ['#1a1729', '#4d2161', '#9e336b', '#eb7845', '#ffe699'], ['0', perKm2(middle), perKm2(peak)]);
        break;
      }
      case 'resources': {
        const resources = manifest('resources');
        const kinds = resources?.resources;
        if (!kinds || scrubbing) {
          missing = scrubbing ? frameOnly : 'Resources appear once generation has finished.';
          break;
        }
        mode = Mode.category;
        catURL = layerURL('resources', 'resource');
        // Water and land with nothing to speak of (id 0) stay out of the palette, so they draw as muted terrain.
        const shown = safe ? kinds.map((k) => ({ ...k, color: CVD_RESOURCES[k.key] ?? k.color })) : kinds;
        palette = new Map(shown.filter((k) => k.id > 0).map((k) => [k.id, opaque(k.color)]));
        glyphs = new Map(shown.map((k) => [k.id, RESOURCE_PATTERNS[k.key] ?? -1]));
        const share = (resources.stats?.sharePct ?? {}) as Record<string, number>;
        drawLegend = () =>
          legend.swatches(
            'Resources · share of the land',
            resourceLegend(shown, share).map((item) => ({ ...item, pattern: keyGlyph(glyphs!.get(item.id)) })),
          );
        break;
      }
      case 'hazards':
      case 'ecosystems': {
        const nature = manifest('nature');
        const hazards = view.layer === 'hazards';
        const defs = hazards ? nature?.hazards : nature?.ecosystems;
        if (!defs || scrubbing) {
          missing = scrubbing ? frameOnly : 'Hazards and ecosystems appear once generation has finished.';
          break;
        }
        mode = Mode.category;
        catURL = layerURL('nature', hazards ? 'hazard' : 'ecosystem');
        const safeColours = safe ? (hazards ? CVD_HAZARDS : CVD_ECOSYSTEMS) : null;
        const patterns = hazards ? HAZARD_PATTERNS : ECO_PATTERNS;
        const items = natureLegend(defs, ((nature!.stats?.[hazards ? 'hazardPct' : 'ecoPct'] ?? {}) as Record<string, number>), safeColours);
        palette = new Map(items.map((d) => [d.id, opaque(d.color)]));
        glyphs = new Map(defs.map((d) => [d.id, patterns[d.key] ?? -1]));
        drawLegend = () =>
          legend.swatches(
            hazards ? 'Natural hazards · share of the land' : 'Ecosystems · share of the globe',
            items.map((item) => ({ ...item, pattern: keyGlyph(glyphs!.get(item.id)) })),
          );
        break;
      }
      case 'koppen': {
        const zones = climate ? manifest(climate)?.koppen : undefined;
        if (!zones || scrubbing) {
          missing = scrubbing ? frameOnly : 'Climate zones appear once generation reaches the climate stage.';
          break;
        }
        mode = Mode.biome;
        landOnly = true;
        catURL = layerURL(climate, 'koppen');
        const zoneColour = (z: { code: string; color: string }) => (safe ? cvdKoppen(z.code, z.color) : z.color);
        palette = new Map(zones.map((z) => [z.id, opaque(zoneColour(z))]));
        glyphs = new Map(zones.map((z) => [z.id, koppenPattern(z.code)]));
        drawLegend = (cat, elevation, sea) => {
          // Only the zones that cover at least half a percent of this world's land, with their share.
          const share = cat ? landShares(cat, elevation, sea) : new Map<number, number>();
          legend.swatches(
            'Climate zones (Köppen)',
            zones
              .filter((z) => (share.get(z.id) ?? 0) >= 0.5)
              .map((z) => ({ id: z.id, name: `${z.code} · ${z.name}`, color: zoneColour(z), note: `${share.get(z.id)!.toFixed(1)}%`, pattern: keyGlyph(koppenPattern(z.code)) })),
          );
        };
        break;
      }
      case 'ice': {
        if (!climate || scrubbing) {
          missing = scrubbing ? frameOnly : 'Ice sheets appear once generation reaches the climate stage.';
          break;
        }
        mode = Mode.ice;
        dataURL = layerURL(climate, 'ice');
        dataInfo = { min: 0, max: 4000, log: false };
        uniforms.uRange.value.set(0, 3000);
        const icePct = (manifest(climate)?.stats as { icePct?: number } | undefined)?.icePct ?? 0;
        drawLegend = () => legend.ramp(`Ice sheets · ${icePct.toFixed(1)}% of the land`, ['#94c7ed', '#ffffff'], ['thin', '1.5 km', '3 km thick']);
        break;
      }
      case 'temperature':
      case 'precipitation': {
        if (!climate || scrubbing) {
          missing = scrubbing ? frameOnly : 'Climate appears once generation reaches the climate stage.';
          break;
        }
        const temp = view.layer === 'temperature';
        mode = temp ? Mode.temperature : Mode.precipitation;
        if (month !== null) {
          // One month. Its rain is in mm per month, drawn on the yearly colour scale.
          dataURL = layerURL(climate, monthLayer(temp ? 'temperature' : 'precipitation', month));
          dataInfo = temp ? { min: -80, max: 80, log: false } : { min: 0, max: 2000, log: false };
          uniforms.uDataScale.value = temp ? 1 : MONTH_RAIN_SCALE;
        } else {
          const suffix = season === 'annual' ? (temp ? 'Mean' : 'Annual') : season;
          dataURL = layerURL(climate, view.layer + suffix);
          dataInfo = temp ? { min: -80, max: 80, log: false } : { min: 0, max: 8000, log: false };
          uniforms.uDataScale.value = !temp && season !== 'annual' ? 2 : 1;
        }
        const inMonth = month === null ? '' : ` in month ${month + 1}`;
        drawLegend = temp
          ? () => legend.ramp(`Temperature${inMonth}`, RAMPS.temperature[view.palette], ['−40 °C', '0 °C', '40 °C'])
          : () =>
              legend.ramp(
                month === null ? 'Rain and snow, per year' : `Rain and snow${inMonth}`,
                RAMPS.precipitation[view.palette],
                month === null ? ['none', '1,000 mm', '4,000 mm'] : monthRainLabels(),
              );
        break;
      }
      case 'wind':
      case 'currents': {
        if (!climate || scrubbing) {
          missing = scrubbing ? frameOnly : 'Winds and currents appear once generation reaches the climate stage.';
          break;
        }
        mode = Mode.flow;
        drawLegend = () =>
          legend.ramp(view.layer === 'wind' ? 'Wind speed' : 'Current strength', ['#1a2138', '#265c94', '#4dadb3', '#eddb80', '#fafaf2'], ['calm', view.layer === 'wind' ? '20 m/s' : 'strong']);
        break;
      }
      case 'age': {
        if (!tectonic || scrubbing) {
          missing = scrubbing ? frameOnly : 'Ocean floor age appears once the plates exist.';
          break;
        }
        mode = Mode.sequential;
        dataURL = layerURL(tectonic, 'age');
        dataInfo = { min: 0, max: 200, log: false };
        uniforms.uRange.value.set(0, 180);
        drawLegend = () => legend.ramp('Ocean floor age', ['#fde8a3', '#f59e5c', '#c74d6e', '#6b2e85', '#1f174d'], ['new', '90 Myr', '180 Myr']);
        break;
      }
      default: {
        // plate, crust, boundary, orogeny
        const layer = view.layer;
        const fromFrame = scrubbing && (layer === 'plate' || layer === 'crust');
        const stage = layer === 'crust' && !tectonic && manifest('supercontinent') ? 'supercontinent' : tectonic;
        if (!fromFrame && (!stage || scrubbing)) {
          missing = scrubbing ? frameOnly : 'This layer appears once the plates exist.';
          break;
        }
        mode = Mode.category;
        catURL = fromFrame ? api.frameURL(world.keys.drift, frameIndex!, layer) : layerURL(stage, layer);
        if (layer === 'plate') {
          palette = new Map(Array.from({ length: 256 }, (_, id) => [id, [...plateColor(id), 255] as RGBA]));
        } else {
          const def = CATEGORY[layer];
          const items = def.items.map((i) => ({ ...i, color: safe ? (CVD_CATEGORY[layer]?.[i.id] ?? i.color) : i.color, pattern: keyGlyph(cyclePattern(i.id)) }));
          palette = new Map(items.map((i) => [i.id, opaque(i.color)]));
          glyphs = new Map(items.map((i) => [i.id, cyclePattern(i.id)]));
          drawLegend = () => legend.swatches(def.title, items);
        }
      }
    }

    // Moving air and water: the flow layers shade by one of them, and the Wind and Currents switches draw them over any layer.
    if (climate && !scrubbing) {
      if (view.flow || view.layer === 'wind') windURL = layerURL(climate, season === 'B' ? 'windB' : 'windA');
      if (view.currents || view.layer === 'currents') currentURL = layerURL(climate, 'current');
    }

    // Very large textures take a few seconds to render, download and decode.
    const loading = `Loading ${view.textureSize} × ${view.textureSize / 2} textures…`;
    const slow = window.setTimeout(() => {
      if (!job && generation === displayGeneration) setStatus(loading);
    }, 600);
    const loaded = () => {
      window.clearTimeout(slow);
      if (statusEl.textContent === loading) setStatus('');
    };
    try {
      // Country borders, on the Countries layer and wherever the Borders switch is on.
      const political = manifest('countries');
      const borders = bordersVisible(view.borders, view.layer, !!political?.countries, scrubbing);
      // The same layer outlines the country whose card is open. In an era of the past the borders are the era's.
      const outlined = card.country !== null && !scrubbing && !eraURL && !!political?.countries;
      const borderURL = borders || outlined ? (eraURL ?? layerURL('countries', 'country')) : null;
      // The night side is lit from where the people live, which is where they live today.
      const lit = view.night && !scrubbing && !eraURL && !!political?.layers.some((l) => l.name === 'population');
      const peopleURL = lit ? api.layerURL(world.keys.countries, 'population', 2048) : null;
      // Clouds: the rain of the month picked (or the year's), and the wind of its half-year.
      const cloudy = view.clouds && !!climate && !scrubbing;
      const cloudMonth = month;
      const cloudHalf = cloudMonth !== null ? monthSeason(cloudMonth) : season === 'B' ? 'B' : 'A';
      const cloudRainURL = cloudy ? api.layerURL(world.keys[climate], cloudMonth !== null ? monthLayer('precipitation', cloudMonth) : 'precipitationAnnual', 1024) : null;
      const cloudWindURL = cloudy ? api.layerURL(world.keys[climate], `wind${cloudHalf}`, 1024) : null;
      const [cloudRain, cloudWind] = await Promise.all([
        cloudRainURL ? store.load(cloudRainURL, { min: 0, max: cloudMonth !== null ? 2000 : 8000 }).catch(() => null) : null,
        cloudWindURL ? store.load(cloudWindURL, { min: -1, max: 1 }).catch(() => null) : null,
      ]);
      const [elevation, normal, mask, data, cat, wind, current, border, people] = await Promise.all([
        store.load(elevationURL, ELEVATION),
        normalURL ? store.load(normalURL, { min: -1, max: 1 }) : null,
        maskURL ? store.load(maskURL, { min: 0, max: 255 }) : null,
        dataURL ? store.load(dataURL, dataInfo) : null,
        catURL ? store.load(catURL, { min: 0, max: 255 }) : null,
        windURL ? store.load(windURL, { min: -1, max: 1 }) : null,
        currentURL ? store.load(currentURL, { min: -1, max: 1 }) : null,
        borderURL ? store.load(borderURL, { min: 0, max: 255 }) : null,
        peopleURL ? store.load(peopleURL, { min: 0, max: 4, log: true }) : null,
      ]);
      loaded();
      if (generation !== displayGeneration) return; // a newer request won
      if (Number.isNaN(sea)) sea = estimateSea(elevation);
      uniforms.uElev.value = elevation.texture;
      uniforms.uElevTexel.value = 1 / elevation.width;
      uniforms.uSeaLevel.value = sea;
      uniforms.uRadius.value = radius * 1000;
      uniforms.uHasNormal.value = normal ? 1 : 0;
      if (normal) uniforms.uNormal.value = normal.texture;
      uniforms.uHasMask.value = mask ? 1 : 0;
      if (mask) uniforms.uMask.value = mask.texture;
      if (data) uniforms.uData.value = data.texture;
      if (cat) uniforms.uCat.value = cat.texture;
      const shadeBy = view.layer === 'currents' ? current : wind;
      if (shadeBy) uniforms.uVec.value = shadeBy.texture;
      if (palette) {
        (uniforms.uPalette.value as THREE.Texture).dispose();
        uniforms.uPalette.value = paletteTexture(palette);
      }
      (uniforms.uPatternMap.value as THREE.Texture).dispose();
      uniforms.uPatternMap.value = patternMapTexture(glyphs ?? new Map());
      uniforms.uMode.value = mode;
      uniforms.uSnow.value = snow && data ? 1 : 0;
      uniforms.uLandOnly.value = landOnly ? 1 : 0;
      if (border) uniforms.uBorder.value = border.texture;
      uniforms.uBorders.value = border && borders ? 1 : 0;
      uniforms.uSelected.value = border && outlined ? card.country : -1;
      uniforms.uLights.value = people && political ? lamplight(political, people) : noLights;
      cloudsReady = !!cloudRain;
      if (cloudRain) {
        uniforms.uCloudRain.value = cloudRain.texture;
        // A month's rain is per month: ×12 reads it on the yearly scale.
        uniforms.uCloudRainScale.value = cloudMonth !== null ? 12 : 1;
      }
      uniforms.uCloudHasWind.value = cloudWind ? 1 : 0;
      if (cloudWind) uniforms.uCloudWind.value = cloudWind.texture;
      uniforms.uClouds.value = view.clouds && cloudsReady ? 1 : 0;
      Object.assign(shown, { elevation, sea, radiusKm: radius, wind, current, source, borders: borders && border !== null, countryLayer: border !== null });
      if (missing) {
        legend.hide();
        if (!job) setStatus((notice = missing));
      } else {
        drawLegend(cat, elevation, sea);
        if (notice && statusEl.textContent === notice) setStatus('');
        notice = '';
      }
      rebuildOverlays();

      // What the readout under the pointer can report here. These load on their own, after the picture.
      const next: ProbeData = {
        temp: null,
        rain: null,
        rainScale: month !== null || season === 'annual' ? 1 : 2,
        rainUnit: month !== null ? 'mm/month' : 'mm/yr',
        biome: null,
        zone: null,
        ice: null,
        people: null,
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
        plateStage: tectonic,
        climateStage: climate,
      };
      probeData = next;
      type Slot =
        | 'temp'
        | 'rain'
        | 'biome'
        | 'zone'
        | 'ice'
        | 'people'
        | 'culture'
        | 'score'
        | 'limit'
        | 'ore'
        | 'coal'
        | 'salt'
        | 'soil'
        | 'faith'
        | 'volcano'
        | 'earthquake'
        | 'cyclone'
        | 'flood'
        | 'eco'
        | 'country'
        | 'plate';
      const want = (slot: Slot, stage: string, layer: string, info: { min: number; max: number; log?: boolean }) => {
        store.load(api.layerURL(world.keys[stage], layer, PROBE_SIZE), info).then(
          (loadedLayer) => {
            next[slot] = loadedLayer;
            if (probeData === next) queueProbe();
          },
          () => undefined,
        );
      };
      if (!scrubbing) {
        if (climate) {
          if (month !== null) {
            want('temp', climate, monthLayer('temperature', month), { min: -80, max: 80 });
            want('rain', climate, monthLayer('precipitation', month), { min: 0, max: 2000 });
          } else {
            want('temp', climate, `temperature${season === 'annual' ? 'Mean' : season}`, { min: -80, max: 80 });
            want('rain', climate, `precipitation${season === 'annual' ? 'Annual' : season}`, { min: 0, max: 8000 });
          }
          // These two only matter on their own layers; the others are read out everywhere.
          if (view.layer === 'koppen' && manifest(climate)?.koppen) want('zone', climate, 'koppen', { min: 0, max: 255 });
          if (view.layer === 'ice') want('ice', climate, 'ice', { min: 0, max: 4000 });
        }
        if (manifest('biomes')?.biomes) want('biome', 'biomes', 'biome', { min: 0, max: 255 });
        if (manifest('habitability')) {
          want('score', 'habitability', 'habitability', { min: 0, max: 1 });
          want('limit', 'habitability', 'limit', { min: 0, max: 255 });
        }
        // What lies under the pointer is only read out on the Resources layer.
        if (view.layer === 'resources' && manifest('resources')?.resources) {
          for (const key of RESOURCE_KEYS) want(key, 'resources', key, { min: 0, max: 1 });
        }
        const faiths = manifest('faiths')?.faiths;
        if (faiths?.steps.length) want('faith', 'faiths', faithLayer(faithStep(faiths, era)), { min: 0, max: 255 });
        // The dangers are read out on the Hazards layer; a reef, kelp, mangroves or permafrost everywhere.
        if (manifest('nature')?.hazards) {
          if (view.layer === 'hazards') for (const key of HAZARD_KEYS) want(key, 'nature', key, { min: 0, max: 1 });
          want('eco', 'nature', 'ecosystem', { min: 0, max: 255 });
        }
        if (era !== null) want('country', 'history', eraLayer(era), { min: 0, max: 255 });
        else if (manifest('countries')?.countries) want('country', 'countries', 'country', { min: 0, max: 255 });
        if (view.layer === 'culture' && manifest('countries')?.cultures?.length) want('culture', 'countries', 'culture', { min: 0, max: 255 });
        if (view.layer === 'population' && manifest('countries')?.layers.some((l) => l.name === 'population')) {
          want('people', 'countries', 'population', { min: 0, max: 4, log: true });
        }
        if (tectonic) want('plate', tectonic, 'plate', { min: 0, max: 255 });
      }
      queueProbe();
    } catch (err) {
      loaded();
      if (generation === displayGeneration) setStatus((err as Error).message, 'error');
    }
  }

  let displayQueued = false;
  const queueDisplay = () => {
    if (displayQueued) return;
    displayQueued = true;
    requestAnimationFrame(() => {
      displayQueued = false;
      void updateDisplay();
    });
  };

  // ---- talking to the server -----------------------------------------------
  async function loadManifest(stage: string, key: string): Promise<void> {
    const m = await api.manifest(key);
    if (world.keys[stage] !== key) return; // superseded by a newer job
    // Port towns are marked on their rows here, once, so nothing further on has to look them up in the list of harbours.
    world.manifests.set(stage, stage === 'countries' ? withPortFlags(m) : m);
    if (stage === 'countries') {
      // The edit tool reads its names from this table.
      syncEditButton();
      paintEditor();
    }
    if (stage === 'drift' && m.frames) timeline.setFrames(m.frames.myr, false);
    // The faiths' foundings, schisms and conversions join the history's events.
    if (stage === 'history' || (stage === 'faiths' && world.manifests.get('history'))) {
      const t = timelineEras(world.manifests.get('history')?.history);
      timeline.setEras(t.years, t.notes, withFaithEvents(t.events, world.manifests.get('faiths')?.faiths));
      timelineMode = timeline.mode;
    }
    if (stage === 'hydrology') {
      const data = await api.rivers(key);
      if (world.keys.hydrology === key) rivers = { key, data: data.rivers };
    }
    if (stage === 'countries') {
      const data = await api.roads(key);
      if (world.keys.countries === key) roads = { key, data: data.roads, lanes: data.lanes ?? [] };
    }
    queueDisplay();
  }

  function adopt(keys: Record<string, string>): void {
    for (const stage of Object.keys(keys)) {
      if (world.keys[stage] !== keys[stage]) world.manifests.delete(stage);
    }
    // Other countries and other towns: what was picked on the old world means nothing on this one.
    if (world.keys.countries !== keys.countries) forgetPlaces();
    // Another history: its eras are gone until the new one is written.
    if (world.keys.history !== keys.history) {
      eraIndex = null;
      timeline.setEras([]);
      timelineMode = timeline.mode;
    }
    world.keys = { ...keys };
  }

  // ---- where the pipeline stands ---------------------------------------------
  const snapshot = (): Recipe => ({ params: { ...params }, biomeTable });

  /** Whether a step's own settings differ from the world on screen. */
  function ownChanged(group: Group | undefined): boolean {
    const base = baseline;
    if (!group || !base) return false;
    if (group.id === 'biomes' && biomeTable !== base.biomeTable) return true;
    return schema.params.some((s) => s.stage === group.id && params[s.key] !== base.params[s.key]);
  }

  /** A stage's state while nothing is running. */
  const idleStatus = (stage: string): Status => (plan?.cached[stage] ? 'ready' : ownChanged(groupOf(stage)) ? 'changed' : 'torun');

  const countStages = (n: number) => `${n} ${n === 1 ? 'stage' : 'stages'}`;

  /** Brings the top bar, the step summaries and the notes in line with the current state. */
  function syncChrome(): void {
    document.title = `${String(params.seed) || 'unnamed'} · Planet generator`;
    // The Sculpt tool shows what the recipe holds: a reset or another world may have replaced it.
    if (sculpt.on && !sculpt.drawing) {
      sculpt.sketch = Sketch.parse(String(params.sketch ?? ''));
      sculpt.strokes = parseStrokes(String(params.brushes ?? ''));
      paintSculptTool();
    }
    syncEditButton();
    for (const group of GROUPS) pipeline.setSummary(group.id, summarize(group.id, params, biomeTable !== null));
    settings.setStatus(pipeline.groupStatus(selected));

    const toRun = GROUPS.filter((g) => pipeline.groupStatus(g.id) !== 'ready');
    const changed = GROUPS.filter((g) => pipeline.groupStatus(g.id) === 'changed');
    const failed = GROUPS.filter((g) => pipeline.groupStatus(g.id) === 'failed');
    el('generate-count').textContent = job || toRun.length === 0 ? '' : countStages(toRun.length);
    if (job) {
      pipeline.setNote(liveNote || 'Stages run from top to bottom. Cancel keeps the ones already finished.');
      return;
    }

    const rest = `${countStages(toRun.length)} to run`;
    if (failed.length) setPill('error', `${failed[0].title} failed · ${rest}`);
    else if (toRun.length === 0) setPill('ready', 'Up to date');
    else if (changed.length > 2) setPill('pending', `${changed.length} stages changed · ${rest}`);
    else if (changed.length) setPill('pending', `${changed.map((g) => g.title).join(' and ')} changed · ${rest}`);
    else setPill('pending', rest);

    if (toRun.length === 0) {
      pipeline.setNote('Every stage is cached. Change a setting and only the stages from there down rerun.');
    } else if (toRun.length === GROUPS.length) {
      pipeline.setNote(`Generate runs all ${GROUPS.length} stages, top to bottom.`);
    } else {
      const first = toRun[0];
      const last = toRun[toRun.length - 1];
      const span = first === last ? `${first.title} only` : `${first.title} → ${last.title}`;
      pipeline.setNote(`Generate reruns ${span}.${GROUPS.indexOf(first) > 0 ? ' Stages above it stay cached.' : ''}`);
    }
  }

  let planTimer: number | undefined;
  async function replan(): Promise<void> {
    history.replaceState(null, '', recipeURL(location.pathname, params, defaults));
    try {
      plan = await api.plan(requestParams());
    } catch (err) {
      setStatus((err as Error).message, 'error');
      return;
    }
    if (job) return;
    for (const stage of plan.order) pipeline.setStatus(stage, idleStatus(stage));
    syncChrome();
  }
  const queuePlan = () => {
    window.clearTimeout(planTimer);
    planTimer = window.setTimeout(() => void replan(), 250);
  };

  function onEvent(e: JobEvent): void {
    const stage = e.stage ?? '';
    const order = plan?.order ?? schema.stages;
    const doing = STAGE_TEXT[stage] ?? stage;
    const percent = (frac: number) => `${Math.round(frac * 100)}%`;
    switch (e.type) {
      case 'queued':
        setPill('running', 'Waiting for another planet to finish');
        break;
      case 'started': {
        const frac = order.indexOf(stage) / order.length;
        pipeline.setStatus(stage, 'running');
        liveNote = '';
        setPill('running', `${doing} · ${percent(frac)}`);
        setProgress(frac);
        break;
      }
      case 'progress': {
        const frac = (order.indexOf(stage) + e.frac) / order.length;
        liveNote = e.msg && e.msg !== 'done' ? `${doing}: ${e.msg}.` : '';
        setPill('running', `${doing} · ${percent(frac)}`);
        setProgress(frac);
        break;
      }
      case 'frame':
        world.liveMyr[e.n] = e.myr;
        world.liveSea[e.n] = e.seaLevel ?? Number.NaN;
        timeline.setFrames([...world.liveMyr], true);
        timelineMode = timeline.mode;
        frameIndex = e.n;
        queueDisplay();
        break;
      case 'cached':
      case 'done':
        pipeline.setStatus(stage, 'ready');
        if (stage === 'drift') {
          frameIndex = null;
          timeline.showFinal();
        }
        if (e.key) void loadManifest(stage, e.key).catch((err) => setStatus((err as Error).message, 'error'));
        break;
      case 'error':
        // Stages that never got to run go back to waiting; the one that broke says so.
        for (const s of order) if (pipeline.status(s) !== 'ready') pipeline.setStatus(s, ownChanged(groupOf(s)) ? 'changed' : 'torun');
        if (stage) pipeline.setStatus(stage, 'failed');
        finishJob();
        dropLiveFrames();
        setStatus(`Generation stopped: ${e.error ?? 'unknown error'}`, 'error');
        break;
      case 'cancelled':
        finishJob();
        dropLiveFrames();
        void replan().then(() => setStatus('Cancelled. Stages that had finished stay cached.', 'info', 6));
        break;
      case 'finished': {
        const seconds = job ? ((performance.now() - job.started) / 1000).toFixed(1) : '';
        baseline = pending ?? snapshot();
        finishJob();
        frameIndex = null;
        eraIndex = null;
        timeline.showFinal();
        setStatus(`Done in ${seconds} s.`, 'info', 6);
        void replan();
        queueDisplay();
        break;
      }
    }
    syncChrome();
  }

  /** After a run stops early: frames of an unfinished drift no longer exist on the server. */
  function dropLiveFrames(): void {
    frameIndex = null;
    world.liveMyr = [];
    world.liveSea = [];
    const kept = manifest('drift')?.frames?.myr ?? [];
    timeline.setFrames(kept, false);
    timeline.showFinal();
    queueDisplay();
  }

  const generateButton = el<HTMLButtonElement>('generate');
  const cancelButton = el<HTMLButtonElement>('cancel');
  const setBusy = (running: boolean) => {
    generateButton.disabled = running;
    cancelButton.disabled = !running;
    // The edit tool makes no change while a run is under way.
    paintEditor();
  };

  function finishJob(): void {
    job?.stop();
    job = null;
    pending = null;
    liveNote = '';
    setBusy(false);
    setProgress(null);
  }

  let starting = false;
  async function generate(): Promise<void> {
    if (job || starting) return;
    starting = true;
    try {
      const recipe = snapshot();
      const started = await api.startJob(requestParams(), schema.final);
      adopt(started.keys);
      pending = recipe;
      world.liveMyr = [];
      world.liveSea = [];
      frameIndex = null;
      setBusy(true);
      setStatus('');
      setPill('running', 'Starting…');
      setProgress(0);
      const id = started.jobId;
      job = {
        id,
        started: performance.now(),
        stop: api.events(id, onEvent, () => {
          if (job?.id === id) {
            finishJob();
            setStatus('Lost the connection to the server while generating. Press Generate to pick up where it stopped.', 'error');
            void replan();
          }
        }),
      };
      syncChrome();
    } catch (err) {
      setStatus((err as Error).message, 'error');
    } finally {
      starting = false;
    }
  }

  function download(url: string, name?: string): void {
    const a = document.createElement('a');
    a.href = url;
    if (name) a.download = name;
    document.body.append(a);
    a.click();
    a.remove();
  }

  /** Saves what the planet view shows right now, names included, at twice the size it has on screen. */
  async function savePicture(): Promise<void> {
    if (!shown.elevation) {
      setStatus('There is nothing to take a picture of yet. Press Generate first.');
      return;
    }
    const ratio = renderer.getPixelRatio();
    try {
      renderer.setPixelRatio(Math.max(2, ratio));
      renderFrame();
      const shot = capturePicture(canvas, labelOverlay.shown());
      renderer.setPixelRatio(ratio);
      const url = URL.createObjectURL(await shot);
      const stem = String(params.seed).replace(/[^a-zA-Z0-9_-]+/g, '-').replace(/^-+|-+$/g, '') || 'world';
      download(url, `${stem}-${view.layer}.png`);
      URL.revokeObjectURL(url);
    } catch (err) {
      renderer.setPixelRatio(ratio);
      setStatus(`Could not save the picture: ${(err as Error).message}`, 'error');
    }
  }

  const randomSeed = () => {
    const a = ['ve', 'ka', 'lo', 'mi', 'ra', 'tha', 'no', 'el', 'sy', 'ur', 'da', 'qu', 'is', 'ae', 'bren', 'cor', 'fa', 'hal'];
    const b = ['ria', 'ldor', 'nth', 'mere', 'ssa', 'von', 'tir', 'lune', 'ros', 'wyn', 'dar', 'phe', 'gar', 'lis'];
    const pick = (list: string[]) => list[Math.floor(Math.random() * list.length)];
    return `${pick(a)}${pick(a)}${pick(b)}-${Math.floor(100 + Math.random() * 900)}`;
  };

  // ---- controls --------------------------------------------------------------
  const fileInput = el<HTMLInputElement>('file');
  const biomeInput = el<HTMLInputElement>('biome-file');
  const seedInput = el<HTMLInputElement>('seed');

  let lastLayer = view.layer;

  function viewChanged(key: keyof ViewState): void {
    if (key === 'layer') {
      // The streaks come with the Wind and Ocean currents layers and go when you leave them.
      if ((view.layer === 'wind') !== (lastLayer === 'wind')) view.flow = view.layer === 'wind';
      if ((view.layer === 'currents') !== (lastLayer === 'currents')) view.currents = view.layer === 'currents';
      lastLayer = view.layer;
    }
    if (key === 'textureSize' && view.textureSize > renderer.capabilities.maxTextureSize) {
      const max = renderer.capabilities.maxTextureSize;
      view.textureSize = max >= 4096 ? 4096 : 2048;
      settings.refresh();
      setStatus(`This graphics card handles textures up to ${max} pixels wide, so the size stays at ${view.textureSize}.`);
    }
    applyView();
    toolbar.refresh();
    if (['layer', 'season', 'month', 'textureSize', 'flow', 'currents', 'borders', 'night', 'clouds', 'palette', 'patterns'].includes(key)) queueDisplay();
    else queueOverlays();
    queueProbe();
  }

  // ---- the settings panel, which folds away on small screens -----------------
  const appEl = el('app');
  // The same test as the rail layout in style.css.
  const railLayout = matchMedia('(max-width: 1180px), (max-height: 560px)');
  const panelButton = document.createElement('button');
  panelButton.type = 'button';
  panelButton.className = 'panel-toggle';
  panelButton.innerHTML = `${ICONS.sliders}<span>Settings</span>`;
  panelButton.setAttribute('aria-controls', 'settings');
  const showPanel = (open: boolean) => {
    appEl.dataset.panel = open ? 'open' : 'closed';
    panelButton.setAttribute('aria-expanded', String(open));
    panelButton.title = open ? 'Hide settings' : 'Show settings';
  };
  const panelOpen = () => appEl.dataset.panel === 'open';
  panelButton.addEventListener('click', () => showPanel(!panelOpen()));
  // A phone starts with the whole screen for the planet; a tablet has room for both.
  showPanel(Math.min(innerWidth, innerHeight) >= 600);

  const pipeline = new Pipeline(el('pipeline'), (id) => {
    // On the rail, a step opens its settings, and the open step's own disc folds them away again.
    showPanel(!(railLayout.matches && id === selected && panelOpen()));
    selected = id;
    pipeline.select(id);
    settings.showStage(id);
    syncChrome();
  });
  el('pipeline').append(panelButton);

  const settings = new Settings(el('settings'), schema, params, defaults, view, viewDefaults, {
    paramsChanged: (final, key) => {
      if (terrainKeys.has(key)) importId = null;
      applyView(); // the axial tilt sets the season's light
      syncChrome();
      if (final) queuePlan();
    },
    viewChanged,
    loadBiomeTable: () => biomeInput.click(),
    resetBiomeTable: () => {
      if (biomeTable === null) return;
      biomeTable = null;
      setStatus('Using the built-in rules table.', 'info', 6);
      syncChrome();
      queuePlan();
    },
    downloadBiomeTable: async () => {
      const blob = new Blob([await api.defaultBiomeTable()], { type: 'application/json' });
      const url = URL.createObjectURL(blob);
      download(url, 'biomes.json');
      URL.revokeObjectURL(url);
    },
    downloadHabitabilitySettings: async () => {
      const blob = new Blob([await api.habitabilitySettings()], { type: 'application/json' });
      const url = URL.createObjectURL(blob);
      download(url, 'habitability.json');
      URL.revokeObjectURL(url);
    },
    hidePanel: () => {
      showPanel(false);
      panelButton.focus();
    },
  });

  const toolbar = new Toolbar(el('toolbar'), view, viewChanged, layersFor(schema.stages));

  const timeline = new Timeline(
    el('timeline'),
    (mode, index) => {
      const entering = mode === 'history' && timelineMode !== 'history';
      timelineMode = mode;
      if (mode === 'history') {
        frameIndex = null;
        eraIndex = index;
      } else {
        frameIndex = index;
        eraIndex = null;
      }
      if (!atPresent()) {
        // A card, a ruler and the edit tool belong to the world of today.
        closeCard();
        setMeasuring(false);
        setEditing(false);
      }
      // The history is told in borders: without them on, the timeline turns to the Countries layer.
      if (entering && view.layer !== 'countries' && !view.borders) {
        view.layer = 'countries';
        viewChanged('layer');
      }
      queueDisplay();
      queueProbe();
    },
    // A line of the history: the view turns to where it happened.
    (event) => showPlace(event.lon, event.lat, '', 18, false),
  );

  /** After settings were replaced wholesale: an opened file, a pasted link, a new seed. */
  const refreshInputs = () => {
    seedInput.value = String(params.seed);
    settings.refresh();
    syncChrome();
  };

  seedInput.addEventListener('input', () => {
    params.seed = seedInput.value;
    importId = null;
    dropEdits();
    syncChrome();
    queuePlan();
  });
  seedInput.addEventListener('keydown', (e) => {
    if (e.key === 'Enter') void generate();
  });
  const explorer = createSeedExplorer(randomSeed, (seed) => {
    importId = null;
    params.seed = seed;
    // A sketch would put the same land on every seed: the one picked is shown as it is.
    params.sketch = '';
    params.brushes = '';
    dropEdits();
    refreshInputs();
    history.replaceState(null, '', recipeURL(location.pathname, params, defaults));
    syncChrome();
    void generate();
  });
  el('explore-seeds').addEventListener('click', () => explorer.open(requestParams()));
  el('random-seed').addEventListener('click', () => {
    importId = null;
    params.seed = randomSeed();
    dropEdits();
    refreshInputs();
    queuePlan();
  });
  el('copy-link').addEventListener('click', async () => {
    history.replaceState(null, '', recipeURL(location.pathname, params, defaults));
    try {
      await navigator.clipboard.writeText(location.href);
      setStatus('Link copied. It carries the seed and every setting, and where it is pasted it shows a picture of the planet.', 'info', 7);
    } catch {
      setStatus('Could not copy the link. It is in the address bar.', 'info', 8);
    }
  });
  el('open').addEventListener('click', () => fileInput.click());
  generateButton.addEventListener('click', () => void generate());
  cancelButton.addEventListener('click', () => {
    if (job) void api.cancel(job.id);
  });

  // Save menu: the whole world, with or without the drift frames, or just the recipe.
  const saveMenu = el<HTMLDivElement>('save-menu');
  const saveItems = [...saveMenu.querySelectorAll<HTMLButtonElement>('[data-save]')];
  const saving = attachMenu(el<HTMLButtonElement>('save'), saveMenu);
  // Atlas print: a page drawn on the server, saved as it is or drawn into a PNG here.
  const atlasDialog = createAtlasDialog(async ({ options, format }) => {
    const stage = [...schema.stages].reverse().find((s) => manifest(s));
    if (!stage || !manifest('countries')) {
      setStatus('There is no finished world to print yet. Press Generate first.');
      return;
    }
    const url = atlasURL(world.keys[stage], options);
    if (format === 'svg') {
      download(url);
      setStatus('Drawing the atlas page…', 'info', 6);
      return;
    }
    setStatus(`Drawing the atlas page at ${format} dpi…`);
    try {
      const resp = await fetch(url);
      if (!resp.ok) {
        let message = `the server answered ${resp.status}`;
        try {
          message = ((await resp.json()) as { error?: string }).error ?? message;
        } catch {
          // not JSON: keep the status
        }
        throw new Error(message);
      }
      const png = await rasterize(await resp.text(), format);
      const href = URL.createObjectURL(png);
      download(href, atlasFileName(String(params.seed), options, format));
      window.setTimeout(() => URL.revokeObjectURL(href), 30_000);
      setStatus('Atlas page saved.', 'info', 5);
    } catch (err) {
      setStatus(`Could not make the atlas page: ${(err as Error).message}.`, 'error');
    }
  });
  for (const item of saveItems) {
    item.addEventListener('click', () => {
      saving.close();
      const what = item.dataset.save ?? '';
      const stage = [...schema.stages].reverse().find((s) => manifest(s));
      if (what === 'picture') {
        void savePicture();
        return;
      }
      if (what === 'atlas') {
        if (!stage || !manifest('countries')) {
          setStatus('There is no finished world to print yet. Press Generate first.');
          return;
        }
        atlasDialog.open({ bounds: visibleBounds(pick, canvas.clientWidth, canvas.clientHeight), seed: String(params.seed) });
        return;
      }
      if (what === 'gazetteer' || what === 'gazetteer-md') {
        if (!stage || !manifest('countries')) {
          setStatus('The gazetteer describes the countries. Generate the world through its countries first.');
          return;
        }
        download(api.gazetteerURL(world.keys[stage], what === 'gazetteer' ? 'html' : 'md'));
        setStatus('Writing the gazetteer…', 'info', 6);
        return;
      }
      if (what === 'heightmap' || what === 'svg' || what === 'geojson') {
        // These need the finished terrain; the map also the countries on it.
        if (!stage || !manifest('erosion') || (what !== 'heightmap' && !manifest('countries'))) {
          setStatus('There is no finished world to export yet. Press Generate first.');
          return;
        }
        const key = world.keys[stage];
        const size = Math.max(4096, view.textureSize);
        download(what === 'heightmap' ? api.heightmapURL(key, size) : api.vectorURL(key, what));
        setStatus(what === 'heightmap' ? `Rendering the heightmap, ${size} × ${size / 2}…` : 'Drawing the map…', 'info', 6);
        return;
      }
      const kind = what === 'recipe' ? 'recipe' : 'full';
      if (!stage || (kind === 'full' && !manifest('erosion'))) {
        setStatus('There is no finished world to save yet. Press Generate first.');
        return;
      }
      download(api.exportURL(world.keys[stage], kind, what === 'full-frames'));
    });
  }
  // Presets: a kind of world to start from. The seed stays; every other setting is the preset's or goes back to its default.
  const presets = schema.presets ?? [];
  const presetMenu = el<HTMLDivElement>('preset-menu');
  el('preset-wrap').hidden = presets.length === 0;
  presetMenu.append(h('p', 'menu-heading', 'Start from · your seed stays'));
  const choosing = attachMenu(el<HTMLButtonElement>('presets'), presetMenu, () => {
    const now = presetOf(presets, params, defaults);
    for (const item of presetMenu.querySelectorAll<HTMLButtonElement>('[data-preset]')) item.setAttribute('aria-checked', String(item.dataset.preset === now));
  });
  for (const preset of presets) {
    const item = h('button');
    item.type = 'button';
    item.setAttribute('role', 'menuitemradio');
    item.dataset.preset = preset.id;
    item.append(h('b', '', preset.name), h('small', '', preset.about));
    item.addEventListener('click', () => {
      choosing.close();
      const next = applyPreset(preset, params, defaults);
      const changed = Object.keys(next).filter((key) => next[key] !== params[key]);
      // A world opened from a file is left behind once its terrain settings change.
      if (changed.some((key) => terrainKeys.has(key))) importId = null;
      // The defaults hold no hand edits, so a preset leaves none.
      Object.assign(params, next);
      editsReplaced();
      refreshInputs();
      applyView();
      queuePlan();
      const count = `${changed.length} ${changed.length === 1 ? 'setting' : 'settings'}`;
      setStatus(changed.length ? `${preset.name}: ${count} changed. Press Generate to grow this world.` : `The settings already are those of ${preset.name}.`, 'info', 8);
    });
    presetMenu.append(item);
  }

  // "/" or Ctrl+K opens the search; Escape leaves a region, or puts away the mark, a tool or the card, in that order.
  document.addEventListener('keydown', (e) => {
    const typing = !!(e.target as HTMLElement | null)?.closest?.('input, textarea, select');
    if (regionView.isOpen) {
      if (e.key === 'Escape' && !e.defaultPrevented && !typing) closeRegionView();
      return;
    }
    const slash = e.key === '/' && !typing && !e.ctrlKey && !e.metaKey && !e.altKey;
    if (slash || (e.key.toLowerCase() === 'k' && (e.ctrlKey || e.metaKey) && !e.altKey)) {
      e.preventDefault();
      finder.open();
      return;
    }
    if (e.key !== 'Escape' || e.defaultPrevented || typing) return;
    if (pinLabel) dropPin();
    else if (regionTool.on) setRegioning(false);
    else if (sculpt.on) setSculpting(false);
    else if (measure.on) setMeasuring(false);
    else if (edit.on) setEditing(false);
    else closeCard();
    queueProbe();
  });

  el('zoom-in').addEventListener('click', () => (view.view === 'globe' ? globe.zoomBy(0.8) : map.zoomBy(1.35)));
  el('zoom-out').addEventListener('click', () => (view.view === 'globe' ? globe.zoomBy(1.25) : map.zoomBy(1 / 1.35)));
  el('zoom-reset').addEventListener('click', () => (view.view === 'globe' ? globe.reset() : map.reset()));

  // Where the stage is too narrow to keep the map key out, this button brings it up.
  const keyButton = el<HTMLButtonElement>('key-toggle');
  keyButton.addEventListener('click', () => {
    const open = el('stage').dataset.key !== 'open';
    el('stage').dataset.key = open ? 'open' : 'closed';
    keyButton.setAttribute('aria-pressed', String(open));
  });

  fileInput.addEventListener('change', async () => {
    const file = fileInput.files?.[0];
    fileInput.value = '';
    if (!file || job) return;
    setStatus(`Opening ${file.name}…`);
    try {
      const result = await api.importFile(file);
      for (const key of Object.keys(defaults)) {
        const v = result.params[key];
        if (typeof v === typeof defaults[key]) params[key] = v as string | number;
      }
      biomeTable = result.params.biomeTable ? JSON.stringify(result.params.biomeTable) : null;
      importId = typeof result.params.importId === 'string' ? result.params.importId : null;
      // The file's own hand edits came with its settings; a file from before there were any has none.
      if (typeof params.edits === 'string' && typeof result.params.edits !== 'string') params.edits = '';
      editsReplaced();
      refreshInputs();
      applyView();
      await replan();
      await generate();
      // After generate(), which clears the note: say what is happening and why.
      setStatus(result.warning || (result.kind === 'full' ? 'Opened the saved world. Recomputing climate, rivers and biomes…' : 'Opened the recipe. Regenerating the world…'), 'info', result.warning ? 0 : 8);
    } catch (err) {
      setStatus(`Could not open ${file.name}: ${(err as Error).message}`, 'error');
    }
  });

  biomeInput.addEventListener('change', async () => {
    const file = biomeInput.files?.[0];
    biomeInput.value = '';
    if (!file) return;
    try {
      const text = await file.text();
      JSON.parse(text);
      biomeTable = text;
      await api.plan(requestParams()); // the server validates the table
      setStatus(`Using the rules table from ${file.name}. Press Generate to apply it.`);
      syncChrome();
      queuePlan();
    } catch (err) {
      biomeTable = null;
      syncChrome();
      setStatus(`Could not use ${file.name}: ${(err as Error).message}`, 'error');
    }
  });

  // A link from before the recipe moved into the query string, pasted over this page.
  addEventListener('hashchange', () => {
    if (location.hash.length < 2) return;
    importId = null;
    Object.assign(params, decodeRecipe(location.hash, defaults));
    editsReplaced();
    refreshInputs();
    queuePlan();
  });

  // ---- first paint ---------------------------------------------------------
  pipeline.select(selected);
  seedInput.value = String(params.seed);
  applyView();
  syncChrome();
  await replan();
  if (plan) {
    const ready = (plan as Plan).order.filter((s) => (plan as Plan).cached[s]);
    adopt((plan as Plan).keys);
    await Promise.all(ready.map((s) => loadManifest(s, world.keys[s]).catch(() => undefined)));
    if ((plan as Plan).cached[schema.final]) baseline = snapshot();
    else setStatus('Press Generate to grow this planet from its seed.');
    syncChrome();
    syncEditButton();
  }
}

void boot();
