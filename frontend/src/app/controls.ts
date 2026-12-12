import { api } from '../api/client';
import { clockOfSun, sunLongitude, wrapDay } from '../daytime';
import { eclipseNow, nextEclipse, shadowNow, shadowPlace, type Eclipse } from '../eclipses';
import { ICONS } from '../ui/icons';
import { Pipeline } from '../ui/pipeline';
import { Settings } from '../ui/settings';
import { layersFor, type ViewState } from '../ui/stages';
import { Timeline } from '../ui/timeline';
import { Toolbar } from '../ui/toolbar';
import type { App } from './app';
import { download, el } from './dom';
import { changeUnits } from './units';

export interface Controls {
  pipeline: Pipeline;
  settings: Settings;
  toolbar: Toolbar;
  timeline: Timeline;
  /** A switch or the layer of the view was set from outside the toolbar: everything that shows it follows. */
  viewChanged(key: keyof ViewState): void;
}

/** The controls around the planet: the pipeline and its settings panel, the toolbar, the timeline and the zoom buttons. */
export function createControls(app: App): Controls {
  const { schema, defaults, params, terrainKeys, view, viewDefaults, state, atPresent, requestParams } = app;
  const { setStatus } = app.status;
  const { renderer, globe, map } = app.scene;
  const biomeInput = el<HTMLInputElement>('biome-file');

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
    app.scene.applyView();
    toolbar.refresh();
    // The tides on a country's card are those of the clock's day and hour.
    if (key === 'clock' || key === 'clockDay' || key === 'clockPlaying' || key === 'night') app.places.refreshTides();
    // A measured journey sets out at the clock's day and hour, in the month shown.
    if (app.measure.on && ['clock', 'clockDay', 'clockPlaying', 'night', 'month', 'season'].includes(key)) app.tools.paintRuler();
    // The Weather layer shows the clock's day.
    if (['layer', 'season', 'month', 'textureSize', 'flow', 'currents', 'borders', 'night', 'clouds', 'palette', 'patterns'].includes(key) || (key === 'clockDay' && view.layer === 'weather'))
      app.display.queueDisplay();
    else app.scene.queueOverlays();
    app.probe.queueProbe();
    // A shared link carries the layer, the clock and the month.
    if (['layer', 'night', 'clock', 'clockDay', 'clockPlaying', 'month', 'season'].includes(key)) app.link.note();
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
    showPanel(!(railLayout.matches && id === state.selected && panelOpen()));
    state.selected = id;
    pipeline.select(id);
    settings.showStage(id);
    app.run.syncChrome();
  });
  el('pipeline').append(panelButton);

  const settings = new Settings(el('settings'), schema, params, defaults, view, viewDefaults, {
    paramsChanged: (final, key) => {
      if (terrainKeys.has(key)) state.importId = null;
      // Monsters and the kinds to a place change no stage: only what is said of the beasts. Nor do the fantasy races
      // of a map drawn first; where the history makes the map they have a hand in it, and the plan below says so.
      if (final && (key === 'monsters' || key === 'fantasyRaces' || key === 'madeRaces' || key === 'speciesRichness' || key === 'strangeLife')) {
        app.display.queueDisplay();
        app.probe.queueProbe();
        if (app.places.card.country !== null) app.places.openCountry(app.places.card.country);
      }
      app.scene.applyView(); // the axial tilt sets the season's light
      app.run.syncChrome();
      if (final) app.run.queuePlan();
    },
    viewChanged,
    unitsChanged: (units) => changeUnits(app, units),
    loadBiomeTable: () => biomeInput.click(),
    resetBiomeTable: () => {
      if (state.biomeTable === null) return;
      state.biomeTable = null;
      setStatus('Using the built-in rules table.', 'info', 6);
      app.run.syncChrome();
      app.run.queuePlan();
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

  /** How far round from the star the globe is turned to show a moon in the planet's shadow, in radians. */
  const MOON_VIEW = (55 * Math.PI) / 180;
  // The next eclipse is looked for once, and again when the clock has passed it or gone back before the search began.
  let ahead: { calendar: unknown; from: number; next: Eclipse | null } | null = null;
  const toolbar = new Toolbar(el('toolbar'), view, viewChanged, layersFor(schema.stages), {
    hours: () => Number(params.dayLength) || 24,
    shown: () => clockOfSun(app.scene.sunLonNow()),
    moons: () => app.scene.moonsNow(),
    eclipse: () => {
      const calendar = app.manifest('nature')?.calendar;
      const time = app.scene.timeNow();
      if (!ahead || ahead.calendar !== calendar || time < ahead.from || (ahead.next !== null && time >= ahead.next.time)) {
        ahead = { calendar, from: time, next: nextEclipse(calendar, time + 1e-6) };
      }
      return { now: eclipseNow(calendar, time), next: ahead.next, moons: calendar?.moons.length ?? 0 };
    },
    showEclipse: (e) => {
      // An eclipse of the star is seen under the moon's shadow; one of a moon wherever that moon is up.
      const calendar = app.manifest('nature')?.calendar;
      const sunLon = sunLongitude(wrapDay(e.time));
      const tilt = app.scene.globe.declination;
      const shadow = e.of === 'star' ? shadowNow(calendar, e.time) : null;
      const [lon, lat] = shadow ? shadowPlace(shadow, sunLon, tilt) : e.of === 'moon' ? [sunLon + Math.PI, -tilt] : [sunLon, tilt];
      if (view.view !== 'globe') app.scene.map.flyTo(lon, lat);
      // The globe is seen from outside: straight over the darkened moon only its far side would show, so it is looked at from the evening side, past the edge of the night.
      else if (e.of === 'moon') app.scene.globe.flyTo(sunLon + MOON_VIEW, 0);
      else app.scene.globe.flyTo(lon, lat);
    },
  });

  const timeline = new Timeline(
    el('timeline'),
    (mode, index) => {
      const entering = mode === 'history' && state.timelineMode !== 'history';
      const cardBefore = { country: app.places.card.country, polity: app.places.card.polity };
      state.timelineMode = mode;
      if (mode === 'history') {
        state.frameIndex = null;
        state.eraIndex = index;
      } else {
        state.frameIndex = index;
        state.eraIndex = null;
      }
      if (!atPresent()) {
        // The ruler and the edit tool belong to the world of today.
        app.tools.setMeasuring(false);
        app.tools.setEditing(false);
      }
      // The card follows the slider: a country becomes the state it was then, and a state of the past the country it is today.
      app.places.followTimeline(cardBefore);
      // The history is told in borders: without them on, the timeline turns to the Countries layer, unless the layer shown follows the eras itself.
      if (entering && !['countries', 'diplomacy', 'languages'].includes(view.layer) && !view.borders) {
        view.layer = 'countries';
        viewChanged('layer');
      }
      app.display.queueDisplay();
      app.probe.queueProbe();
      app.link.note();
    },
    // A line of the history: the view turns to where it happened.
    (event) => app.places.showPlace(event.lon, event.lat, '', 18, false),
  );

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

  biomeInput.addEventListener('change', async () => {
    const file = biomeInput.files?.[0];
    biomeInput.value = '';
    if (!file) return;
    try {
      const text = await file.text();
      JSON.parse(text);
      state.biomeTable = text;
      await api.plan(requestParams()); // the server validates the table
      setStatus(`Using the rules table from ${file.name}. Press Generate to apply it.`);
      app.run.syncChrome();
      app.run.queuePlan();
    } catch (err) {
      state.biomeTable = null;
      app.run.syncChrome();
      setStatus(`Could not use ${file.name}: ${(err as Error).message}`, 'error');
    }
  });

  return { pipeline, settings, toolbar, timeline, viewChanged };
}
