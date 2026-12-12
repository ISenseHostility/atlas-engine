import { api, type JobEvent } from '../api/client';
import { withPortFlags } from '../countries';
import { withDisasters } from '../chronicle';
import { withFaithEvents } from '../faiths';
import { timelineEras } from '../history';
import { parseStrokes, Sketch } from '../sculpt';
import { recipeURL } from '../state';
import { GROUPS, groupOf, summarize, type Group, type Status } from '../ui/stages';
import type { App, Recipe } from './app';
import { STAGE_TEXT } from './constants';
import { el } from './dom';

export interface Run {
  /** Reads what a finished stage made, and draws the world again with it. */
  loadManifest(stage: string, key: string): Promise<void>;
  /** Takes the stage keys of a new world, and lets go of what belonged to the stages that changed. */
  adopt(keys: Record<string, string>): void;
  /** The settings as they stand. */
  snapshot(): Recipe;
  /** Brings the top bar, the step summaries and the notes in line with the current state. */
  syncChrome(): void;
  /** Asks the server which stages the settings would run, and writes the settings into the address. */
  replan(): Promise<void>;
  /** replan(), once the settings have stood still for a moment. */
  queuePlan(): void;
  generate(): Promise<void>;
}

/** Talking to the server: what a run would cover, the run itself and what its stages made. */
export function createRun(app: App): Run {
  const { schema, defaults, params, world, sculpt, state, manifest, requestParams } = app;
  const { setStatus, setPill, setProgress } = app.status;
  let liveNote = '';

  async function loadManifest(stage: string, key: string): Promise<void> {
    const m = await api.manifest(key);
    if (world.keys[stage] !== key) return; // superseded by a newer job
    // Port towns are marked on their rows here, once, so nothing further on has to look them up in the list of harbours.
    world.manifests.set(stage, stage === 'countries' ? withPortFlags(m) : m);
    if (stage === 'countries') {
      // The edit tool reads its names from this table.
      app.tools.syncEditButton();
      app.tools.paintEditor();
    }
    if (stage === 'drift' && m.frames) app.controls.timeline.setFrames(m.frames.myr, false);
    // The faiths' foundings, schisms and conversions join the history's events.
    if (stage === 'history' || ((stage === 'faiths' || stage === 'chronicle') && world.manifests.get('history'))) {
      const t = timelineEras(world.manifests.get('history')?.history);
      const events = withDisasters(withFaithEvents(t.events, world.manifests.get('faiths')?.faiths), world.manifests.get('chronicle')?.chronicle);
      app.controls.timeline.setEras(t.years, t.notes, events);
      state.timelineMode = app.controls.timeline.mode;
    }
    if (stage === 'chronicle') app.scene.queueOverlays();
    if (stage === 'hydrology') {
      const data = await api.rivers(key);
      if (world.keys.hydrology === key) state.rivers = { key, data: data.rivers };
    }
    if (stage === 'countries') {
      const data = await api.roads(key);
      if (world.keys.countries === key) state.roads = { key, data: data.roads, lanes: data.lanes ?? [] };
    }
    app.display.queueDisplay();
  }

  function adopt(keys: Record<string, string>): void {
    for (const stage of Object.keys(keys)) {
      if (world.keys[stage] !== keys[stage]) world.manifests.delete(stage);
    }
    // Other countries and other towns: what was picked on the old world means nothing on this one.
    if (world.keys.countries !== keys.countries) app.places.forgetPlaces();
    // Another history: its eras are gone until the new one is written.
    if (world.keys.history !== keys.history) {
      state.eraIndex = null;
      app.controls.timeline.setEras([]);
      state.timelineMode = app.controls.timeline.mode;
    }
    world.keys = { ...keys };
  }

  const snapshot = (): Recipe => ({ params: { ...params }, biomeTable: state.biomeTable });

  /** Whether a step's own settings differ from the world on screen. */
  function ownChanged(group: Group | undefined): boolean {
    const base = state.baseline;
    if (!group || !base) return false;
    if (group.id === 'biomes' && state.biomeTable !== base.biomeTable) return true;
    return schema.params.some((s) => s.stage === group.id && params[s.key] !== base.params[s.key]);
  }

  /** A stage's state while nothing is running. */
  const idleStatus = (stage: string): Status => (state.plan?.cached[stage] ? 'ready' : ownChanged(groupOf(stage)) ? 'changed' : 'torun');

  const countStages = (n: number) => `${n} ${n === 1 ? 'stage' : 'stages'}`;

  /** Brings the top bar, the step summaries and the notes in line with the current state. */
  function syncChrome(): void {
    document.title = `${String(params.seed) || 'unnamed'} · Atlas Engine`;
    // The Sculpt tool shows what the recipe holds: a reset or another world may have replaced it.
    if (sculpt.on && !sculpt.drawing) {
      sculpt.sketch = Sketch.parse(String(params.sketch ?? ''));
      sculpt.strokes = parseStrokes(String(params.brushes ?? ''));
      app.tools.paintSculptTool();
    }
    app.tools.syncEditButton();
    for (const group of GROUPS) app.controls.pipeline.setSummary(group.id, summarize(group.id, params, state.biomeTable !== null));
    app.controls.settings.setStatus(app.controls.pipeline.groupStatus(state.selected));

    const toRun = GROUPS.filter((g) => app.controls.pipeline.groupStatus(g.id) !== 'ready');
    // A link that names a region opens it once the world it is cut from is all there.
    if (!state.job && !state.starting && toRun.length === 0) {
      app.tools.openLinkedRegion();
      // And one that names a card, an era or a pinned spot shows them.
      app.link.openLinked();
      // A world that is all there is one to come back to.
      app.recent?.remember();
    }
    const changed = GROUPS.filter((g) => app.controls.pipeline.groupStatus(g.id) === 'changed');
    const failed = GROUPS.filter((g) => app.controls.pipeline.groupStatus(g.id) === 'failed');
    el('generate-count').textContent = state.job || toRun.length === 0 ? '' : countStages(toRun.length);
    if (state.job) {
      app.controls.pipeline.setNote(liveNote || 'Stages run from top to bottom. Cancel keeps the ones already finished.');
      return;
    }

    const rest = `${countStages(toRun.length)} to run`;
    if (failed.length) setPill('error', `${failed[0].title} failed · ${rest}`);
    else if (toRun.length === 0) setPill('ready', 'Up to date');
    else if (changed.length > 2) setPill('pending', `${changed.length} stages changed · ${rest}`);
    else if (changed.length) setPill('pending', `${changed.map((g) => g.title).join(' and ')} changed · ${rest}`);
    else setPill('pending', rest);

    if (toRun.length === 0) {
      app.controls.pipeline.setNote('Every stage is cached. Change a setting and only the stages from there down rerun.');
    } else if (toRun.length === GROUPS.length) {
      app.controls.pipeline.setNote(`Generate runs all ${GROUPS.length} stages, top to bottom.`);
    } else {
      const first = toRun[0];
      const last = toRun[toRun.length - 1];
      const span = first === last ? `${first.title} only` : `${first.title} → ${last.title}`;
      app.controls.pipeline.setNote(`Generate reruns ${span}.${GROUPS.indexOf(first) > 0 ? ' Stages above it stay cached.' : ''}`);
    }
  }

  let planTimer: number | undefined;
  async function replan(): Promise<void> {
    history.replaceState(null, '', recipeURL(location.pathname, params, defaults));
    try {
      state.plan = await api.plan(requestParams());
    } catch (err) {
      setStatus((err as Error).message, 'error');
      return;
    }
    if (state.job) return;
    for (const stage of state.plan.order) app.controls.pipeline.setStatus(stage, idleStatus(stage));
    syncChrome();
  }
  const queuePlan = () => {
    window.clearTimeout(planTimer);
    planTimer = window.setTimeout(() => void replan(), 250);
  };

  function onEvent(e: JobEvent): void {
    const stage = e.stage ?? '';
    const order = state.plan?.order ?? schema.stages;
    const doing = STAGE_TEXT[stage] ?? stage;
    const percent = (frac: number) => `${Math.round(frac * 100)}%`;
    switch (e.type) {
      case 'queued':
        setPill('running', 'Waiting for another planet to finish');
        break;
      case 'started': {
        const frac = order.indexOf(stage) / order.length;
        app.controls.pipeline.setStatus(stage, 'running');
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
        app.controls.timeline.setFrames([...world.liveMyr], true);
        state.timelineMode = app.controls.timeline.mode;
        state.frameIndex = e.n;
        app.display.queueDisplay();
        break;
      case 'cached':
      case 'done':
        app.controls.pipeline.setStatus(stage, 'ready');
        if (stage === 'drift') {
          state.frameIndex = null;
          app.controls.timeline.showFinal();
        }
        if (e.key) void loadManifest(stage, e.key).catch((err) => setStatus((err as Error).message, 'error'));
        break;
      case 'error':
        // Stages that never got to run go back to waiting; the one that broke says so.
        for (const s of order) if (app.controls.pipeline.status(s) !== 'ready') app.controls.pipeline.setStatus(s, ownChanged(groupOf(s)) ? 'changed' : 'torun');
        if (stage) app.controls.pipeline.setStatus(stage, 'failed');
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
        const seconds = state.job ? ((performance.now() - state.job.started) / 1000).toFixed(1) : '';
        state.baseline = state.pending ?? snapshot();
        finishJob();
        state.frameIndex = null;
        state.eraIndex = null;
        app.controls.timeline.showFinal();
        setStatus(`Done in ${seconds} s.`, 'info', 6);
        // Planned again, the manifests are those of this world: then it is one to come back to.
        void replan().then(() => {
          app.recent.remember();
          // A first visit: the tour tells this world's story.
          app.tour.offer();
        });
        app.display.queueDisplay();
        break;
      }
    }
    syncChrome();
  }

  /** After a run stops early: frames of an unfinished drift no longer exist on the server. */
  function dropLiveFrames(): void {
    state.frameIndex = null;
    world.liveMyr = [];
    world.liveSea = [];
    const kept = manifest('drift')?.frames?.myr ?? [];
    app.controls.timeline.setFrames(kept, false);
    app.controls.timeline.showFinal();
    app.display.queueDisplay();
  }

  const generateButton = el<HTMLButtonElement>('generate');
  const cancelButton = el<HTMLButtonElement>('cancel');
  const setBusy = (running: boolean) => {
    generateButton.disabled = running;
    cancelButton.disabled = !running;
    // The edit tool makes no change while a run is under way.
    app.tools.paintEditor();
  };

  function finishJob(): void {
    state.job?.stop();
    state.job = null;
    state.pending = null;
    liveNote = '';
    setBusy(false);
    setProgress(null);
  }

  async function generate(): Promise<void> {
    if (state.job || state.starting) return;
    state.starting = true;
    try {
      const recipe = snapshot();
      const started = await api.startJob(requestParams(), schema.final);
      adopt(started.keys);
      state.pending = recipe;
      world.liveMyr = [];
      world.liveSea = [];
      state.frameIndex = null;
      setBusy(true);
      setStatus('');
      setPill('running', 'Starting…');
      setProgress(0);
      const id = started.jobId;
      state.job = {
        id,
        started: performance.now(),
        stop: api.events(id, onEvent, () => {
          if (state.job?.id === id) {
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
      state.starting = false;
    }
  }

  generateButton.addEventListener('click', () => void generate());
  cancelButton.addEventListener('click', () => {
    if (state.job) void api.cancel(state.job.id);
  });

  return { loadManifest, adopt, snapshot, syncChrome, replan, queuePlan, generate };
}
