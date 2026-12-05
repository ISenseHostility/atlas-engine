import { api, type RegionData } from '../api/client';
import { hexKmFor, kmText, latLonText, probeLines, RegionCamera, regionBiomes, regionFound, riverWidth, ruinLine, ruinsByRank, scaleBar, whole, type RegionProbe } from '../region';
import type { Found } from '../search';
import { planFounded, townNear } from '../townplan';
import { h } from './controls';
import { createTownPlanDialog, type TownPlanDialog } from './townplandialog';
import { ICONS } from './icons';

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
      saveAtlas.title = atlasStyle.value === 'hex' ? `Save the region as a hex map for the table, an SVG${km ? `: a hex is ${km} km across` : ''}` : 'Save the region as a page for print, an SVG, with its villages, fields, tracks and bridges';
    };
    // The key to the hex map: a table of its hexes, beside the page.
    const hexKeys = (['csv', 'json'] as const).map((format) => {
      const b = h('button', 'btn region-hexkey');
      b.type = 'button';
      b.innerHTML = ICONS.download;
      b.append(h('span', '', `Hex key ${format.toUpperCase()}`));
      const about = format === 'csv' ? 'Save the hex key as a table for a spreadsheet' : 'Save the hex key as JSON for a tool';
      b.setAttribute('aria-label', about);
      b.title = `${about}: a row for every numbered hex, with its terrain, river, road, settlement, sights, ruin and minority people`;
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
    saves.append(savePicture, saveHeight, atlasStyle, saveAtlas, ...hexKeys);
    this.keepBox = h('div', 'region-keep');
    bar.append(back, heading, this.layerBar, this.switchBar, saves, this.keepBox);

    this.facts = h('aside', 'region-facts');
    this.facts.setAttribute('aria-label', 'About this region');
    this.readout = h('div', 'region-readout');
    this.readout.setAttribute('aria-live', 'polite');
    this.readout.hidden = true;
    this.scale = h('div', 'region-scale');
    this.loading = h('p', 'region-loading', 'Drawing…');
    this.loading.hidden = true;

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
      zoomButton('plus', 'Zoom in', () => this.cam.zoomAt(1.5, this.cam.width / 2, this.cam.height / 2)),
      zoomButton('minus', 'Zoom out', () => this.cam.zoomAt(1 / 1.5, this.cam.width / 2, this.cam.height / 2)),
      zoomButton('recentre', 'Show the whole region', () => this.cam.fit()),
    );

    root.append(this.canvas, bar, this.facts, this.readout, this.scale, zoom, this.loading);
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
    this.title.textContent = `${kmText(data.sizeKm)} km around ${latLonText(data.lon, data.lat)}`;
    this.subtitle.textContent = `${kmText(data.kmPerPixel)} km a pixel · ${data.stats.finer >= 10 ? whole(data.stats.finer) : kmText(data.stats.finer)} times finer than the world`;
    this.buildLines(data);
    this.paintBars();
    this.paintFacts();
    this.paintKeep();
    this.root.hidden = false;
    this.resize();
    this.load(this.layer);
    if (data.countries) this.load('borders');
    if (data.layers.includes('farmland') && data.stats.farmKm2) this.load('farmland');
    this.canvas.focus({ preventScroll: true });
  }

  close(): void {
    this.root.hidden = true;
    this.planAbort?.abort();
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

  private queue(): void {
    if (this.queued || !this.isOpen) return;
    this.queued = true;
    requestAnimationFrame(() => {
      this.queued = false;
      this.draw(this.ctx, this.cam, this.dpr);
      this.drawSpot(this.ctx, this.cam);
      this.paintScale();
    });
  }

  /** Every name of the open region, for Find; none while no region is open. */
  names(): Found[] {
    if (!this.data || !this.isOpen) return [];
    if (this.found?.id !== this.data.id) this.found = { id: this.data.id, list: regionFound(this.data) };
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
    // A village or a sight is only drawn with its switch on.
    this.queue();
    this.canvas.focus({ preventScroll: true });
  }

  /** The ring and the name of what Find last found. On the screen only: a saved picture goes without. */
  private drawSpot(ctx: CanvasRenderingContext2D, cam: RegionCamera): void {
    if (!this.spot) return;
    const [x, y] = cam.toScreen(this.spot.x, this.spot.y);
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

  /** Draws the region as cam sees it onto ctx, whose canvas is cam's size times ratio. */
  private draw(ctx: CanvasRenderingContext2D, cam: RegionCamera, ratio: number): void {
    const data = this.data;
    if (!data) return;
    const s = cam.scale;
    ctx.setTransform(ratio, 0, 0, ratio, 0, 0);
    ctx.fillStyle = '#090e15';
    ctx.fillRect(0, 0, cam.width, cam.height);
    // From here on, raster pixels.
    const [ox, oy] = cam.toScreen(0, 0);
    ctx.setTransform(ratio * s, 0, 0, ratio * s, ratio * ox, ratio * oy);
    ctx.imageSmoothingEnabled = s < 2.5;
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
    this.drawNames(ctx, cam, data);
  }

  private drawNames(ctx: CanvasRenderingContext2D, cam: RegionCamera, data: RegionData): void {
    const taken: Box[] = [];
    const fit = cam.fitScale();
    const zoomed = cam.scale / fit;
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
    if (st.landPct > 0) row('Highest', goTo(`${whole(st.highest)} m`, st.highestX, st.highestY));
    if (st.deepest > 0) row('Deepest sea', `${whole(st.deepest)} m`);
    row('Rivers', `${whole(st.riverKm)} km`, `${whole(data.rivers.length)} drawn`);
    if (st.lakes) row('Lakes', whole(st.lakes));
    if (st.islands) row('Islands', whole(st.islands));
    if (st.villages) row('Villages', whole(st.villages), `beside ${whole(data.towns.length)} ${data.towns.length === 1 ? 'town' : 'towns'} of the world's map`);
    if (st.farmKm2) row('Fields', `${whole(st.farmKm2)} km²`, `${((100 * st.farmKm2) / (data.sizeKm * data.sizeKm)).toFixed(1)} % of the square`);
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
    const [x, y] = this.cam.toRaster(sx, sy);
    const [x1] = this.cam.toRaster(sx + 12, sy);
    return townNear(data.towns, x, y, Math.abs(x1 - x));
  }

  /** The ruin of the region under a point of the screen, null for none. */
  private ruinAt(sx: number, sy: number): NonNullable<RegionData['ruins']>[number] | null {
    const data = this.data;
    if (!data?.ruins?.length || !this.on.sights) return null;
    const [x, y] = this.cam.toRaster(sx, sy);
    const [x1] = this.cam.toRaster(sx + 10, sy);
    const k = townNear(data.ruins, x, y, Math.abs(x1 - x));
    return k < 0 ? null : data.ruins[k];
  }

  /** Says what a ruin was, where the ground's readout stands. */
  private paintRuin(r: NonNullable<RegionData['ruins']>[number]): void {
    window.clearTimeout(this.probeTimer);
    this.probeAbort?.abort();
    this.probeAt = '';
    this.readout.replaceChildren(h('strong', '', `${r.name} · ${ruinLine(r)}`), h('span', '', r.note));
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
    this.queue();
  }

  // ---- pointer, wheel and keys ---------------------------------------------

  private resize(): void {
    const w = this.root.clientWidth;
    const hgt = this.root.clientHeight;
    if (!w || !hgt) return;
    this.dpr = Math.min(window.devicePixelRatio || 1, 2);
    this.canvas.width = Math.round(w * this.dpr);
    this.canvas.height = Math.round(hgt * this.dpr);
    this.cam.resize(w, hgt);
    this.queue();
  }

  private local(e: { clientX: number; clientY: number }): [number, number] {
    const r = this.canvas.getBoundingClientRect();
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
        '+': () => this.cam.zoomAt(1.5, this.cam.width / 2, this.cam.height / 2),
        '=': () => this.cam.zoomAt(1.5, this.cam.width / 2, this.cam.height / 2),
        '-': () => this.cam.zoomAt(1 / 1.5, this.cam.width / 2, this.cam.height / 2),
        '0': () => this.cam.fit(),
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

  // ---- the readout -----------------------------------------------------------

  private queueProbe(sx: number, sy: number, wait = 70): void {
    const data = this.data;
    if (!data) return;
    const [rx, ry] = this.cam.toRaster(sx, sy);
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
    if (!data || !this.ready(this.layer)) {
      this.actions.status('The picture is still being drawn. Try again in a moment.', 'info', 5);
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
    const blob = await new Promise<Blob | null>((done) => out.toBlob(done, 'image/png'));
    if (!blob) {
      this.actions.status('The picture could not be made.', 'error', 6);
      return;
    }
    const url = URL.createObjectURL(blob);
    const place = (v: number, pos: string, neg: string) => `${Math.abs(v).toFixed(2)}${v >= 0 ? pos : neg}`;
    this.actions.download(url, `region-${place(data.lat, 'N', 'S')}${place(data.lon, 'E', 'W')}-${data.sizeKm}km-${this.layer}.png`);
    window.setTimeout(() => URL.revokeObjectURL(url), 30_000);
  }
}
