import { api, type RegionData, type RegionLair, type TownPlan } from '../api/client';
import { LAIR_COLOR, LAIR_MARK, lairLine } from '../lairs';
import { decodePNG } from '../api/png';
import { defaultRelief, RELIEF_STEPS, reliefText, surfaceMetres, type Ground } from '../relief3d';
import { hexKmFor, kmText, latLonText, probeLines, RegionCamera, regionBiomes, regionFound, riverWidth, ruinLine, ruinsByRank, scaleBar, whole, type RegionProbe } from '../region';
import type { Found } from '../search';
import { base64, fileSlug, foundryScene, packReadme, regionGrid, sceneSide, townGrid, universalVTT, zipStore, type PackFile, type SceneGrid } from '../tabletop';
import { planContentsText, planFounded, townNear, townPlanSVG } from '../townplan';
import { h } from './controls';
import { createTownPlanDialog, type TownPlanDialog } from './townplandialog';
import { ICONS } from './icons';
import { Region3D } from './region3d';
import { areaText, distanceText, heightText, lengthText } from '../units';

export interface RegionViewActions {
  /** Back to the planet. */
  close(): void;
  /** Say something on the status line. */
  status(text: string, tone?: 'info' | 'error', seconds?: number): void;
  /** Save a file. */
  download(url: string, name?: string): void;
  /** What the atlas page of a region is headed with: the planet's seed. */
  title(): string;
  /** The name the open region is kept under, "" when kept without one, null when it is not kept. */
  keptAs(): string | null;
  /** Keep the open region under a name, or let it go again. */
  keep(name: string | null): void;
}

const LAYERS: { id: string; name: string }[] = [
  { id: 'terrain', name: 'Terrain' },
  { id: 'biome', name: 'Biomes' },
  { id: 'temperature', name: 'Temperature' },
  { id: 'precipitation', name: 'Rain' },
];

type Switch = 'rivers' | 'borders' | 'towns' | 'fields' | 'sights' | 'names';
const SWITCHES: { id: Switch; name: string; title: string }[] = [
  { id: 'rivers', name: 'Rivers', title: 'Rivers' },
  { id: 'borders', name: 'Borders', title: 'Country borders and names' },
  { id: 'towns', name: 'Towns', title: 'Towns and villages, roads, tracks, bridges and sea lanes' },
  { id: 'fields', name: 'Fields', title: 'The farmland around the towns and villages' },
  { id: 'sights', name: 'Sights', title: 'Peaks, falls, gorges, lakes and islands, and the ruins the history left' },
  { id: 'names', name: 'Names', title: 'Names of seas, rivers, ranges and lands' },
];

/** Rivers are drawn in a few widths: each class is one path. */
const RIVER_CLASSES = [0.5, 2, 8, 30, 120, 500, 2000, Infinity];
const WATER_KINDS = new Set(['ocean', 'sea', 'lake', 'river', 'strait', 'trench']);

/** Where the things of a region stand on the screen: as the flat view's camera has them, or the relief model's. */
interface Stand {
  width: number;
  height: number;
  /** How much closer the view is than the whole region in sight. */
  zoomed: number;
  toScreen(x: number, y: number): [number, number];
}

const flatStand = (cam: RegionCamera): Stand => ({ width: cam.width, height: cam.height, zoomed: cam.scale / cam.fitScale(), toScreen: (x, y) => cam.toScreen(x, y) });

type Box = [number, number, number, number];
const overlaps = (a: Box, b: Box) => a[0] < b[2] && b[0] < a[2] && a[1] < b[3] && b[1] < a[3];

/** A region full-screen over the planet: its pictures, its rivers, towns and sights, and a readout under the pointer. */
export class RegionView {
  private data: RegionData | null = null;
  private cam = new RegionCamera(1);
  private layer = 'terrain';
  private on: Record<Switch, boolean> = { rivers: true, borders: true, towns: true, fields: true, sights: true, names: true };
  private tracks = new Path2D();
  private keepBox: HTMLElement;
  private images = new Map<string, HTMLImageElement>();
  private rivers: { q: number; path: Path2D }[] = [];
  private roads = new Path2D();
  private lanes = new Path2D();
  private canvas: HTMLCanvasElement;
  private ctx: CanvasRenderingContext2D;
  private title: HTMLElement;
  private subtitle: HTMLElement;
  private layerBar: HTMLElement;
  private switchBar: HTMLElement;
  private facts: HTMLElement;
  private readout: HTMLElement;
  private scale: HTMLElement;
  private loading: HTMLElement;
  private queued = false;
  /** What Find last found here, ringed until the next find or the next region. */
  private spot: { x: number; y: number; name: string } | null = null;
  private found: { id: string; list: Found[] } | null = null;
  private dpr = 1;
  private pointers = new Map<number, { x: number; y: number; moved: boolean }>();
  private pinch: { dist: number; mid: [number, number] } | null = null;
  private probeTimer = 0;
  private probeAbort: AbortController | null = null;
  private probeAt = '';
  private probes = new Map<string, RegionProbe>();
  private planDialog: TownPlanDialog;
  private planAbort: AbortController | null = null;
  /** The lairs of monsters on the open region, once the server has said them. */
  private lairs: RegionLair[] = [];
  private lairsAbort: AbortController | null = null;
  /** Flat, as a map, or as a relief model that is turned and tilted. */
  private mode: 'flat' | 'relief' = 'flat';
  private model: Region3D | null = null;
  /** The surface the model is shaped from, and the region it is of. */
  private ground: { id: string; ground: Ground } | null = null;
  private groundAbort: AbortController | null = null;
  private relief = 1;
  /** The picture laid over the model: the layer with its fields, borders, rivers and roads. */
  private drape = document.createElement('canvas');
  private drapeStale = true;
  /** The names over the model. */
  private over: HTMLCanvasElement;
  private overCtx: CanvasRenderingContext2D;
  private modeBar: HTMLElement;
  private reliefBox: HTMLElement;
  private reliefInput: HTMLInputElement;
  private reliefSays: HTMLElement;

  constructor(
    private root: HTMLElement,
    private actions: RegionViewActions,
  ) {
    root.hidden = true;
    this.planDialog = createTownPlanDialog(root, (url, name) => this.actions.download(url, name));
    this.canvas = h('canvas', 'region-canvas');
    this.canvas.setAttribute('aria-label', 'The region, worked out at fine detail');
    this.canvas.tabIndex = 0;
    this.ctx = this.canvas.getContext('2d')!;
    this.over = h('canvas', 'region-canvas region-over');
    this.over.setAttribute('aria-hidden', 'true');
    this.over.hidden = true;
    this.overCtx = this.over.getContext('2d')!;

    const bar = h('header', 'region-bar');
    const back = h('button', 'btn region-back');
    back.type = 'button';
    back.innerHTML = ICONS.planet;
    back.append(h('span', '', 'Planet'));
    back.setAttribute('aria-label', 'Back to the planet');
    back.title = 'Back to the planet (Esc)';
    back.addEventListener('click', () => this.actions.close());
    const heading = h('div', 'region-heading');
    this.title = h('h2', '');
    this.subtitle = h('p', '');
    heading.append(this.title, this.subtitle);
    this.modeBar = h('div', 'seg');
    this.modeBar.setAttribute('role', 'radiogroup');
    this.modeBar.setAttribute('aria-label', 'View');
    for (const [mode, name, title] of [
      ['flat', 'Flat', 'The region as a map'],
      ['relief', '3D', 'The region as a relief model: drag to turn and tilt it, drag with the right button or two fingers to move over it'],
    ] as const) {
      const b = h('button', '', name);
      b.type = 'button';
      b.title = title;
      b.dataset.mode = mode;
      b.setAttribute('role', 'radio');
      b.addEventListener('click', () => this.setMode(mode));
      this.modeBar.append(b);
    }
    this.layerBar = h('div', 'seg');
    this.layerBar.setAttribute('role', 'radiogroup');
    this.layerBar.setAttribute('aria-label', 'Layer');
    this.switchBar = h('div', 'seg');
    this.switchBar.setAttribute('role', 'group');
    this.switchBar.setAttribute('aria-label', 'Show');
    const saves = h('div', 'region-saves');
    const savePicture = h('button', 'btn');
    savePicture.type = 'button';
    savePicture.innerHTML = ICONS.download;
    savePicture.append(h('span', '', 'Picture'));
    savePicture.setAttribute('aria-label', 'Save a picture');
    savePicture.title = 'Save this layer, with what is drawn over it, as a PNG';
    savePicture.addEventListener('click', () => void this.savePicture());
    const saveHeight = h('button', 'btn');
    saveHeight.type = 'button';
    saveHeight.innerHTML = ICONS.download;
    saveHeight.append(h('span', '', 'Heightmap'));
    saveHeight.setAttribute('aria-label', 'Save the heightmap');
    saveHeight.title = 'Save the ground as a 16-bit greyscale heightmap: −12,000 m black, +12,000 m white';
    saveHeight.addEventListener('click', () => this.data && this.actions.download(api.regionHeightmapURL(this.data.id)));
    // The region as a page for print: the style, then the page.
    const atlasStyle = h('select', 'region-atlas-style');
    atlasStyle.setAttribute('aria-label', 'Atlas style');
    for (const [value, text] of [
      ['parchment', 'Parchment'],
      ['ink', 'Ink'],
      ['hex', 'Hex map'],
    ]) {
      const o = h('option', '', text);
      o.value = value;
      atlasStyle.append(o);
    }
    const saveAtlas = h('button', 'btn');
    saveAtlas.type = 'button';
    saveAtlas.innerHTML = ICONS.download;
    saveAtlas.append(h('span', '', 'Atlas page'));
    saveAtlas.setAttribute('aria-label', 'Save an atlas page');
    const atlasTitle = () => {
      const km = this.data ? hexKmFor(this.data.sizeKm) : 0;
      saveAtlas.title = atlasStyle.value === 'hex' ? `Save the region as a hex map for the table, an SVG${km ? `: a hex is ${distanceText(km)} across` : ''}` : 'Save the region as a page for print, an SVG, with its villages, fields, tracks and bridges';
    };
    // The key to the hex map: a table of its hexes, beside the page.
    const hexKeys = (['csv', 'json', 'md'] as const).map((format) => {
      const b = h('button', 'btn region-hexkey');
      b.type = 'button';
      b.innerHTML = ICONS.download;
      b.append(h('span', '', format === 'md' ? 'Hex tables' : `Hex key ${format.toUpperCase()}`));
      const about = format === 'csv' ? 'Save the hex key as a table for a spreadsheet' : format === 'json' ? 'Save the hex key as JSON for a tool' : 'Save the encounters and rumours of every hex as a booklet';
      b.setAttribute('aria-label', about);
      b.title =
        format === 'md'
          ? `${about}, in Markdown: a d6 of encounters for each numbered hex and what is told of it, made from its hazards, ruins, quarrels and trade`
          : `${about}: a row for every numbered hex, with its terrain, river, road, settlement, sights, ruin and minority people, and its encounters and rumours`;
      b.hidden = true;
      b.addEventListener('click', () => this.data && this.actions.download(api.regionHexKeyURL(this.data.id, format)));
      return b;
    });
    atlasStyle.addEventListener('change', () => {
      for (const b of hexKeys) b.hidden = atlasStyle.value !== 'hex';
    });
    atlasStyle.addEventListener('change', atlasTitle);
    saveAtlas.addEventListener('pointerenter', atlasTitle);
    saveAtlas.addEventListener('focus', atlasTitle);
    saveAtlas.addEventListener('click', () => this.data && this.actions.download(api.regionAtlasURL(this.data.id, atlasStyle.value as 'parchment' | 'ink' | 'hex', this.actions.title())));
    // Everything a virtual tabletop wants of the region, in one ZIP.
    const savePack = h('button', 'btn');
    savePack.type = 'button';
    savePack.innerHTML = ICONS.download;
    savePack.append(h('span', '', 'Tabletop pack'));
    savePack.setAttribute('aria-label', 'Save a tabletop pack');
    savePack.title = 'Save the region for a virtual tabletop, a ZIP: the map as a scene with its grid set (Foundry and Universal VTT), the street plan of each town as a scene, the hex map, its key, and encounters and rumours for every hex';
    savePack.addEventListener('click', () => {
      if (savePack.disabled) return;
      savePack.disabled = true;
      void this.saveTabletop().finally(() => (savePack.disabled = false));
    });
    saves.append(savePicture, saveHeight, atlasStyle, saveAtlas, ...hexKeys, savePack);
    this.keepBox = h('div', 'region-keep');
    bar.append(back, heading, this.modeBar, this.layerBar, this.switchBar, saves, this.keepBox);

    this.facts = h('aside', 'region-facts');
    this.facts.setAttribute('aria-label', 'About this region');
    this.readout = h('div', 'region-readout');
    this.readout.setAttribute('aria-live', 'polite');
    this.readout.hidden = true;
    this.scale = h('div', 'region-scale');
    this.loading = h('p', 'region-loading', 'Drawing…');
    this.loading.hidden = true;
    // How high the relief model stands: true to scale, or so many times higher.
    this.reliefBox = h('label', 'region-relief');
    this.reliefBox.hidden = true;
    this.reliefInput = h('input', '');
    this.reliefInput.type = 'range';
    this.reliefInput.min = '0';
    this.reliefInput.max = String(RELIEF_STEPS.length - 1);
    this.reliefInput.step = '1';
    this.reliefInput.setAttribute('aria-label', 'Relief');
    this.reliefInput.title = 'How many times higher than true the ground is drawn';
    this.reliefSays = h('output', '');
    this.reliefInput.addEventListener('input', () => {
      this.relief = RELIEF_STEPS[Number(this.reliefInput.value)] ?? this.relief;
      this.model?.setRelief(this.relief);
      this.paintRelief();
      this.queueFrame();
    });
    this.reliefBox.append(h('span', '', 'Relief'), this.reliefInput, this.reliefSays);

    const zoom = h('div', 'region-zoom');
    zoom.setAttribute('role', 'group');
    zoom.setAttribute('aria-label', 'Zoom');
    const zoomButton = (icon: string, label: string, act: () => void) => {
      const b = h('button', 'btn icon');
      b.type = 'button';
      b.innerHTML = ICONS[icon];
      b.setAttribute('aria-label', label);
      b.title = label;
      b.addEventListener('click', () => {
        act();
        this.queue();
      });
      return b;
    };
    zoom.append(
      zoomButton('plus', 'Zoom in', () => this.zoomBy(1.5)),
      zoomButton('minus', 'Zoom out', () => this.zoomBy(1 / 1.5)),
      zoomButton('recentre', 'Show the whole region', () => this.wholeView()),
    );

    root.append(this.canvas, this.over, bar, this.facts, this.readout, this.scale, this.reliefBox, zoom, this.loading);
    this.paintMode();
    this.listen();
    new ResizeObserver(() => this.resize()).observe(root);
    new ResizeObserver(() => root.style.setProperty('--bar', `${bar.offsetHeight}px`)).observe(bar);
  }

  get isOpen(): boolean {
    return !this.root.hidden;
  }

  open(data: RegionData): void {
    this.data = data;
    this.spot = null;
    this.images.clear();
    this.probes.clear();
    this.probeAt = '';
    this.readout.hidden = true;
    this.cam = new RegionCamera(data.size, this.cam.width, this.cam.height);
    this.paintTitle();
    this.buildLines(data);
    this.paintBars();
    this.paintFacts();
    this.paintKeep();
    this.root.hidden = false;
    this.resize();
    this.load(this.layer);
    if (data.countries) this.load('borders');
    if (data.layers.includes('farmland') && data.stats.farmKm2) this.load('farmland');
    this.groundAbort?.abort();
    this.paintMode();
    if (this.mode === 'relief') this.loadGround();
    this.shown().focus({ preventScroll: true });
    this.loadLairs(data);
  }

  /** Asks where the monsters keep themselves on the region; an older server, and a world without monsters, has none. */
  private loadLairs(data: RegionData): void {
    this.lairs = [];
    this.lairsAbort?.abort();
    if (!data.countries) return;
    const abort = new AbortController();
    this.lairsAbort = abort;
    api.regionLairs(data.id, abort.signal).then(
      (got) => {
        if (this.data !== data || !got.lairs?.length) return;
        this.lairs = got.lairs;
        this.found = null;
        this.paintFacts();
        this.queue();
      },
      () => undefined,
    );
  }

  close(): void {
    this.root.hidden = true;
    this.groundAbort?.abort();
    this.planAbort?.abort();
    this.lairsAbort?.abort();
    this.planDialog.close();
    this.probeAbort?.abort();
    window.clearTimeout(this.probeTimer);
  }

  // ---- what is drawn -------------------------------------------------------

  private buildLines(data: RegionData): void {
    const classes = RIVER_CLASSES.map(() => new Path2D());
    const classOf = (q: number) => RIVER_CLASSES.findIndex((top) => q < top);
    for (const river of data.rivers) {
      const pts = river.points;
      for (let i = 1; i < pts.length; i++) {
        const path = classes[classOf(pts[i - 1][2])];
        path.moveTo(pts[i - 1][0], pts[i - 1][1]);
        path.lineTo(pts[i][0], pts[i][1]);
      }
    }
    // A class is drawn as wide as the water at its middle.
    this.rivers = classes.map((path, k) => {
      const lo = k === 0 ? 0 : RIVER_CLASSES[k - 1];
      const hi = Number.isFinite(RIVER_CLASSES[k]) ? RIVER_CLASSES[k] : lo * 4;
      return { q: Math.sqrt(Math.max(lo, 0.1) * hi), path };
    });
    const lines = (list: [number, number][][]) => {
      const path = new Path2D();
      for (const line of list) {
        line.forEach(([x, y], i) => (i === 0 ? path.moveTo(x, y) : path.lineTo(x, y)));
      }
      return path;
    };
    this.roads = lines(data.roads);
    this.lanes = lines(data.lanes);
    this.tracks = lines(data.tracks ?? []);
  }

  /** The button that keeps the open region with the recipe, and its name while it is kept. */
  paintKeep(): void {
    const kept = this.actions.keptAs();
    const name = h('input', 'region-keep-name');
    name.type = 'text';
    name.maxLength = 40;
    name.placeholder = 'Name this region';
    name.setAttribute('aria-label', 'Name of this region');
    name.value = kept ?? '';
    const keep = h('button', 'btn', kept === null ? 'Keep' : 'Rename');
    keep.type = 'button';
    keep.title = kept === null ? 'Keep this region with the planet: it is saved in the link and the file, and reopened from the regional zoom' : 'Keep it under the name typed';
    keep.addEventListener('click', () => this.actions.keep(name.value));
    name.addEventListener('keydown', (e) => {
      if (e.key === 'Enter') this.actions.keep(name.value);
      e.stopPropagation();
    });
    const parts: HTMLElement[] = [name, keep];
    if (kept !== null) {
      const drop = h('button', 'btn', 'Forget');
      drop.type = 'button';
      drop.title = 'Take this region off the list of kept ones';
      drop.addEventListener('click', () => this.actions.keep(null));
      parts.push(drop);
    }
    this.keepBox.replaceChildren(...parts);
  }

  private load(layer: string): void {
    const data = this.data;
    if (!data || this.images.has(layer)) return;
    const img = new Image();
    this.images.set(layer, img);
    if (layer !== 'borders' && layer !== 'farmland') this.loading.hidden = false;
    img.onload = () => {
      if (this.data !== data) return;
      if (layer === this.layer) this.loading.hidden = true;
      this.queue();
    };
    img.onerror = () => {
      if (this.data !== data) return;
      this.images.delete(layer);
      this.loading.hidden = true;
      this.actions.status('The server did not send that picture of the region. Zoom in on it again.', 'error', 8);
    };
    img.src = api.regionLayerURL(data.id, layer);
  }

  private ready(layer: string): HTMLImageElement | null {
    const img = this.images.get(layer);
    return img && img.complete && img.naturalWidth > 0 ? img : null;
  }

  /** Draws again after what is drawn has changed: the layer, a switch, a picture that came in. */
  private queue(): void {
    this.drapeStale = true;
    this.queueFrame();
  }

  /** Draws again after only the view has moved. */
  private queueFrame(): void {
    if (this.queued || !this.isOpen) return;
    this.queued = true;
    requestAnimationFrame(() => {
      this.queued = false;
      if (this.mode === 'relief') {
        this.drawModel();
        return;
      }
      this.draw(this.ctx, this.cam, this.dpr);
      this.drawSpot(this.ctx, flatStand(this.cam));
      this.paintScale();
    });
  }

  // ---- the relief model ------------------------------------------------------

  /** The canvas that is on show: the map's, or the model's. */
  private shown(): HTMLCanvasElement {
    return this.mode === 'relief' && this.model ? this.model.canvas : this.canvas;
  }

  /** True when the model is shaped from the region that is open. */
  private modelled(): boolean {
    return !!this.model && !!this.data && this.ground?.id === this.data.id;
  }

  private setMode(mode: 'flat' | 'relief'): void {
    if (mode === this.mode) return;
    if (mode === 'relief' && !this.model) {
      try {
        this.model = new Region3D();
      } catch {
        this.actions.status('This browser could not start WebGL for the 3D view of the region.', 'error', 8);
        return;
      }
      this.root.insertBefore(this.model.canvas, this.over);
      this.model.onChange = () => this.queueFrame();
      this.listenModel(this.model.canvas);
    }
    this.mode = mode;
    window.clearTimeout(this.probeTimer);
    this.readout.hidden = true;
    this.probeAt = '';
    this.paintMode();
    this.resize();
    if (mode === 'relief') this.loadGround();
    else this.loading.hidden = !!this.ready(this.layer) || !this.images.has(this.layer);
    this.queue();
    this.shown().focus({ preventScroll: true });
  }

  /** Shows the canvas of the view picked, and what goes with it. */
  private paintMode(): void {
    const relief = this.mode === 'relief';
    this.canvas.hidden = relief;
    this.over.hidden = !relief;
    if (this.model) this.model.canvas.hidden = !relief;
    this.scale.hidden = relief;
    for (const b of this.modeBar.querySelectorAll('button')) b.setAttribute('aria-checked', String(b.dataset.mode === this.mode));
    this.paintRelief();
  }

  private paintRelief(): void {
    this.reliefBox.hidden = this.mode !== 'relief' || !this.modelled();
    this.reliefInput.value = String(Math.max(0, RELIEF_STEPS.indexOf(this.relief)));
    this.reliefSays.textContent = reliefText(this.relief);
  }

  /** Fetches the surface of the open region and shapes the model from it. */
  private loadGround(): void {
    const data = this.data;
    const model = this.model;
    if (!data || !model || this.ground?.id === data.id) return;
    this.groundAbort?.abort();
    const abort = new AbortController();
    this.groundAbort = abort;
    this.loading.hidden = false;
    model.canvas.style.visibility = 'hidden';
    fetch(api.regionSurfaceURL(data.id), { signal: abort.signal })
      .then((r) => {
        if (!r.ok) throw new Error(r.status === 404 ? 'This region is not kept on the server any more. Zoom in on it again.' : 'The server did not send the ground of the region.');
        return r.arrayBuffer();
      })
      .then(decodePNG)
      .then((png) => {
        if (this.data !== data || abort.signal.aborted) return;
        if (png.depth !== 16 || png.channels !== 1 || png.width !== data.size || png.height !== data.size) throw new Error('The ground of the region came in a form this page does not read.');
        const ground: Ground = { size: data.size, metres: surfaceMetres(png.data as Uint16Array) };
        this.ground = { id: data.id, ground };
        this.relief = defaultRelief(data.sizeKm, data.stats.highest);
        model.setGround(ground, data.sizeKm, this.relief);
        model.canvas.style.visibility = '';
        this.loading.hidden = true;
        this.paintRelief();
        this.queue();
      })
      .catch((err: unknown) => {
        if (abort.signal.aborted || this.data !== data) return;
        this.loading.hidden = true;
        this.actions.status(err instanceof Error ? err.message : 'The 3D view of the region could not be made.', 'error', 8);
        this.setMode('flat');
      });
  }

  private modelStand(): Stand {
    const model = this.model!;
    return { width: this.cam.width, height: this.cam.height, zoomed: model.zoomed, toScreen: (x, y) => model.toScreen(x, y) };
  }

  /** Lays the layer's picture over the model as it now is, draws the model, and writes the names over it. */
  private drawModel(): void {
    const data = this.data;
    const model = this.model;
    const ctx = this.overCtx;
    ctx.setTransform(1, 0, 0, 1, 0, 0);
    ctx.clearRect(0, 0, this.over.width, this.over.height);
    if (!data || !model || !this.modelled()) return;
    if (this.drapeStale) {
      // The region's pixels on 2,048: fine enough for the rivers and roads to stay lines close up.
      const side = 2048;
      if (this.drape.width !== side) this.drape.width = this.drape.height = side;
      const cam = new RegionCamera(data.size, side, side);
      cam.scale = side / data.size;
      cam.cx = cam.cy = data.size / 2;
      this.draw(this.drape.getContext('2d')!, cam, 1, { names: false, smooth: true, weight: 1.5 });
      model.setDrape(this.drape);
      this.drapeStale = false;
    }
    model.render();
    ctx.setTransform(this.dpr, 0, 0, this.dpr, 0, 0);
    const at = this.modelStand();
    this.drawNames(ctx, at, data);
    this.drawSpot(ctx, at);
  }

  /** Comes closer by a factor, in the view that is on show. */
  private zoomBy(factor: number): void {
    if (this.mode === 'relief') this.model?.dolly(factor);
    else this.cam.zoomAt(factor, this.cam.width / 2, this.cam.height / 2);
  }

  private wholeView(): void {
    if (this.mode === 'relief') this.model?.home();
    else this.cam.fit();
  }

  /** The one of a list of places nearest a point of the screen on the model, within reach pixels; -1 for none. */
  private nearOnModel(list: { x: number; y: number }[], sx: number, sy: number, reach: number): number {
    const model = this.model;
    if (!model || !this.modelled()) return -1;
    let best = -1;
    let least = reach;
    list.forEach((p, k) => {
      const [x, y] = model.toScreen(p.x, p.y);
      const d = Math.hypot(x - sx, y - sy);
      if (d < least) {
        least = d;
        best = k;
      }
    });
    return best;
  }

  /** Every name of the open region, for Find; none while no region is open. */
  names(): Found[] {
    if (!this.data || !this.isOpen) return [];
    if (this.found?.id !== this.data.id) {
      const lairs: Found[] = this.lairs.map((l) => ({ name: l.name, detail: `Lair · ${l.title}`, lon: 0, lat: 0, span: 0, region: [l.x, l.y], rank: 2, size: l.danger }));
      this.found = { id: this.data.id, list: [...regionFound(this.data), ...lairs] };
    }
    return this.found.list;
  }

  /** Turns the view to a spot of the raster and rings it, as Find does for what it found. */
  showSpot(x: number, y: number, name: string): void {
    const data = this.data;
    if (!data) return;
    this.spot = { x, y, name };
    // Close enough that the villages around it are named too.
    this.cam.scale = Math.max(this.cam.scale, Math.min(24, this.cam.fitScale() * 4));
    this.cam.cx = Math.max(0, Math.min(data.size, x));
    this.cam.cy = Math.max(0, Math.min(data.size, y));
    if (this.mode === 'relief') this.model?.lookAt(x, y);
    // A village or a sight is only drawn with its switch on.
    this.queue();
    this.shown().focus({ preventScroll: true });
  }

  /** The ring and the name of what Find last found. On the screen only: a saved picture goes without. */
  private drawSpot(ctx: CanvasRenderingContext2D, at: Stand): void {
    if (!this.spot) return;
    const [x, y] = at.toScreen(this.spot.x, this.spot.y);
    ctx.save();
    ctx.beginPath();
    ctx.arc(x, y, 11, 0, 2 * Math.PI);
    ctx.lineWidth = 4;
    ctx.strokeStyle = 'rgba(16, 19, 26, 0.8)';
    ctx.stroke();
    ctx.lineWidth = 2;
    ctx.strokeStyle = '#f3a73b';
    ctx.stroke();
    ctx.font = '600 12.5px Inter Variable, system-ui, sans-serif';
    ctx.textAlign = 'center';
    ctx.lineWidth = 3.5;
    ctx.strokeStyle = 'rgba(16, 19, 26, 0.85)';
    ctx.strokeText(this.spot.name, x, y - 17);
    ctx.fillStyle = '#f3a73b';
    ctx.fillText(this.spot.name, x, y - 17);
    ctx.restore();
  }

  /**
   * Draws the region as cam sees it onto ctx, whose canvas is cam's size
   * times ratio. Without names it is the ground alone, with what lies on it:
   * the picture the relief model wears. weight makes the lines so much wider.
   */
  private draw(ctx: CanvasRenderingContext2D, cam: RegionCamera, ratio: number, { names = true, smooth = false, weight = 1 } = {}): void {
    const data = this.data;
    if (!data) return;
    const s = cam.scale / weight;
    ctx.setTransform(ratio, 0, 0, ratio, 0, 0);
    ctx.fillStyle = '#090e15';
    ctx.fillRect(0, 0, cam.width, cam.height);
    // From here on, raster pixels.
    const [ox, oy] = cam.toScreen(0, 0);
    ctx.setTransform(ratio * cam.scale, 0, 0, ratio * cam.scale, ratio * ox, ratio * oy);
    ctx.imageSmoothingEnabled = smooth || s < 2.5;
    const base =
      this.ready(this.layer) ??
      this.ready('terrain') ??
      [...this.images.values()].find((i) => i.complete && i.naturalWidth > 0 && i !== this.images.get('borders') && i !== this.images.get('farmland'));
    if (base) ctx.drawImage(base, 0, 0, data.size, data.size);
    // The fields lie on the ground itself: on the terrain and the biomes, not on the climate's pictures.
    const fields = this.on.fields && (this.layer === 'terrain' || this.layer === 'biome') ? this.ready('farmland') : null;
    if (fields) ctx.drawImage(fields, 0, 0, data.size, data.size);
    const borders = this.on.borders && data.countries ? this.ready('borders') : null;
    if (borders) {
      ctx.imageSmoothingEnabled = true;
      ctx.globalAlpha = 0.85;
      ctx.drawImage(borders, 0, 0, data.size, data.size);
      ctx.globalAlpha = 1;
    }
    ctx.save();
    ctx.beginPath();
    ctx.rect(0, 0, data.size, data.size);
    ctx.clip();
    ctx.lineCap = ctx.lineJoin = 'round';
    if (this.on.rivers) {
      ctx.strokeStyle = this.layer === 'terrain' || this.layer === 'biome' ? '#2c6fb5' : 'rgba(20, 50, 110, 0.8)';
      for (const r of this.rivers) {
        ctx.lineWidth = riverWidth(r.q, s) / s;
        ctx.stroke(r.path);
      }
    }
    if (this.on.towns) {
      ctx.setLineDash([6 / s, 5 / s]);
      ctx.strokeStyle = 'rgba(10, 34, 56, 0.85)';
      ctx.lineWidth = 2.6 / s;
      ctx.stroke(this.lanes);
      ctx.strokeStyle = '#cdeaff';
      ctx.lineWidth = 1.1 / s;
      ctx.stroke(this.lanes);
      ctx.setLineDash([]);
      ctx.strokeStyle = 'rgba(36, 24, 15, 0.9)';
      ctx.lineWidth = 2.8 / s;
      ctx.stroke(this.roads);
      ctx.strokeStyle = '#ecc98e';
      ctx.lineWidth = 1.2 / s;
      ctx.stroke(this.roads);
      // Tracks: thinner than a road, and dotted.
      ctx.setLineDash([2.5 / s, 3.5 / s]);
      ctx.strokeStyle = 'rgba(36, 24, 15, 0.8)';
      ctx.lineWidth = 2 / s;
      ctx.stroke(this.tracks);
      ctx.strokeStyle = '#e2c79a';
      ctx.lineWidth = 0.9 / s;
      ctx.stroke(this.tracks);
      ctx.setLineDash([]);
    }
    ctx.restore();
    // Names and marks in screen pixels, the most important first; a name that would cover another is left out.
    ctx.setTransform(ratio, 0, 0, ratio, 0, 0);
    if (names) this.drawNames(ctx, flatStand(cam), data);
  }

  private drawNames(ctx: CanvasRenderingContext2D, cam: Stand, data: RegionData): void {
    const taken: Box[] = [];
    const zoomed = cam.zoomed;
    const onScreen = (x: number, y: number) => x > -40 && y > -20 && x < cam.width + 40 && y < cam.height + 20;
    const label = (text: string, x: number, y: number, font: string, fill: string, align: CanvasTextAlign = 'left', spacing = 0) => {
      ctx.font = font;
      ctx.letterSpacing = `${spacing}px`;
      const w = ctx.measureText(text).width;
      const size = parseFloat(/(\d+(\.\d+)?)px/.exec(font)?.[1] ?? '12');
      const left = align === 'center' ? x - w / 2 : x;
      const box: Box = [left - 2, y - size * 0.8, left + w + 2, y + size * 0.35];
      if (taken.some((b) => overlaps(b, box))) return false;
      taken.push(box);
      ctx.textAlign = align;
      ctx.lineWidth = 3;
      ctx.strokeStyle = 'rgba(5, 8, 13, 0.78)';
      ctx.strokeText(text, x, y);
      ctx.fillStyle = fill;
      ctx.fillText(text, x, y);
      return true;
    };
    ctx.textBaseline = 'alphabetic';

    if (this.on.borders) {
      for (const l of data.labels) {
        if (l.kind !== 'country') continue;
        const [x, y] = cam.toScreen(l.x, l.y);
        if (onScreen(x, y)) label(l.name.toUpperCase(), x, y, '650 13px Inter Variable, system-ui, sans-serif', '#fff4d8', 'center', 1.6);
      }
    }
    if (this.on.towns) {
      const towns = [...data.towns].sort((a, b) => Number(!!b.capital) - Number(!!a.capital) || b.population - a.population);
      for (const t of towns) {
        const [x, y] = cam.toScreen(t.x, t.y);
        if (!onScreen(x, y)) continue;
        ctx.beginPath();
        ctx.arc(x, y, t.capital ? 4.5 : 3.2, 0, 2 * Math.PI);
        ctx.fillStyle = t.capital ? '#fff4d8' : '#ecc98e';
        ctx.strokeStyle = '#10131a';
        ctx.lineWidth = 1.6;
        ctx.fill();
        ctx.stroke();
        if (t.capital) {
          ctx.beginPath();
          ctx.arc(x, y, 7, 0, 2 * Math.PI);
          ctx.strokeStyle = '#fff4d8';
          ctx.lineWidth = 1.4;
          ctx.stroke();
        }
        label(t.name, x + 9, y + 4, `${t.capital ? 650 : 550} 12.5px Inter Variable, system-ui, sans-serif`, '#ffffff');
      }
    }
    if (this.on.towns) {
      // Bridges show once the view is close enough to tell them from the road.
      if (zoomed >= 1.3) {
        for (const b of data.bridges ?? []) {
          const [x, y] = cam.toScreen(b.x, b.y);
          if (!onScreen(x, y)) continue;
          ctx.fillStyle = '#f4ead2';
          ctx.strokeStyle = '#10131a';
          ctx.lineWidth = 1.2;
          ctx.beginPath();
          ctx.rect(x - 4, y - 2.5, 8, 5);
          ctx.fill();
          ctx.stroke();
        }
      }
      const villages = [...(data.villages ?? [])].sort((a, b) => b.population - a.population);
      villages.forEach((v, k) => {
        // The largest from furthest out, the rest as the view closes in.
        if (k >= 8 * zoomed * zoomed) return;
        const [x, y] = cam.toScreen(v.x, v.y);
        if (!onScreen(x, y)) return;
        ctx.beginPath();
        ctx.arc(x, y, 2.2, 0, 2 * Math.PI);
        ctx.fillStyle = '#10131a';
        ctx.strokeStyle = '#ecc98e';
        ctx.lineWidth = 1.3;
        ctx.fill();
        ctx.stroke();
        label(v.name, x + 6, y + 3.5, 'italic 500 11px Inter Variable, system-ui, sans-serif', '#f1dfbd');
      });
    }
    if (this.on.sights) {
      // Ruins: a broken ring. The largest lost towns from furthest out, the rest as the view closes in.
      ruinsByRank(data.ruins ?? []).forEach((r, k) => {
        if (k >= 3 * zoomed * zoomed) return;
        const [x, y] = cam.toScreen(r.x, r.y);
        if (!onScreen(x, y)) return;
        if (!label(r.name, x + 8, y + 4, 'italic 500 11px Inter Variable, system-ui, sans-serif', '#d9cfc0')) return;
        ctx.beginPath();
        ctx.arc(x, y, 3.6, 0, 2 * Math.PI);
        ctx.fillStyle = 'rgba(16, 19, 26, 0.75)';
        ctx.fill();
        ctx.setLineDash([2.6, 2]);
        ctx.strokeStyle = '#d9cfc0';
        ctx.lineWidth = 1.5;
        ctx.stroke();
        ctx.setLineDash([]);
      });
      // Where a monster keeps itself: a red mark, the deadly from furthest out.
      for (const l of this.lairs) {
        if (l.danger < 3 && zoomed < 1.3) continue;
        const [x, y] = cam.toScreen(l.x, l.y);
        if (!onScreen(x, y)) continue;
        if (!label(l.name, x + 9, y + 4, 'italic 600 11.5px Inter Variable, system-ui, sans-serif', '#ffb9a8')) continue;
        ctx.beginPath();
        ctx.moveTo(x, y - 5.5);
        ctx.lineTo(x + 5, y);
        ctx.lineTo(x, y + 5.5);
        ctx.lineTo(x - 5, y);
        ctx.closePath();
        ctx.fillStyle = LAIR_COLOR;
        ctx.strokeStyle = '#10131a';
        ctx.lineWidth = 1.4;
        ctx.fill();
        ctx.stroke();
      }
      // The world's own sights first, then what only this raster finds; the first of each kind from furthest out.
      const sights = [...data.sights].sort((a, b) => Number(!!b.major) - Number(!!a.major) || Number(!!a.fine) - Number(!!b.fine));
      for (const s of sights) {
        if (!s.major && zoomed < 1.6) continue;
        const [x, y] = cam.toScreen(s.x, s.y);
        if (!onScreen(x, y)) continue;
        const color = s.fine ? '#f3a73b' : '#ffffff';
        if (!label(s.name, x + 8, y + 4, 'italic 550 11.5px Inter Variable, system-ui, sans-serif', color)) continue;
        ctx.beginPath();
        if (s.kind === 'peak' || s.kind === 'volcano') {
          ctx.moveTo(x, y - 5);
          ctx.lineTo(x + 4.5, y + 3);
          ctx.lineTo(x - 4.5, y + 3);
          ctx.closePath();
        } else {
          ctx.arc(x, y, 3, 0, 2 * Math.PI);
        }
        ctx.fillStyle = color;
        ctx.strokeStyle = '#10131a';
        ctx.lineWidth = 1.4;
        ctx.fill();
        ctx.stroke();
      }
    }
    if (this.on.names) {
      for (const l of data.labels) {
        if (l.kind === 'country') continue;
        const [x, y] = cam.toScreen(l.x, l.y);
        if (onScreen(x, y)) label(l.name, x, y, 'italic 500 12px Inter Variable, system-ui, sans-serif', WATER_KINDS.has(l.kind) ? '#cfe8ff' : '#f4ead2', 'center', 0.4);
      }
    }
    ctx.letterSpacing = '0px';
  }

  private paintTitle(): void {
    const data = this.data;
    if (!data) return;
    this.title.textContent = `${distanceText(data.sizeKm)} around ${latLonText(data.lon, data.lat)}`;
    this.subtitle.textContent = `${lengthText(data.kmPerPixel)} a pixel · ${data.stats.finer >= 10 ? whole(data.stats.finer) : kmText(data.stats.finer)} times finer than the world`;
  }

  /** The reader changed the units: the title, the scale bar and the facts are written again. */
  unitsChanged(): void {
    if (!this.data) return;
    this.paintTitle();
    this.paintScale();
    this.paintFacts();
    this.readout.hidden = true;
    this.probeAt = '';
  }

  private paintScale(): void {
    const data = this.data;
    if (!data) return;
    const bar = scaleBar(data.kmPerPixel / this.cam.scale);
    const line = h('i', '');
    line.style.width = `${bar.px.toFixed(1)}px`;
    this.scale.replaceChildren(line, h('span', '', bar.text));
  }

  // ---- the bars and the facts ------------------------------------------------

  private paintBars(): void {
    const data = this.data!;
    const layers = LAYERS.filter((l) => data.layers.includes(l.id));
    this.layerBar.replaceChildren(
      ...layers.map((l) => {
        const b = h('button', '', l.name);
        b.type = 'button';
        b.setAttribute('role', 'radio');
        b.setAttribute('aria-checked', String(l.id === this.layer));
        b.addEventListener('click', () => {
          this.layer = l.id;
          this.load(l.id);
          if (this.ready(l.id)) this.loading.hidden = true;
          this.paintBars();
          this.queue();
        });
        return b;
      }),
    );
    this.switchBar.replaceChildren(
      ...SWITCHES.filter((s) => (s.id !== 'borders' || data.countries) && (s.id !== 'fields' || !!data.stats.farmKm2)).map((s) => {
        const b = h('button', '', s.name);
        b.type = 'button';
        b.title = s.title;
        b.setAttribute('aria-pressed', String(this.on[s.id]));
        b.addEventListener('click', () => {
          this.on[s.id] = !this.on[s.id];
          b.setAttribute('aria-pressed', String(this.on[s.id]));
          this.queue();
        });
        return b;
      }),
    );
  }

  private paintFacts(): void {
    const data = this.data!;
    const st = data.stats;
    const facts = h('dl', 'card-facts');
    const row = (name: string, value: string | HTMLElement, note = '') => {
      const dd = h('dd', '');
      dd.append(value);
      if (note) dd.append(h('small', '', note));
      facts.append(h('dt', '', name), dd);
    };
    const goTo = (text: string, x: number, y: number) => {
      const b = h('button', 'card-link', text);
      b.type = 'button';
      b.title = 'Show it';
      b.addEventListener('click', () => this.flyTo(x, y));
      return b;
    };
    row('Land', `${whole(st.landPct)} %`, Math.abs(st.landPct - st.worldLandPct) >= 1 ? `${whole(st.worldLandPct)} % on the world's map` : '');
    if (st.landPct > 0) row('Highest', goTo(heightText(st.highest), st.highestX, st.highestY));
    if (st.deepest > 0) row('Deepest sea', heightText(st.deepest));
    row('Rivers', distanceText(st.riverKm), `${whole(data.rivers.length)} drawn`);
    if (st.lakes) row('Lakes', whole(st.lakes));
    if (st.islands) row('Islands', whole(st.islands));
    if (st.villages) row('Villages', whole(st.villages), `beside ${whole(data.towns.length)} ${data.towns.length === 1 ? 'town' : 'towns'} of the world's map`);
    if (st.farmKm2) row('Fields', areaText(st.farmKm2), `${((100 * st.farmKm2) / (data.sizeKm * data.sizeKm)).toFixed(1)} % of the square`);
    if (st.bridges) row('Bridges', whole(st.bridges));
    const parts: HTMLElement[] = [h('h3', '', 'This region'), facts];

    // The towns, each with its street plan a click away.
    if (data.towns.length) {
      parts.push(h('h3', '', `Street plans · ${data.towns.length}`));
      const list = h('ul', 'region-sights');
      const order = data.towns.map((t, n) => ({ t, n })).sort((a, b) => Number(!!b.t.capital) - Number(!!a.t.capital) || b.t.population - a.t.population);
      for (const { t, n } of order.slice(0, 24)) {
        const li = h('li', '');
        const b = h('button', 'card-link', t.name);
        b.type = 'button';
        b.title = `The street plan of ${t.name}`;
        b.addEventListener('click', () => this.openPlan(n));
        const founded = planFounded(t);
        li.append(b, h('small', '', `${t.capital ? 'Capital · ' : ''}${t.port ? 'port · ' : ''}${whole(t.population)} people${founded ? ` · ${founded}` : ''}`));
        if (t.past) li.title = t.past;
        list.append(li);
      }
      parts.push(list);
    }

    // What the history left here: the towns that are gone, the courts of fallen states.
    const ruins = ruinsByRank(data.ruins ?? []);
    if (ruins.length) {
      parts.push(h('h3', '', `Ruins · ${ruins.length}`));
      const list = h('ul', 'region-sights');
      for (const r of ruins.slice(0, 16)) {
        const li = h('li', '');
        li.append(goTo(r.name, r.x, r.y), h('small', '', ruinLine(r)));
        li.title = r.note;
        list.append(li);
      }
      parts.push(list);
    } else if (data.history === false && data.countries) {
      parts.push(h('p', 'region-hint', 'Run the world through its chronicle to see its ruins here, and the old town in each street plan.'));
    }

    // Where the monsters keep themselves, and what is told of each.
    if (this.lairs.length) {
      parts.push(h('h3', '', `Lairs · ${this.lairs.length}`));
      const list = h('ul', 'region-sights');
      for (const l of this.lairs) {
        const li = h('li', '');
        li.append(goTo(`${LAIR_MARK} ${l.name}`, l.x, l.y), h('small', '', l.title));
        li.title = l.tale;
        list.append(li);
      }
      parts.push(list);
    }

    const fine = data.sights.filter((s) => s.fine);
    if (fine.length) {
      parts.push(h('h3', '', `Found at this detail · ${fine.length}`));
      const list = h('ul', 'region-sights');
      for (const s of fine) {
        const li = h('li', '');
        li.append(goTo(s.name, s.x, s.y), h('small', '', s.note));
        list.append(li);
      }
      parts.push(list);
    }

    const biomes = regionBiomes(data.biomes, st.biomePct ?? {}).slice(0, 8);
    if (biomes.length) {
      parts.push(h('h3', '', 'Biomes'));
      const key = h('ul', 'region-biomes');
      for (const b of biomes) {
        const li = h('li', '');
        const sw = h('i', '');
        sw.style.background = b.color;
        li.append(sw, h('span', '', b.name), h('small', '', `${b.pct >= 10 ? whole(b.pct) : b.pct.toFixed(1)} %`));
        key.append(li);
      }
      parts.push(key);
    }
    this.facts.replaceChildren(...parts);
  }

  /** The town of the region under a point of the screen, -1 for none. */
  private townAt(sx: number, sy: number): number {
    const data = this.data;
    if (!data || !this.on.towns) return -1;
    if (this.mode === 'relief') return this.nearOnModel(data.towns, sx, sy, 12);
    const [x, y] = this.cam.toRaster(sx, sy);
    const [x1] = this.cam.toRaster(sx + 12, sy);
    return townNear(data.towns, x, y, Math.abs(x1 - x));
  }

  /** The ruin or the lair of the region under a point of the screen, as the readout says it; null for none. */
  private ruinAt(sx: number, sy: number): { head: string; note: string } | null {
    const data = this.data;
    if (!data || !this.on.sights) return null;
    const near = <T extends { x: number; y: number }>(list: T[]): T | null => {
      if (!list.length) return null;
      if (this.mode === 'relief') return list[this.nearOnModel(list, sx, sy, 10)] ?? null;
      const [x, y] = this.cam.toRaster(sx, sy);
      const [x1] = this.cam.toRaster(sx + 10, sy);
      const k = townNear(list, x, y, Math.abs(x1 - x));
      return k < 0 ? null : list[k];
    };
    const lair = near(this.lairs);
    if (lair) return { head: `${LAIR_MARK} ${lair.name}`, note: lairLine(lair) };
    const ruin = near(data.ruins ?? []);
    return ruin ? { head: `${ruin.name} · ${ruinLine(ruin)}`, note: ruin.note } : null;
  }

  /** Says what a ruin was or what lairs in a place, where the ground's readout stands. */
  private paintRuin(r: { head: string; note: string }): void {
    window.clearTimeout(this.probeTimer);
    this.probeAbort?.abort();
    this.probeAt = '';
    this.readout.replaceChildren(h('strong', '', r.head), h('span', '', r.note));
    this.readout.hidden = false;
  }

  /** Fetches and shows the street plan of town n. */
  private openPlan(n: number): void {
    const data = this.data;
    if (!data || !data.towns[n]) return;
    this.planAbort?.abort();
    const abort = new AbortController();
    this.planAbort = abort;
    api.regionTownPlan(data.id, n, abort.signal).then(
      (plan) => {
        if (this.data === data && !this.root.hidden) this.planDialog.open(plan);
      },
      (err: unknown) => {
        if (abort.signal.aborted) return;
        this.actions.status(err instanceof Error ? err.message : `The plan of ${data.towns[n].name} could not be drawn.`, 'error', 6);
      },
    );
  }

  private flyTo(x: number, y: number): void {
    this.cam.cx = x;
    this.cam.cy = y;
    this.cam.scale = Math.max(this.cam.scale, this.cam.fitScale() * 4);
    if (this.mode === 'relief') this.model?.lookAt(x, y);
    this.queue();
  }

  // ---- pointer, wheel and keys ---------------------------------------------

  private resize(): void {
    const w = this.root.clientWidth;
    const hgt = this.root.clientHeight;
    if (!w || !hgt) return;
    this.dpr = Math.min(window.devicePixelRatio || 1, 2);
    this.canvas.width = this.over.width = Math.round(w * this.dpr);
    this.canvas.height = this.over.height = Math.round(hgt * this.dpr);
    this.cam.resize(w, hgt);
    this.model?.resize(w, hgt, this.dpr);
    this.queue();
  }

  private local(e: { clientX: number; clientY: number }): [number, number] {
    const r = this.root.getBoundingClientRect();
    return [e.clientX - r.left, e.clientY - r.top];
  }

  private listen(): void {
    const c = this.canvas;
    c.addEventListener('pointerdown', (e) => {
      c.setPointerCapture(e.pointerId);
      const [x, y] = this.local(e);
      this.pointers.set(e.pointerId, { x, y, moved: false });
      this.pinch = null;
    });
    c.addEventListener('pointermove', (e) => {
      const [x, y] = this.local(e);
      const p = this.pointers.get(e.pointerId);
      if (!p) {
        if (e.pointerType === 'mouse') {
          const town = this.townAt(x, y) >= 0;
          const ruin = town ? null : this.ruinAt(x, y);
          if (ruin) this.paintRuin(ruin);
          else this.queueProbe(x, y);
          c.style.cursor = town ? 'pointer' : ruin ? 'help' : '';
        }
        return;
      }
      if (this.pointers.size === 1) {
        if (Math.hypot(x - p.x, y - p.y) > 2 || p.moved) {
          p.moved = true;
          this.cam.pan(x - p.x, y - p.y);
          p.x = x;
          p.y = y;
          this.queue();
        }
        return;
      }
      p.x = x;
      p.y = y;
      p.moved = true;
      const [a, b] = [...this.pointers.values()];
      const dist = Math.hypot(a.x - b.x, a.y - b.y);
      const mid: [number, number] = [(a.x + b.x) / 2, (a.y + b.y) / 2];
      if (this.pinch && this.pinch.dist > 0) {
        this.cam.pan(mid[0] - this.pinch.mid[0], mid[1] - this.pinch.mid[1]);
        this.cam.zoomAt(dist / this.pinch.dist, mid[0], mid[1]);
        this.queue();
      }
      this.pinch = { dist, mid };
    });
    const up = (e: PointerEvent) => {
      const p = this.pointers.get(e.pointerId);
      this.pointers.delete(e.pointerId);
      this.pinch = null;
      // A tap on a town opens its street plan; elsewhere it reads the ground: under a finger there is no hover.
      if (p && !p.moved && e.type === 'pointerup') {
        const town = this.townAt(p.x, p.y);
        const ruin = town >= 0 ? null : this.ruinAt(p.x, p.y);
        if (town >= 0) this.openPlan(town);
        else if (ruin) this.paintRuin(ruin);
        else this.queueProbe(p.x, p.y, 0);
      }
    };
    c.addEventListener('pointerup', up);
    c.addEventListener('pointercancel', up);
    c.addEventListener('pointerleave', (e) => {
      if (e.pointerType === 'mouse' && !this.pointers.size) {
        window.clearTimeout(this.probeTimer);
        this.readout.hidden = true;
      }
    });
    c.addEventListener(
      'wheel',
      (e) => {
        e.preventDefault();
        const [x, y] = this.local(e);
        const k = e.deltaMode === 1 ? 0.05 : 0.0018;
        this.cam.zoomAt(Math.exp(-e.deltaY * k), x, y);
        this.queue();
      },
      { passive: false },
    );
    c.addEventListener('dblclick', (e) => {
      const [x, y] = this.local(e);
      this.cam.zoomAt(e.shiftKey ? 0.5 : 2, x, y);
      this.queue();
    });
    c.addEventListener('keydown', (e) => {
      const step = 60;
      const act: Record<string, () => void> = {
        '+': () => this.zoomBy(1.5),
        '=': () => this.zoomBy(1.5),
        '-': () => this.zoomBy(1 / 1.5),
        '0': () => this.wholeView(),
        ArrowLeft: () => this.cam.pan(step, 0),
        ArrowRight: () => this.cam.pan(-step, 0),
        ArrowUp: () => this.cam.pan(0, step),
        ArrowDown: () => this.cam.pan(0, -step),
      };
      const f = act[e.key];
      if (!f || e.ctrlKey || e.metaKey || e.altKey) return;
      e.preventDefault();
      f();
      this.queue();
    });
  }

  /** The pointer and the keys on the relief model. Turning, moving and zooming are the model's own; here is what a point of it says. */
  private listenModel(c: HTMLCanvasElement): void {
    const down = new Map<number, { x: number; y: number; moved: boolean }>();
    c.addEventListener('pointerdown', (e) => {
      const [x, y] = this.local(e);
      down.set(e.pointerId, { x, y, moved: false });
    });
    c.addEventListener('pointermove', (e) => {
      const [x, y] = this.local(e);
      const p = down.get(e.pointerId);
      if (p) {
        if (Math.hypot(x - p.x, y - p.y) > 3) p.moved = true;
        return;
      }
      if (e.pointerType !== 'mouse') return;
      const town = this.townAt(x, y) >= 0;
      const ruin = town ? null : this.ruinAt(x, y);
      if (ruin) this.paintRuin(ruin);
      else this.queueProbe(x, y);
      c.style.cursor = town ? 'pointer' : ruin ? 'help' : '';
    });
    const up = (e: PointerEvent) => {
      const p = down.get(e.pointerId);
      down.delete(e.pointerId);
      if (!p || p.moved || e.type !== 'pointerup' || down.size) return;
      const town = this.townAt(p.x, p.y);
      const ruin = town >= 0 ? null : this.ruinAt(p.x, p.y);
      if (town >= 0) this.openPlan(town);
      else if (ruin) this.paintRuin(ruin);
      else this.queueProbe(p.x, p.y, 0);
    };
    c.addEventListener('pointerup', up);
    c.addEventListener('pointercancel', up);
    c.addEventListener('pointerleave', (e) => {
      if (e.pointerType === 'mouse' && !down.size) {
        window.clearTimeout(this.probeTimer);
        this.readout.hidden = true;
      }
    });
    c.addEventListener('contextmenu', (e) => e.preventDefault());
    c.addEventListener('dblclick', (e) => {
      const [x, y] = this.local(e);
      const at = this.model?.toRaster(x, y);
      if (at) this.model?.lookAt(at[0], at[1]);
    });
    c.addEventListener('keydown', (e) => {
      const turn = Math.PI / 24;
      const act: Record<string, () => void> = {
        '+': () => this.zoomBy(1.5),
        '=': () => this.zoomBy(1.5),
        '-': () => this.zoomBy(1 / 1.5),
        '0': () => this.wholeView(),
        ArrowLeft: () => this.model?.orbit(turn, 0),
        ArrowRight: () => this.model?.orbit(-turn, 0),
        ArrowUp: () => this.model?.orbit(0, turn / 2),
        ArrowDown: () => this.model?.orbit(0, -turn / 2),
      };
      const f = act[e.key];
      if (!f || e.ctrlKey || e.metaKey || e.altKey) return;
      e.preventDefault();
      f();
      this.queueFrame();
    });
  }

  // ---- the readout -----------------------------------------------------------

  private queueProbe(sx: number, sy: number, wait = 70): void {
    const data = this.data;
    if (!data) return;
    // On the model a point of the screen may be sky: then there is no ground to read.
    const [rx, ry] = (this.mode === 'relief' ? this.model?.toRaster(sx, sy) : this.cam.toRaster(sx, sy)) ?? [-1, -1];
    const x = Math.floor(rx);
    const y = Math.floor(ry);
    if (x < 0 || y < 0 || x >= data.size || y >= data.size) {
      window.clearTimeout(this.probeTimer);
      this.readout.hidden = true;
      return;
    }
    const at = `${x},${y}`;
    if (at === this.probeAt && !this.readout.hidden) return;
    this.probeAt = at;
    const known = this.probes.get(at);
    if (known) return this.paintReadout(known);
    window.clearTimeout(this.probeTimer);
    this.probeTimer = window.setTimeout(() => {
      this.probeAbort?.abort();
      const abort = new AbortController();
      this.probeAbort = abort;
      api.regionProbe(data.id, x, y, abort.signal).then(
        (p) => {
          if (this.data !== data) return;
          if (this.probes.size > 4000) this.probes.clear();
          this.probes.set(at, p);
          if (this.probeAt === at) this.paintReadout(p);
        },
        () => {
          // Aborted, or the region was let go on the server: nothing to read.
        },
      );
    }, wait);
  }

  private paintReadout(p: RegionProbe): void {
    const [first, ...rest] = probeLines(p);
    this.readout.replaceChildren(h('strong', '', first), ...rest.map((line) => h('span', '', line)));
    this.readout.hidden = false;
  }

  // ---- saving ----------------------------------------------------------------

  private async savePicture(): Promise<void> {
    const data = this.data;
    if (!data || !this.ready(this.layer) || (this.mode === 'relief' && !this.modelled())) {
      this.actions.status('The picture is still being drawn. Try again in a moment.', 'info', 5);
      return;
    }
    const place = (v: number, pos: string, neg: string) => `${Math.abs(v).toFixed(2)}${v >= 0 ? pos : neg}`;
    const save = async (canvas: HTMLCanvasElement, what: string) => {
      const blob = await new Promise<Blob | null>((done) => canvas.toBlob(done, 'image/png'));
      if (!blob) {
        this.actions.status('The picture could not be made.', 'error', 6);
        return;
      }
      const url = URL.createObjectURL(blob);
      this.actions.download(url, `region-${place(data.lat, 'N', 'S')}${place(data.lon, 'E', 'W')}-${data.sizeKm}km-${what}.png`);
      window.setTimeout(() => URL.revokeObjectURL(url), 30_000);
    };
    if (this.mode === 'relief' && this.model) {
      // The model as it stands, with its names: drawn and copied in one go, before the browser clears the drawing.
      this.drawModel();
      const out = document.createElement('canvas');
      out.width = this.over.width;
      out.height = this.over.height;
      const c = out.getContext('2d')!;
      c.drawImage(this.model.canvas, 0, 0, out.width, out.height);
      c.drawImage(this.over, 0, 0);
      await save(out, `${this.layer}-3d`);
      return;
    }
    // Twice the raster, so the rivers and names are crisp, but no more than 2,048 pixels a side.
    const k = Math.min(2, 2048 / data.size);
    const side = Math.round(data.size * k);
    const out = document.createElement('canvas');
    out.width = out.height = side;
    const cam = new RegionCamera(data.size, side, side);
    cam.scale = k;
    cam.cx = cam.cy = data.size / 2;
    this.draw(out.getContext('2d')!, cam, 1);
    await save(out, this.layer);
  }

  /**
   * The region for a virtual tabletop: its map and the street plan of each
   * of its larger towns as scenes with the grid set, the hex map, its key
   * and the tables of every hex, in one ZIP.
   */
  private async saveTabletop(): Promise<void> {
    const data = this.data;
    if (!data || !this.ready(this.layer)) {
      this.actions.status('The picture is still being drawn. Try again in a moment.', 'info', 5);
      return;
    }
    const say = (text: string) => this.actions.status(text, 'info', 60);
    const bytes = async (canvas: HTMLCanvasElement): Promise<Uint8Array> => {
      const blob = await new Promise<Blob | null>((done) => canvas.toBlob(done, 'image/png'));
      if (!blob) throw new Error('a picture could not be made');
      return new Uint8Array(await blob.arrayBuffer());
    };
    const scene = (stem: string, name: string, png: Uint8Array, grid: SceneGrid): PackFile[] => [
      { name: `${stem}.png`, data: png },
      { name: `${stem}.dd2vtt`, data: JSON.stringify(universalVTT(base64(png), grid)) },
      { name: `${stem}.foundry.json`, data: JSON.stringify(foundryScene(name, `${stem.split('/').pop()}.png`, grid), null, 1) },
    ];
    try {
      say('Tabletop pack: drawing the map…');
      const title = this.actions.title();
      const grid = regionGrid(data.sizeKm, hexKmFor(data.sizeKm));
      const side = sceneSide(grid);
      // Drawn as a view of 1,400 points would be, however many pixels the scene has: names and lines keep their weight.
      const ratio = Math.max(1, side / 1400);
      const out = document.createElement('canvas');
      out.width = out.height = side;
      const cam = new RegionCamera(data.size, side / ratio, side / ratio);
      cam.scale = side / ratio / data.size;
      cam.cx = cam.cy = data.size / 2;
      this.draw(out.getContext('2d')!, cam, ratio, { smooth: true });
      const place = (v: number, pos: string, neg: string) => `${Math.abs(v).toFixed(2)}${v >= 0 ? pos : neg}`;
      const where = `${place(data.lat, 'N', 'S')}${place(data.lon, 'E', 'W')}`;
      const files: PackFile[] = scene('region', `${title || 'Region'} ${where}, ${data.sizeKm} km`, await bytes(out), grid);

      say('Tabletop pack: the hex map and its tables…');
      const text = async (url: string): Promise<string | null> => {
        const resp = await fetch(url);
        return resp.ok ? resp.text() : null;
      };
      const [hexMap, key, tables] = await Promise.all([text(api.regionAtlasURL(data.id, 'hex', title)), text(api.regionHexKeyURL(data.id, 'csv')), text(api.regionHexKeyURL(data.id, 'md'))]);
      if (hexMap) files.push({ name: 'hex-map.svg', data: hexMap });
      if (key) files.push({ name: 'hexkey.csv', data: key });
      if (tables) files.push({ name: 'hex-tables.md', data: tables });

      // The street plans of the largest towns, each a scene of its own.
      const largest = data.towns
        .map((t, n) => ({ n, t }))
        .sort((a, b) => b.t.population - a.t.population)
        .slice(0, TABLETOP_TOWNS);
      const towns: { name: string; file: string; grid: SceneGrid; contents?: boolean }[] = [];
      const taken = new Set<string>();
      for (const [k, { n, t }] of largest.entries()) {
        if (this.data !== data) return; // the region was left
        say(`Tabletop pack: the plan of ${t.name}, ${k + 1} of ${largest.length}…`);
        let plan: TownPlan;
        try {
          plan = await api.regionTownPlan(data.id, n);
        } catch {
          continue; // a town without a plan is left out
        }
        const svg = townPlanSVG(plan);
        const g = townGrid(plan.sizeM);
        let file = fileSlug(plan.name, 'town');
        for (let i = 2; taken.has(file); i++) file = `${fileSlug(plan.name, 'town')}-${i}`;
        taken.add(file);
        files.push(...scene(`towns/${file}`, plan.name, await bytes(await svgCanvas(svg, sceneSide(g), g.cover ?? 1)), g), { name: `towns/${file}.svg`, data: svg });
        // What is in the town: its inns, shops and temples by their numbers on the plan, and its people.
        const inTown = planContentsText(plan);
        if (inTown) files.push({ name: `towns/${file}.md`, data: inTown });
        towns.push({ name: plan.name, file, grid: g, contents: Boolean(inTown) });
      }
      files.unshift({ name: 'README.txt', data: packReadme({ title: `${title || 'a region'} at ${where}`, sizeKm: data.sizeKm, region: grid, towns, tables: Boolean(key && tables) }) });
      const url = URL.createObjectURL(new Blob([zipStore(files) as BlobPart], { type: 'application/zip' }));
      this.actions.download(url, `region-${where}-${data.sizeKm}km-tabletop.zip`);
      window.setTimeout(() => URL.revokeObjectURL(url), 60_000);
      this.actions.status(`Tabletop pack saved: the region${towns.length ? ` and ${towns.length} town ${towns.length === 1 ? 'plan' : 'plans'}` : ''} as scenes, with the hex map and its tables.`, 'info', 8);
    } catch (err) {
      this.actions.status(`The tabletop pack could not be made: ${err instanceof Error ? err.message : String(err)}.`, 'error', 8);
    }
  }
}

/** How many town plans a tabletop pack holds at most: the largest towns of the region. */
const TABLETOP_TOWNS = 16;

/** The middle of a square drawing on a canvas of `side` pixels: cover is the part of its side that shows. */
async function svgCanvas(svg: string, side: number, cover = 1): Promise<HTMLCanvasElement> {
  const url = URL.createObjectURL(new Blob([svg], { type: 'image/svg+xml' }));
  try {
    const img = new Image();
    await new Promise<void>((done, fail) => {
      img.onload = () => done();
      img.onerror = () => fail(new Error('a street plan could not be drawn'));
      img.src = url;
    });
    const canvas = document.createElement('canvas');
    canvas.width = canvas.height = side;
    const ctx = canvas.getContext('2d')!;
    ctx.fillStyle = '#fff';
    ctx.fillRect(0, 0, side, side);
    const whole = side / cover;
    ctx.drawImage(img, (side - whole) / 2, (side - whole) / 2, whole, whole);
    return canvas;
  } finally {
    URL.revokeObjectURL(url);
  }
}
