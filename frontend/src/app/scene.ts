import * as THREE from 'three';
import { cultureColor, mapLabels, toHex, type MapLabel } from '../countries';
import { Globe } from '../globe/globe';
import { eraRows, eraTowns } from '../history';
import { Map2D } from '../map2d/map2d';
import { greatCircle, routeLegs } from '../measure';
import { monthDeclination } from '../months';
import { ArrowOverlay, PathOverlay, RingOverlay, type Ring } from '../overlays/arrows';
import { chronicleLabels } from '../chronicle';
import { LAIR_COLOR, lairLabels } from '../lairs';
import { bestiaryNow } from './folk';
import { advance, clockOfSun, sunLongitude } from '../daytime';
import { clockTime, moonsNow, moonText, phaseIconSVG, type MoonNow } from '../moons';
import { moonShade, moonShadeText, shadowNow } from '../eclipses';
import { NOTE_COLOR, noteLabels } from '../notes';
import { faithColor } from '../faiths';
import { FlowOverlay } from '../overlays/flow';
import { LabelOverlay } from '../overlays/labels';
import { MeasureOverlay } from '../overlays/measure';
import { crossesEdge, globeProjector, mapProjector, type Projector } from '../overlays/projector';
import { RegionOverlay } from '../overlays/region';
import { CapitalOverlay, LaneOverlay, PlateOverlay, RiverOverlay, RoadOverlay } from '../overlays/rivers';
import { SculptOverlay } from '../overlays/sculpt';
import { TradeOverlay } from '../overlays/trade';
import { drawAtlas } from '../patterns';
import { migrations } from '../peoples';
import { regionOutline } from '../region';
import { createUniforms, type Uniforms } from '../shading';
import { hubs } from '../trade';
import { sampleScalar, TextureStore, type Layer } from '../textures';
import { Legend } from '../ui/legend';
import type { App } from './app';
import { el } from './dom';

export interface Scene {
  canvas: HTMLCanvasElement;
  /** The element around the planet view; the tools mark it while they are out. */
  stageEl: HTMLElement;
  renderer: THREE.WebGLRenderer;
  uniforms: Uniforms;
  globe: Globe;
  map: Map2D;
  store: TextureStore;
  legend: Legend;
  labelOverlay: LabelOverlay;
  /** lon/lat under a point given in canvas pixels, or null off the planet. */
  pick(x: number, y: number): [number, number] | null;
  /** Where the pinned spot is on screen right now, in canvas pixels, or null when it is out of sight. */
  pinScreen(): [number, number] | null;
  /** Pixels per degree at the middle of the view. */
  scaleNow(): number;
  rebuildOverlays(): void;
  /** Rebuilds the overlays before the next frame, once however often it is asked. */
  queueOverlays(): void;
  applyView(): void;
  applySun(): void;
  /** The longitude the star stands over in the picture as drawn, in radians. */
  sunLonNow(): number;
  /** The clock's time in days: its day and the hour at longitude 0, as the picture shows it. */
  timeNow(): number;
  /** The moons as they stand at the clock's time; none on a world without one. */
  moonsNow(): MoonNow[];
  renderFrame(): void;
}

/** The picture: the renderer, the globe and the flat map, and the lines, names and pin drawn over them. */
export function createScene(app: App): Scene {
  const { params, view, world, shown, measure, edit, sculpt, regionTool, reducedMotion, state, historyNow, eraShown, radiusKm, monthNow } = app;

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
  // Peoples on the move, drawn on the Cultures layer.
  const migrationOverlay = new ArrowOverlay();
  // Rings around places a layer picks out: the market hubs on the Wealth layer.
  const ringOverlay = new RingOverlay();
  // The ways the pilgrims take to their holy cities, drawn on the Religion layer.
  const pilgrimOverlay = new PathOverlay();
  const measureOverlay = new MeasureOverlay();
  const regionOverlay = new RegionOverlay();
  const sculptOverlay = new SculptOverlay();
  // Names sit in their own layer between the picture and the controls.
  const labelRoot = document.createElement('div');
  labelRoot.className = 'map-labels';
  canvas.after(labelRoot);
  const labelOverlay = new LabelOverlay(labelRoot);
  const NO_LABELS: MapLabel[] = [];
  let named: { key: string; political: boolean; places: boolean; sights: boolean; deposits: boolean; relics: string; labels: MapLabel[] } | null = null;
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
    parent.add(riverOverlay.group, laneOverlay.group, tradeOverlay.group, migrationOverlay.group, pilgrimOverlay.group, ringOverlay.group, roadOverlay.group, plateOverlay.group, capitalOverlay.group, measureOverlay.group, regionOverlay.group, sculptOverlay.group, windOverlay.group, currentOverlay.group);
    const proj = projector();
    const final = state.frameIndex === null;

    if (view.rivers && final && state.rivers && state.rivers.key === world.keys.hydrology && shown.source === 'erosion') {
      riverOverlay.build(state.rivers.data, proj, resolution);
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
    // In an era of the past its states are named and their seats ringed, with the towns that stood then.
    const era = eraShown();
    const past = era !== null ? historyNow() : undefined;
    const states = past ? eraRows(past, era!) : (political?.countries ?? []);
    const townsNow = past ? eraTowns(past, era!) : (political?.cities ?? []);
    // The measure tool needs the towns, the roads and the sea routes in sight, whatever the switches say.
    const measuring = measure.on && finished && !past && !!political?.countries;
    // The edit tool renames towns and countries, so those are in sight too.
    const editing = edit.on && finished && !past && !!political?.countries;
    const net = finished && state.roads && state.roads.key === world.keys.countries ? state.roads : null;
    if ((view.roads || measuring) && net) roadOverlay.build(net.data, proj, resolution);
    else roadOverlay.clear();
    if ((view.lanes || measuring) && net?.lanes.length) {
      laneOverlay.build(net.lanes, proj, resolution);
      if (view.night) laneOverlay.setOpacity(0.38);
    } else {
      laneOverlay.clear();
    }
    const trade = app.tradeNow();
    // The routes, and across them the roads a quarrel over land has closed.
    if (view.trade && finished && !past && trade?.trade && trade.goods) tradeOverlay.build(trade.trade.links, trade.goods, proj, resolution, trade.trade.closed ?? []);
    else tradeOverlay.clear();
    const moves = view.layer === 'culture' && finished && !past && political?.cultures ? migrations(political.cultures) : [];
    if (moves.length) migrationOverlay.build(moves.map((m) => ({ from: m.from, to: m.to, color: toHex(cultureColor(m.culture)) })), proj, resolution);
    else migrationOverlay.clear();
    const rings: Ring[] = [];
    if (view.layer === 'wealth' && finished && !past) for (const t of hubs(trade?.trade?.towns)) rings.push({ lon: t.lon, lat: t.lat, color: '#ffd24a' });
    // The chronicle's places: holy ones with the faiths, ruins with the sights.
    const chronicle = finished && !past ? world.manifests.get('chronicle')?.chronicle : undefined;
    const faiths = world.manifests.get('faiths')?.faiths?.faiths ?? [];
    const withHoly = !!chronicle && view.layer === 'religion';
    const withRuins = !!chronicle && view.sights;
    const withMinorities = !!chronicle?.tongues && view.layer === 'languages';
    if (withHoly) {
      for (const p of chronicle!.holy) rings.push({ lon: p.lon, lat: p.lat, color: toHex(faithColor(p.faith, faiths)), radius: p.kind === 'city' ? 0.9 : 0.55 });
      pilgrimOverlay.build(chronicle!.routes.map((r) => ({ points: r.points, color: toHex(faithColor(r.faith, faiths)) })), proj, resolution);
    } else {
      pilgrimOverlay.clear();
    }
    if (withRuins) for (const r of chronicle!.ruins) rings.push({ lon: r.lon, lat: r.lat, color: '#cbbd9f', radius: 0.4 });
    // The lairs of the monsters, with the sights of the world as it is today.
    const lairs = finished && !past && view.sights && political?.countries ? (bestiaryNow(app)?.lairs ?? []) : [];
    for (const l of lairs) rings.push({ lon: l.lon, lat: l.lat, color: LAIR_COLOR, radius: 0.45 });
    if (withMinorities) for (const m of chronicle!.tongues!.minorities) rings.push({ lon: m.lon, lat: m.lat, color: toHex(cultureColor(m.culture)), radius: 0.6 });
    // The user's own pins, on every layer of the finished planet.
    const pins = final ? app.tools.notesNow() : [];
    for (const n of pins) rings.push({ lon: n.lon, lat: n.lat, color: NOTE_COLOR, radius: 0.5 });
    if (rings.length) ringOverlay.build(rings, proj, resolution);
    else ringOverlay.clear();
    if (measuring && measure.ends.length) {
      const [a, b] = measure.ends;
      const legs = typeof measure.road === 'object' && measure.road ? routeLegs(measure.road) : [];
      measureOverlay.build(measure.ends, b ? greatCircle(a, b) : [], legs, proj, resolution);
    } else {
      measureOverlay.clear();
    }
    if (regionTool.on && regionTool.centre) {
      const [lon, lat] = regionTool.centre;
      regionOverlay.build(regionOutline(lon, lat, app.tools.regionSizeKm(), radiusKm()), proj, resolution);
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
    const relics = `${withHoly || withRuins || withMinorities ? world.keys.chronicle : ''}/${withHoly}/${withRuins}/${withMinorities}/${pins.length ? String(app.params.notes) : ''}/${lairs.length}/${lairs[0]?.name ?? ''}`;
    if (political && (withBorders || withPlaces || withSights || withDeposits || withHoly || withRuins || withMinorities || pins.length || lairs.length)) {
      // The same list for the same world, era and switches, so the names are only rebuilt when one of those changes.
      const key = `${political.key}/${era ?? 'now'}`;
      if (named?.key !== key || named.political !== withBorders || named.places !== withPlaces || named.sights !== withSights || named.deposits !== withDeposits || named.relics !== relics) {
        const labels = mapLabels(
          withBorders ? states : [],
          withBorders ? townsNow : [],
          withPlaces ? political.features! : [],
          withSights ? political.sights! : [],
          political.radiusKm,
          // Deposits are named for the countries of today.
          withDeposits && !past ? political.deposits! : [],
        );
        labels.push(...noteLabels(pins), ...chronicleLabels(chronicle, withRuins, withHoly, withMinorities), ...lairLabels(lairs));
        named = { key, political: withBorders, places: withPlaces, sights: withSights, deposits: withDeposits, relics, labels };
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
    uniforms.uClouds.value = view.clouds && state.cloudsReady ? 1 : 0;
    applySun();
    globe.night = map.night = view.night;
    if (!view.night) view.clockPlaying = false;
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
    // A clock, where one is set, says where the star stands; without one it follows the view.
    globe.sunLon = map.sunLon = view.night && view.clock !== null ? sunLongitude(view.clock) : null;
  }

  /** The longitude the star stands over in the picture as drawn, in radians. */
  function sunLonNow(): number {
    const sun = uniforms.uSun.value as THREE.Vector3;
    return Math.atan2(sun.x, sun.z);
  }

  const timeNow = () => clockTime(view.clockDay, view.clock ?? clockOfSun(sunLonNow()));
  const skyMoons = () => moonsNow(app.manifest('nature')?.calendar, timeNow(), globe.declination);

  /** A moon's shadow on the planet, for the shading: where it falls against the star, and how wide it is. */
  function castShadow(on: boolean): void {
    const size = uniforms.uEclipseSize.value as THREE.Vector2;
    const shadow = on ? shadowNow(app.manifest('nature')?.calendar, timeNow()) : null;
    if (!shadow) {
      if (size.x !== 0) size.set(0, 0);
      return;
    }
    // East and north of the place the star stands over.
    const lon = sunLonNow();
    const sd = Math.sin(globe.declination);
    const cd = Math.cos(globe.declination);
    (uniforms.uEclipse.value as THREE.Vector3).set(
      shadow.x * Math.cos(lon) - shadow.y * sd * Math.sin(lon),
      shadow.y * cd,
      -shadow.x * Math.sin(lon) - shadow.y * sd * Math.cos(lon),
    );
    size.set(shadow.penumbra, Math.abs(shadow.umbra));
  }

  // The running clock: moved on with every frame, and the readout with it a few times a second.
  let clockAt = 0;
  let clockSaid = 0;
  function tickClock(): void {
    const now = performance.now();
    if (!view.night || !view.clockPlaying) {
      clockAt = 0;
      return;
    }
    if (clockAt) {
      const before = view.clock ?? clockOfSun(sunLonNow());
      view.clock = advance(before, Math.min(now - clockAt, 250));
      // Past midnight at longitude 0 a new day begins, and the moons move on.
      if (view.clock < before) {
        view.clockDay += 1;
        // The Weather layer shows the day's weather: a new day, a new picture.
        if (view.layer === 'weather') app.display.queueDisplay();
      }
      applySun();
      app.controls.toolbar.refreshClock();
      if (now - clockSaid > 250) {
        clockSaid = now;
        app.probe.queueProbe();
        app.places.refreshTides();
      }
    }
    clockAt = now;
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
    migrationOverlay.setResolution(resolution);
    ringOverlay.setResolution(resolution);
    pilgrimOverlay.setResolution(resolution);
    measureOverlay.setResolution(resolution);
    regionOverlay.setResolution(resolution);
    sculptOverlay.setResolution(resolution);
  }
  new ResizeObserver(resize).observe(canvas.parentElement!);
  resize();

  const pinEl = el('pin');
  /** lon/lat under a point given in canvas pixels, or null off the planet. */
  const pick = (x: number, y: number) =>
    view.view === 'map' ? map.pick(x, y) : globe.pick(new THREE.Vector2((x / canvas.clientWidth) * 2 - 1, 1 - (y / canvas.clientHeight) * 2), lift);

  /** Where the pinned spot is on screen right now, in canvas pixels, or null when it is out of sight. */
  const pinScreen = () => {
    if (!state.pin || !shown.elevation) return null;
    return view.view === 'globe' ? globe.screen(state.pin[0], state.pin[1], lift(state.pin[0], state.pin[1]) + 0.012) : map.screen(state.pin[0], state.pin[1]);
  };

  const stageEl = el('stage');
  const scaleNow = () => (view.view === 'globe' ? globe.pixelsPerDegree() : map.pixelsPerDegree());

  // The moons: balls round the globe, and on the flat map a mark over the place each stands above.
  const moonBox = document.createElement('div');
  moonBox.className = 'moon-marks';
  moonBox.setAttribute('aria-hidden', 'true');
  stageEl.append(moonBox);
  const moonMarks: { node: HTMLElement; face: string }[] = [];
  function placeMoons(): void {
    const moons = view.night && state.frameIndex === null ? skyMoons() : [];
    castShadow(moons.length > 0);
    const calendar = app.manifest('nature')?.calendar;
    const time = timeNow();
    const shades = moons.map((m) => moonShade(calendar, m.k, time));
    globe.setMoons(view.view === 'globe' ? moons.map((m, k) => (shades[k] > 0 ? { ...m, shade: shades[k] } : m)) : []);
    const flat = view.view === 'map' ? moons : [];
    while (moonMarks.length < flat.length) {
      const node = document.createElement('div');
      node.className = 'moon-mark';
      moonBox.append(node);
      moonMarks.push({ node, face: '' });
    }
    moonMarks.forEach((mark, k) => {
      const m = flat[k];
      const at = m ? map.screen(m.lon, m.lat) : null;
      mark.node.hidden = !at;
      if (!m || !at) return;
      // The face changes slowly: it is drawn anew only when the phase has moved on.
      const dark = Math.round(shades[k] * 10);
      const face = `${k}/${Math.round(m.phase * 200)}/${moons.length}/${dark}`;
      if (mark.face !== face) {
        mark.face = face;
        mark.node.innerHTML = `${phaseIconSVG(m.phase, 18)}<span>${moons.length === 1 ? 'Moon' : m.name}</span>`;
        mark.node.title = dark > 0 ? `${moonText(m)} · ${moonShadeText(shades[k], moons.length, m.k)}` : moonText(m);
        mark.node.classList.toggle('moon-mark-dark', dark >= 5);
      }
      mark.node.style.transform = `translate(${Math.round(at[0])}px, ${Math.round(at[1])}px)`;
    });
  }

  function renderFrame(): void {
    tickClock();
    placeMoons();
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
    if (pinEl.dataset.label !== state.pinLabel) pinEl.dataset.label = state.pinLabel;
    if (at) pinEl.style.transform = `translate(${Math.round(at[0])}px, ${Math.round(at[1])}px)`;
  }
  renderer.setAnimationLoop(renderFrame);

  return { canvas, stageEl, renderer, uniforms, globe, map, store, legend, labelOverlay, pick, pinScreen, scaleNow, rebuildOverlays, queueOverlays, applyView, applySun, sunLonNow, timeNow, moonsNow: skyMoons, renderFrame };
}
