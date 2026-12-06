// The view in the link: beside the recipe, the address says what the page
// shows (the layer, the clock, the month, the era, the open card, the pin,
// globe or flat map, the overlays that are on and where the camera stands),
// and a link opened elsewhere shows the same. See viewlink.ts for the words.

import { recipeURL } from '../state';
import { layersFor } from '../ui/stages';
import type { ViewState } from '../ui/stages';
import { describeView, linkedViewOf, OVERLAYS, overlaySwitches, parseView, viewText, type LinkedView, type OverlaySwitches } from '../viewlink';
import type { App, Core } from './app';

const DEG = 180 / Math.PI;

export interface Link {
  /** What the page shows may have changed: the address follows after a moment of quiet. */
  note(): void;
  /** Brings the address in line with what the page shows, now. */
  capture(): void;
  /** Opens the card, the era and the pin the link named, once the world they belong to is all there. */
  openLinked(): void;
  /** What the link says of the view, in words; '' when it says nothing. */
  describe(): string;
}

/** The switches a link carries, as the view has them. */
function switchesOf(view: ViewState): OverlaySwitches {
  const out = {} as OverlaySwitches;
  for (const key of Object.values(OVERLAYS)) out[key] = view[key];
  return out;
}

/** How often the address is checked against the camera and the switches, ms. */
const WATCH_MS = 500;

/**
 * Sets the view a page starts with from its link: the layer, the clock, the
 * month, globe or flat map and the overlays need no world, so they are in
 * place before anything is drawn. Returns what the link asked for.
 */
export function startView(core: Pick<Core, 'schema' | 'defaults' | 'params' | 'view'>): LinkedView {
  const { view } = core;
  const linked = 'view' in core.defaults ? parseView(core.params.view) : {};
  if (linked.layer && layersFor(core.schema.stages).some(([id]) => id === linked.layer)) {
    view.layer = linked.layer;
    // The streaks come with the Wind and Ocean currents layers.
    view.flow = linked.layer === 'wind';
    view.currents = linked.layer === 'currents';
  } else {
    delete linked.layer;
  }
  if (linked.flat) {
    view.view = 'map';
    view.projection = linked.flat;
  }
  // After the layer, which brings its own streaks: the link says which switches were on.
  if (linked.overlays !== undefined) Object.assign(view, overlaySwitches(linked.overlays));
  if (linked.clock !== undefined) {
    view.night = true;
    view.clock = linked.clock;
    view.clockDay = linked.day ?? 0;
  }
  if (linked.month !== undefined) view.month = linked.month;
  return linked;
}

export function createLink(app: App, linked: LinkedView): Link {
  const { params, defaults, view, viewDefaults, state } = app;
  const carried = 'view' in defaults;
  // The card, the era and the pin of the link wait for their world; until then they stay in the address.
  let opened = !(linked.era !== undefined || linked.country !== undefined || linked.pin);
  const seed = String(params.seed);
  const { globe, map } = app.scene;
  const round = (v: number, to: number) => Math.round(v * to) / to || 0;
  /** The camera of the view shown, as a link writes it. */
  const cameraOf = (): [number, number, number] => {
    const c = view.view === 'globe' ? globe.cameraNow() : map.cameraNow();
    return [round(c.lon * DEG, 10), round(c.lat * DEG, 10), Math.round(c.zoom * 100)];
  };
  // Where a page opens with its camera: a link says nothing of a camera that still stands there.
  const opening = { globe: cameraOf().join(), map: '0,0,100' };
  const placeCamera = () => {
    if (!linked.camera) return;
    const [lon, lat, zoom] = linked.camera;
    if (view.view === 'globe') globe.setCamera(lon / DEG, lat / DEG, zoom / 100);
    else map.setCamera(lon / DEG, lat / DEG, zoom / 100);
  };
  placeCamera();
  // And again once the picture has its size: how far the flat map can be slid depends on its shape.
  requestAnimationFrame(() => requestAnimationFrame(placeCamera));

  function now(): LinkedView {
    const era = app.eraShown();
    const v = linkedViewOf({
      layer: view.layer,
      defaultLayer: viewDefaults.layer,
      night: view.night,
      clock: view.clock,
      clockDay: view.clockDay,
      month: view.month,
      era,
      country: app.places.card.country,
      polity: app.places.card.polity,
      pin: state.pin ? [state.pin[0] * DEG, state.pin[1] * DEG] : null,
      flat: view.view === 'map' ? view.projection : null,
      overlays: switchesOf(view),
      defaultOverlays: { ...switchesOf(viewDefaults), flow: view.layer === 'wind', currents: view.layer === 'currents', night: view.clock !== null && view.night ? true : viewDefaults.night },
      camera: cameraOf().join() === opening[view.view] ? null : cameraOf(),
    });
    if (!opened && String(params.seed) === seed) {
      if (v.era === undefined && v.country === undefined) Object.assign(v, { era: linked.era, polity: linked.polity, country: linked.country });
      if (!v.pin) v.pin = linked.pin;
      for (const key of Object.keys(v) as (keyof LinkedView)[]) if (v[key] === undefined) delete v[key];
    }
    return v;
  }

  function capture(): void {
    window.clearTimeout(timer);
    timer = 0;
    if (!carried) return;
    const text = viewText(now());
    if (text === String(params.view ?? '')) return;
    params.view = text;
    history.replaceState(null, '', recipeURL(location.pathname, params, defaults));
    // The list of recent worlds opens each where it was left.
    app.recent?.review();
  }

  let timer = 0;
  function note(): void {
    if (!carried) return;
    window.clearTimeout(timer);
    // Not with every step of a drag or a running clock: browsers allow only so many changes of the address.
    timer = window.setTimeout(capture, 400);
  }

  function openLinked(): void {
    if (opened) return;
    // The steps can all be ready before what they made has been fetched: a card opened now would be empty.
    if (!app.manifest('countries') || !app.manifest(app.schema.final)) return;
    opened = true;
    // Another world has been made since: its countries and towns are not the link's.
    if (String(params.seed) !== seed) return;
    if (linked.era !== undefined) {
      if (app.historyNow()) {
        app.controls.timeline.showEra(linked.era);
        if (linked.polity !== undefined) app.places.openState(linked.polity, !linked.pin && !linked.camera);
      }
    } else if (linked.country !== undefined) {
      app.places.openCountry(linked.country, !linked.pin && !linked.camera);
    }
    if (linked.pin) {
      const [lon, lat] = linked.pin;
      const named = app.places.placeAt(lon, lat);
      app.places.showPlace(lon, lat, named?.name ?? '', named?.span ?? 0, true, !linked.camera);
    }
    // Where the link says the camera stood is where it stands, whatever the card and the pin turned.
    placeCamera();
    note();
  }

  // The camera and the switches change without a word to this file: the address is checked against them, and follows once they stand still.
  let seen = '';
  if (carried) {
    window.setInterval(() => {
      if (timer || document.hidden) return;
      const text = viewText(now());
      if (text === String(params.view ?? '')) seen = text;
      else if (text === seen) capture();
      else seen = text;
    }, WATCH_MS);
  }

  const describe = () =>
    describeView(
      now(),
      (id) => layersFor(app.schema.stages).find(([layer]) => layer === id)?.[1],
      app.manifest('nature')?.calendar?.dayHours ?? 24,
    );

  return { note, capture, openLinked, describe };
}
