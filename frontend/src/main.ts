import '@fontsource-variable/inter/wght.css';
import './style.css';

import * as THREE from 'three';
import { api, type JobEvent, type Manifest, type Params, type Plan, type River, type Road, type Schema } from './api/client';
import { capturePicture } from './capture';
import { Globe } from './globe/globe';
import { Map2D } from './map2d/map2d';
import { FlowOverlay } from './overlays/flow';
import { globeProjector, mapProjector, type Projector } from './overlays/projector';
import {
  bordersVisible,
  countriesLegend,
  countryColor,
  countryReadout,
  cultureColor,
  formatPeople,
  mapLabels,
  placeNear,
  sightNear,
  toHex,
  type MapLabel,
} from './countries';
import { LabelOverlay } from './overlays/labels';
import { CapitalOverlay, PlateOverlay, RiverOverlay, RoadOverlay } from './overlays/rivers';
import { createUniforms, hexToRGB, Mode, paletteTexture, plateColor } from './shading';
import { decodeHash, encodeHash, type ParamValues } from './state';
import { sampleCategory, sampleScalar, TextureStore, type Layer } from './textures';
import { fillIcons, ICONS } from './ui/icons';
import { Legend } from './ui/legend';
import { Pipeline } from './ui/pipeline';
import { formatWhole, Probe } from './ui/probe';
import { Settings } from './ui/settings';
import { GROUPS, groupOf, summarize, type Group, type Status, type ViewState } from './ui/stages';
import { Timeline } from './ui/timeline';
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
  countries: 'Drawing countries',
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

  // ---- state ---------------------------------------------------------------
  const defaults: ParamValues = {};
  for (const spec of schema.params) defaults[spec.key] = spec.default;
  const params = decodeHash(location.hash, defaults);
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
    exaggeration: 30,
    hillshade: 0.8,
    sunlight: 0.35,
    graticule: false,
    rivers: true,
    borders: false,
    roads: false,
    names: true,
    sights: true,
    // Off until picked: choosing the Wind or Ocean currents layer switches its streaks on.
    flow: false,
    currents: false,
    flowStyle: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'arrows' : 'particles',
    textureSize: 2048,
  };
  const viewDefaults: ViewState = { ...view };
  const world = { keys: {} as Record<string, string>, manifests: new Map<string, Manifest>(), liveMyr: [] as number[] };
  let plan: Plan | null = null;
  let job: { id: string; stop: () => void; started: number } | null = null;
  let frameIndex: number | null = null;
  let rivers: { key: string; data: River[] } | null = null;
  let roads: { key: string; data: Road[] } | null = null;
  // The settings of the world on screen. A stage whose own settings differ is "changed".
  type Recipe = { params: ParamValues; biomeTable: string | null };
  let baseline: Recipe | null = null;
  let pending: Recipe | null = null;
  let selected = GROUPS[0].id;
  let liveNote = '';
  const shown: { elevation: Layer | null; sea: number; wind: Layer | null; current: Layer | null; source: string; borders: boolean } = {
    elevation: null,
    sea: 0,
    wind: null,
    current: null,
    source: '',
    borders: false,
  };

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
  const globe = new Globe(canvas, uniforms);
  const map = new Map2D(canvas, uniforms);
  const store = new TextureStore(renderer.extensions.has('OES_texture_float_linear'));
  const riverOverlay = new RiverOverlay();
  const plateOverlay = new PlateOverlay();
  const capitalOverlay = new CapitalOverlay();
  const roadOverlay = new RoadOverlay();
  // Names sit in their own layer between the picture and the controls.
  const labelRoot = document.createElement('div');
  labelRoot.className = 'map-labels';
  canvas.after(labelRoot);
  const labelOverlay = new LabelOverlay(labelRoot);
  const NO_LABELS: MapLabel[] = [];
  let named: { key: string; political: boolean; places: boolean; sights: boolean; labels: MapLabel[] } | null = null;
  const windOverlay = new FlowOverlay('#f6f1e3');
  const currentOverlay = new FlowOverlay('#7fe0f5');
  const resolution = new THREE.Vector2(1, 1);
  // Pointing at a legend entry outlines every area of that kind.
  const legend = new Legend(el('legend'), (id) => {
    uniforms.uHighlight.value = id ?? -1;
  });

  /** How far the globe's surface stands off the sphere at a point, as a fraction of the radius. */
  const lift = (lon: number, lat: number) =>
    shown.elevation ? (Math.max(sampleScalar(shown.elevation, lon, lat) - shown.sea, 0) * view.exaggeration) / 6371000 : 0;

  const projector = (): Projector => (view.view === 'map' ? mapProjector(map.projection, map.lon0) : globeProjector(lift));

  function rebuildOverlays(): void {
    const parent = view.view === 'globe' ? globe.overlays : map.overlays;
    parent.add(riverOverlay.group, roadOverlay.group, plateOverlay.group, capitalOverlay.group, windOverlay.group, currentOverlay.group);
    const proj = projector();
    const final = frameIndex === null;

    if (view.rivers && final && rivers && rivers.key === world.keys.hydrology && shown.source === 'erosion') {
      riverOverlay.build(rivers.data, proj, resolution);
    } else {
      riverOverlay.clear();
    }
    const plates = (world.manifests.get('drift') ?? world.manifests.get('plates'))?.plates;
    if (plates && final && (view.layer === 'plate' || view.layer === 'boundary')) plateOverlay.build(plates, proj, resolution);
    else plateOverlay.clear();
    const political = world.manifests.get('countries');
    const finished = final && shown.source === 'erosion';
    if (view.roads && finished && roads && roads.key === world.keys.countries) roadOverlay.build(roads.data, proj, resolution);
    else roadOverlay.clear();
    // Countries and towns are named with their borders; the geography by its own switch.
    const withBorders = !!political?.countries && final && shown.borders;
    const withPlaces = !!political?.features && finished && view.names;
    const withSights = !!political?.sights && finished && view.sights;
    if (withBorders) capitalOverlay.build(political!.countries!, political!.cities ?? [], proj, resolution);
    else capitalOverlay.clear();
    if (political && (withBorders || withPlaces || withSights)) {
      // The same list for the same world and switches, so the names are only rebuilt when one of those changes.
      if (named?.key !== political.key || named.political !== withBorders || named.places !== withPlaces || named.sights !== withSights) {
        const labels = mapLabels(
          withBorders ? political.countries! : [],
          withBorders ? (political.cities ?? []) : [],
          withPlaces ? political.features! : [],
          withSights ? political.sights! : [],
        );
        named = { key: political.key, political: withBorders, places: withPlaces, sights: withSights, labels };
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
    const tilt = (Number(params.axialTilt) * Math.PI) / 180;
    globe.declination = view.season === 'A' ? tilt : view.season === 'B' ? -tilt : 0;
    globe.controls.enabled = view.view === 'globe';
    map.active = view.view === 'map';
    if (map.projection !== view.projection) map.setProjection(view.projection);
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
    biome: Layer | null;
    zone: Layer | null;
    ice: Layer | null;
    people: Layer | null;
    culture: Layer | null;
    score: Layer | null;
    limit: Layer | null;
    country: Layer | null;
    plate: Layer | null;
    plateStage: string;
    climateStage: string;
  };
  let probeData: ProbeData = {
    temp: null,
    rain: null,
    rainScale: 1,
    biome: null,
    zone: null,
    ice: null,
    people: null,
    culture: null,
    score: null,
    limit: null,
    country: null,
    plate: null,
    plateStage: '',
    climateStage: '',
  };
  let pointer: { x: number; y: number } | null = null;
  // A spot picked with a tap, as lon/lat in radians. A finger has no hover, so the spot stays read out until it is let go.
  let pin: [number, number] | null = null;
  const pinEl = el('pin');

  /** lon/lat under a point given in canvas pixels, or null off the planet. */
  const pick = (x: number, y: number) =>
    view.view === 'map' ? map.pick(x, y) : globe.pick(new THREE.Vector2((x / canvas.clientWidth) * 2 - 1, 1 - (y / canvas.clientHeight) * 2), lift);

  /** Where the pinned spot is on screen right now, in canvas pixels, or null when it is out of sight. */
  const pinScreen = () => {
    if (!pin || !shown.elevation) return null;
    return view.view === 'globe' ? globe.screen(pin[0], pin[1], lift(pin[0], pin[1]) + 0.012) : map.screen(pin[0], pin[1]);
  };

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
    if (probeData.rain) rows.push(['Rain', `${formatWhole(Math.max(0, sampleScalar(probeData.rain, lon, lat)) * probeData.rainScale)} mm/yr`]);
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
    if (probeData.country && height >= 0) {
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
    const old = pinScreen();
    pin = old && Math.hypot(old[0] - x, old[1] - y) < 28 ? null : pick(x, y);
    queueProbe();
  };
  canvas.addEventListener('pointerup', liftFinger);
  canvas.addEventListener('pointercancel', liftFinger);
  el('probe').addEventListener('click', () => {
    pin = null;
    queueProbe();
  });

  function renderFrame(): void {
    windOverlay.update();
    currentOverlay.update();
    if (view.view === 'globe') globe.render(renderer);
    else map.render(renderer);
    // After the render, so the names follow the camera as it stands in this frame.
    if (view.view === 'globe') labelOverlay.update((lon, lat) => globe.screen(lon, lat, lift(lon, lat) + 0.012), globe.pixelsPerDegree(), canvas.clientWidth, canvas.clientHeight);
    else labelOverlay.update((lon, lat) => map.screen(lon, lat), map.pixelsPerDegree(), canvas.clientWidth, canvas.clientHeight);
    const at = pinScreen();
    pinEl.hidden = !at;
    if (at) pinEl.style.transform = `translate(${Math.round(at[0])}px, ${Math.round(at[1])}px)`;
  }
  renderer.setAnimationLoop(renderFrame);

  // ---- choosing what to draw -----------------------------------------------
  const manifest = (stage: string) => world.manifests.get(stage);
  const layerURL = (stage: string, layer: string) => api.layerURL(world.keys[stage], layer, view.textureSize);

  /** Sea level for a live drift frame: the height that leaves the target land share above water. */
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
    const driftFrames = manifest('drift')?.frames;
    const frameCount = driftFrames ? driftFrames.count : world.liveMyr.length;
    const scrubbing = frameIndex !== null && world.keys.drift !== undefined && frameIndex < frameCount;

    let source = '';
    let elevationURL: string;
    let normalURL: string | null = null;
    let maskURL: string | null = null;
    let sea = Number.NaN;
    if (scrubbing) {
      source = 'frame';
      elevationURL = api.frameURL(world.keys.drift, frameIndex!, 'elevation');
      if (driftFrames) sea = driftFrames.seaLevel[frameIndex!];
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
    let mode: number = Mode.terrain;
    let dataURL: string | null = null;
    let dataInfo = { min: 0, max: 1, log: false };
    let catURL: string | null = null;
    let windURL: string | null = null;
    let currentURL: string | null = null;
    let palette: Map<number, RGBA> | null = null;
    let missing = '';
    let landOnly = false;
    const frameOnly = 'Drift frames only show terrain, plates and crust type. Move the timeline to “Finished world” to see this layer.';
    // Called once the textures are in: some legends count what the layer holds.
    let drawLegend: (cat: Layer | null, elevation: Layer, sea: number) => void = () => legend.hide();

    switch (view.layer) {
      case 'terrain':
        drawLegend = () =>
          // Colour stops sit where landColor() in shading.glsl puts them, on a 0 to 6 km scale.
          legend.ramp('Height above sea level', ['#547f45 0%', '#80994f 5%', '#bdb370 15%', '#a1825e 30%', '#85706a 53%', '#dbdbdb 80%', '#f7f7f7 100%'], ['coast', '2 km', '4 km', '6 km']);
        break;
      case 'biomes': {
        const biomes = manifest('biomes')?.biomes;
        if (!biomes || scrubbing) {
          missing = scrubbing ? frameOnly : 'Biomes appear once generation has finished.';
          break;
        }
        mode = Mode.biome;
        catURL = layerURL('biomes', 'biome');
        palette = new Map(biomes.map((b) => [b.id, [...hexToRGB(b.color), /ocean|shelf/i.test(b.name) ? 0 : 255] as RGBA]));
        const share = (manifest('biomes')?.stats?.sharePct ?? {}) as Record<string, number>;
        drawLegend = () =>
          legend.swatches(
            'Biomes',
            biomes.filter((b) => share[b.name] !== undefined).map((b) => ({ id: b.id, name: b.name, color: b.color, note: `${share[b.name].toFixed(1)}%` })),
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
          palette = new Map([...LIMITS, UNSCORED].map((l) => [l.id, opaque(l.color)]));
          const share = (habitability.stats?.limitedByPct ?? {}) as Record<string, number>;
          drawLegend = () =>
            legend.swatches('What holds each place back', [
              ...LIMITS.map((l) => ({ id: l.id, name: l.name, color: l.color, note: share[l.key] === undefined ? undefined : `${share[l.key].toFixed(1)}%` })),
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
        catURL = layerURL('countries', 'country');
        // Water and unclaimed land stay out of the palette, so they draw as muted terrain.
        palette = new Map(countries.countries.map((c) => [c.id, [...countryColor(c.color), 255] as RGBA]));
        const stats = (countries.stats ?? {}) as Parameters<typeof countriesLegend>[0];
        drawLegend = () => legend.summary('Countries', countriesLegend(stats));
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
        const all = cultures.reduce((sum, c) => sum + c.speakers, 0) || 1;
        drawLegend = () =>
          legend.swatches(
            'Cultures and their languages · share of the people',
            cultures.map((c) => ({ id: c.id, name: c.name, color: toHex(cultureColor(c.id)), note: `${((100 * c.speakers) / all).toFixed(1)}%` })),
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
      case 'koppen': {
        const zones = climate ? manifest(climate)?.koppen : undefined;
        if (!zones || scrubbing) {
          missing = scrubbing ? frameOnly : 'Climate zones appear once generation reaches the climate stage.';
          break;
        }
        mode = Mode.biome;
        landOnly = true;
        catURL = layerURL(climate, 'koppen');
        palette = new Map(zones.map((z) => [z.id, opaque(z.color)]));
        drawLegend = (cat, elevation, sea) => {
          // Only the zones that cover at least half a percent of this world's land, with their share.
          const share = cat ? landShares(cat, elevation, sea) : new Map<number, number>();
          legend.swatches(
            'Climate zones (Köppen)',
            zones.filter((z) => (share.get(z.id) ?? 0) >= 0.5).map((z) => ({ id: z.id, name: `${z.code} · ${z.name}`, color: z.color, note: `${share.get(z.id)!.toFixed(1)}%` })),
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
        const suffix = season === 'annual' ? (temp ? 'Mean' : 'Annual') : season;
        mode = temp ? Mode.temperature : Mode.precipitation;
        dataURL = layerURL(climate, view.layer + suffix);
        dataInfo = temp ? { min: -80, max: 80, log: false } : { min: 0, max: 8000, log: false };
        uniforms.uDataScale.value = !temp && season !== 'annual' ? 2 : 1;
        drawLegend = temp
          ? () => legend.ramp('Temperature', ['#451f85', '#3d78d1', '#ccebe0', '#f7d45c', '#b8211a'], ['−40 °C', '0 °C', '40 °C'])
          : () => legend.ramp('Rain and snow, per year', ['#debd85', '#dbd68f', '#73b873', '#217a99', '#331f80'], ['none', '1,000 mm', '4,000 mm']);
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
          palette = new Map(def.items.map((i) => [i.id, opaque(i.color)]));
          drawLegend = () => legend.swatches(def.title, def.items);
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
      const borders = bordersVisible(view.borders, view.layer, !!manifest('countries')?.countries, scrubbing);
      const borderURL = borders ? layerURL('countries', 'country') : null;
      const [elevation, normal, mask, data, cat, wind, current, border] = await Promise.all([
        store.load(elevationURL, ELEVATION),
        normalURL ? store.load(normalURL, { min: -1, max: 1 }) : null,
        maskURL ? store.load(maskURL, { min: 0, max: 255 }) : null,
        dataURL ? store.load(dataURL, dataInfo) : null,
        catURL ? store.load(catURL, { min: 0, max: 255 }) : null,
        windURL ? store.load(windURL, { min: -1, max: 1 }) : null,
        currentURL ? store.load(currentURL, { min: -1, max: 1 }) : null,
        borderURL ? store.load(borderURL, { min: 0, max: 255 }) : null,
      ]);
      loaded();
      if (generation !== displayGeneration) return; // a newer request won
      if (Number.isNaN(sea)) sea = estimateSea(elevation);
      uniforms.uElev.value = elevation.texture;
      uniforms.uElevTexel.value = 1 / elevation.width;
      uniforms.uSeaLevel.value = sea;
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
      uniforms.uMode.value = mode;
      uniforms.uLandOnly.value = landOnly ? 1 : 0;
      if (border) uniforms.uBorder.value = border.texture;
      uniforms.uBorders.value = border ? 1 : 0;
      Object.assign(shown, { elevation, sea, wind, current, source, borders: border !== null });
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
        rainScale: season === 'annual' ? 1 : 2,
        biome: null,
        zone: null,
        ice: null,
        people: null,
        culture: null,
        score: null,
        limit: null,
        country: null,
        plate: null,
        plateStage: tectonic,
        climateStage: climate,
      };
      probeData = next;
      type Slot = 'temp' | 'rain' | 'biome' | 'zone' | 'ice' | 'people' | 'culture' | 'score' | 'limit' | 'country' | 'plate';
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
          want('temp', climate, `temperature${season === 'annual' ? 'Mean' : season}`, { min: -80, max: 80 });
          want('rain', climate, `precipitation${season === 'annual' ? 'Annual' : season}`, { min: 0, max: 8000 });
          // These two only matter on their own layers; the others are read out everywhere.
          if (view.layer === 'koppen' && manifest(climate)?.koppen) want('zone', climate, 'koppen', { min: 0, max: 255 });
          if (view.layer === 'ice') want('ice', climate, 'ice', { min: 0, max: 4000 });
        }
        if (manifest('biomes')?.biomes) want('biome', 'biomes', 'biome', { min: 0, max: 255 });
        if (manifest('habitability')) {
          want('score', 'habitability', 'habitability', { min: 0, max: 1 });
          want('limit', 'habitability', 'limit', { min: 0, max: 255 });
        }
        if (manifest('countries')?.countries) want('country', 'countries', 'country', { min: 0, max: 255 });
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
    world.manifests.set(stage, m);
    if (stage === 'drift' && m.frames) timeline.setFrames(m.frames.myr, false);
    if (stage === 'hydrology') {
      const data = await api.rivers(key);
      if (world.keys.hydrology === key) rivers = { key, data: data.rivers };
    }
    if (stage === 'countries') {
      const data = await api.roads(key);
      if (world.keys.countries === key) roads = { key, data: data.roads };
    }
    queueDisplay();
  }

  function adopt(keys: Record<string, string>): void {
    for (const stage of Object.keys(keys)) {
      if (world.keys[stage] !== keys[stage]) world.manifests.delete(stage);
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
    history.replaceState(null, '', `#${encodeHash(params, defaults)}`);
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
        timeline.setFrames([...world.liveMyr], true);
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
    if (key === 'layer' || key === 'season' || key === 'textureSize' || key === 'flow' || key === 'currents' || key === 'borders') queueDisplay();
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

  const toolbar = new Toolbar(el('toolbar'), view, viewChanged);

  const timeline = new Timeline(el('timeline'), (index) => {
    frameIndex = index;
    queueDisplay();
  });

  /** After settings were replaced wholesale: an opened file, a pasted link, a new seed. */
  const refreshInputs = () => {
    seedInput.value = String(params.seed);
    settings.refresh();
    syncChrome();
  };

  seedInput.addEventListener('input', () => {
    params.seed = seedInput.value;
    importId = null;
    syncChrome();
    queuePlan();
  });
  seedInput.addEventListener('keydown', (e) => {
    if (e.key === 'Enter') void generate();
  });
  el('random-seed').addEventListener('click', () => {
    importId = null;
    params.seed = randomSeed();
    refreshInputs();
    queuePlan();
  });
  el('copy-link').addEventListener('click', async () => {
    history.replaceState(null, '', `#${encodeHash(params, defaults)}`);
    try {
      await navigator.clipboard.writeText(location.href);
      setStatus('Link copied. It carries the seed and every setting.', 'info', 6);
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
  const saveButton = el<HTMLButtonElement>('save');
  const saveMenu = el<HTMLDivElement>('save-menu');
  const saveItems = [...saveMenu.querySelectorAll<HTMLButtonElement>('[data-save]')];
  const showSaveMenu = (open: boolean) => {
    saveMenu.hidden = !open;
    saveButton.setAttribute('aria-expanded', String(open));
  };
  saveButton.addEventListener('click', () => {
    showSaveMenu(saveMenu.hidden);
    if (!saveMenu.hidden) saveItems[0]?.focus();
  });
  for (const item of saveItems) {
    item.addEventListener('click', () => {
      showSaveMenu(false);
      const what = item.dataset.save ?? '';
      const stage = [...schema.stages].reverse().find((s) => manifest(s));
      if (what === 'picture') {
        void savePicture();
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
  saveMenu.addEventListener('keydown', (e) => {
    const at = saveItems.indexOf(document.activeElement as HTMLButtonElement);
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      saveItems[(at + (e.key === 'ArrowDown' ? 1 : -1) + saveItems.length) % saveItems.length].focus();
    }
  });
  document.addEventListener('pointerdown', (e) => {
    if (!saveMenu.hidden && !(e.target as HTMLElement).closest('.menu-wrap')) showSaveMenu(false);
  });
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && !saveMenu.hidden) {
      showSaveMenu(false);
      saveButton.focus();
    }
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

  addEventListener('hashchange', () => {
    importId = null;
    Object.assign(params, decodeHash(location.hash, defaults));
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
  }
}

void boot();
