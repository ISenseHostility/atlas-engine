import { buildTour, type TourStop } from '../tour';
import { TourPanel } from '../ui/tourpanel';
import type { ViewState } from '../ui/stages';
import type { App } from './app';
import { el } from './dom';
import { bestiaryNow } from './folk';

/** The guided tour: one button that flies through the story of the world on screen. */
export interface Tour {
  /** Whether a tour is running. */
  readonly on: boolean;
  start(): void;
  end(): void;
  /** A world has finished growing: a visitor who has not seen the tour is told of it, once. */
  offer(): void;
}

const SEEN = 'atlas.tour.seen';
const seen = (): boolean => {
  try {
    return localStorage.getItem(SEEN) === '1';
  } catch {
    return true;
  }
};
const markSeen = (): void => {
  try {
    localStorage.setItem(SEEN, '1');
  } catch {
    // Storage is off: the tour is offered again next time.
  }
};

export function createTour(app: App): Tour {
  const { view, world, state, manifest, params, reducedMotion } = app;
  const button = el<HTMLButtonElement>('tour');
  let stops: TourStop[] = [];
  let at = 0;
  let running = false;
  let held = false;
  /** Whether the tour moves on by itself: not where motion is unwanted, nor through a tour of one stop. */
  let runs = false;
  /** What the view showed before the tour, put back when it ends. */
  let before: Pick<ViewState, 'layer' | 'borders' | 'names' | 'sights'> | null = null;
  let frame = 0;
  let began = 0;
  let spent = 0;
  let drift = 0;

  const panel = new TourPanel(el('stage'), {
    back: () => go(at - 1),
    next: () => (at >= stops.length - 1 ? end() : go(at + 1)),
    hold: (on) => {
      held = on;
      began = performance.now();
      panel.paintHold(held, runs);
    },
    end: () => end(),
  });
  if (!seen()) button.dataset.fresh = '';

  const setView = <K extends 'layer' | 'borders' | 'names' | 'sights'>(key: K, value: ViewState[K] | undefined): void => {
    if (value === undefined || view[key] === value) return;
    view[key] = value;
    app.controls.viewChanged(key);
  };

  /** Turns the timeline to where a stop stands. */
  function setTime(stop: TourStop): void {
    const { timeline } = app.controls;
    window.clearInterval(drift);
    if (stop.time.kind === 'era') {
      timeline.showEra(stop.time.era);
      return;
    }
    if (stop.time.kind === 'drift') {
      timeline.setMode('drift', true);
      const frames = timeline.stops;
      if (reducedMotion || frames < 2) {
        // Without motion the drift is told by its first frame.
        timeline.show(0);
        return;
      }
      // The whole drift in three quarters of the stop's time, then the finished world.
      let n = 0;
      timeline.show(0);
      drift = window.setInterval(
        () => {
          if (held) return;
          n++;
          timeline.show(Math.min(n, frames));
          if (n >= frames) window.clearInterval(drift);
        },
        Math.max(40, (stop.seconds * 750) / frames),
      );
      return;
    }
    // Today: the last stop of whichever track the timeline is on.
    if (state.timelineMode === 'history' && state.eraIndex !== null) timeline.showEra(Number.MAX_SAFE_INTEGER);
    if (state.frameIndex !== null) {
      timeline.setMode('drift', true);
      timeline.show(timeline.stops);
    }
  }

  function go(next: number): void {
    if (!running || next < 0 || next >= stops.length) return;
    at = next;
    const stop = stops[at];
    setTime(stop);
    setView('layer', stop.layer);
    setView('borders', stop.borders);
    setView('names', stop.names);
    setView('sights', stop.sights);
    if (stop.country !== undefined) app.places.openCountry(stop.country);
    else app.places.closeCard();
    if (stop.at) app.places.showPlace(stop.at.lon, stop.at.lat, stop.at.name ?? '', stop.at.span, Boolean(stop.at.name));
    else if (view.view === 'globe') app.scene.globe.reset();
    else app.scene.map.reset();
    panel.show(stop, at, stops.length);
    began = performance.now();
    spent = 0;
  }

  /** Moves the bar, and the tour on when the stop's time has run. */
  function tick(): void {
    if (!running) return;
    frame = requestAnimationFrame(tick);
    if (!runs) return;
    const now = performance.now();
    if (!held) spent += now - began;
    began = now;
    const share = spent / (stops[at].seconds * 1000);
    panel.progress(share);
    if (share < 1) return;
    if (at >= stops.length - 1) {
      // The last stop stays until it is closed.
      held = true;
      panel.paintHold(true, true);
      return;
    }
    go(at + 1);
  }

  function start(): void {
    if (running) return end();
    const political = manifest('countries');
    const drifted = manifest('drift')?.frames;
    stops = buildTour({
      seed: String(params.seed ?? ''),
      terrain: Boolean(app.shown.elevation),
      driftFrames: drifted?.count ?? 0,
      driftMyr: drifted?.myr?.length ? Math.abs(drifted.myr[drifted.myr.length - 1] - drifted.myr[0]) : undefined,
      climate: Boolean(manifest('climate')),
      biomes: Boolean(manifest('biomes')),
      countries: political?.countries,
      history: app.historyNow(),
      lairs: political?.countries ? (bestiaryNow(app)?.lairs ?? []) : [],
    });
    // The tools belong to a visitor at the wheel: the tour puts them away.
    app.tools.setMeasuring(false);
    app.tools.setEditing(false);
    app.tools.setRegioning(false);
    app.tools.setSculpting(false);
    app.tools.setNoting(false);
    before = { layer: view.layer, borders: view.borders, names: view.names, sights: view.sights };
    running = true;
    held = false;
    runs = !reducedMotion && stops.length > 1;
    // Told how to grow a planet, a visitor has not seen the tour yet.
    if (stops.length > 1) {
      markSeen();
      delete button.dataset.fresh;
    }
    button.setAttribute('aria-pressed', 'true');
    panel.paintHold(false, runs);
    go(0);
    panel.focus();
    cancelAnimationFrame(frame);
    frame = requestAnimationFrame(tick);
  }

  function end(): void {
    if (!running) return;
    running = false;
    cancelAnimationFrame(frame);
    window.clearInterval(drift);
    panel.hide();
    button.setAttribute('aria-pressed', 'false');
    // Back to today, and to what the view showed before.
    setTime({ id: 'end', title: '', text: '', time: { kind: 'present' }, seconds: 0 });
    if (before) {
      setView('layer', before.layer);
      setView('borders', before.borders);
      setView('names', before.names);
      setView('sights', before.sights);
    }
    before = null;
    app.dropPin();
    app.probe.queueProbe();
    button.focus({ preventScroll: true });
  }

  button.addEventListener('click', () => start());
  // The arrow keys step through the tour and Escape ends it, before anything else hears the key.
  document.addEventListener(
    'keydown',
    (e) => {
      if (!running || (e.target as HTMLElement | null)?.closest?.('input, textarea, select, dialog')) return;
      if (e.key === 'Escape') end();
      else if (e.key === 'ArrowRight') at >= stops.length - 1 ? end() : go(at + 1);
      else if (e.key === 'ArrowLeft') go(at - 1);
      else return;
      e.preventDefault();
      e.stopPropagation();
    },
    true,
  );

  let offered = false;
  function offer(): void {
    if (offered || running || seen() || !world.keys.countries || !manifest('countries')?.countries) return;
    offered = true;
    app.status.setStatus('New here? The compass at the top is a tour of this world’s story in two minutes: its drift, its climate, its countries and their history.', 'info', 14);
  }

  return {
    get on() {
      return running;
    },
    start,
    end,
    offer,
  };
}
