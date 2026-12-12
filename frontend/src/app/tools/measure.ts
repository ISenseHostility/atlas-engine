import { api } from '../../api/client';
import { monthOfDay } from '../../journey';
import { nearestTown, type Town } from '../../measure';
import { Ruler } from '../../ui/ruler';
import type { App } from '../app';
import { el } from '../dom';

export interface Measuring {
  setMeasuring(on: boolean): void;
  /** Draws the ruler's panel and its lines on the planet again. */
  paintRuler(): void;
  /** A click with the measure tool out: the town nearest the pointer becomes an end of the line. Degrees. */
  measureAt(lonDeg: number, latDeg: number): void;
}

/** The measure tool: the distance between two towns, as the crow flies and by road and sea. */
export function createMeasuring(app: App): Measuring {
  const { world, measure, manifest, atPresent, toPresent, radiusKm, dropPin } = app;
  const { setStatus } = app.status;
  const { stageEl } = app.scene;

  const measureButton = el<HTMLButtonElement>('measure-toggle');
  const ruler = new Ruler(el('ruler'), {
    restart: () => {
      measure.ends = [];
      measure.road = null;
      measure.journey = null;
      measure.log = null;
      measure.avoid = [];
      paintRuler();
    },
    close: () => setMeasuring(false),
    goTo: (town) => app.places.showPlace(town.lon, town.lat, town.name, 0, false),
    avoid: (countries) => {
      if (measure.ends.length !== 2) return;
      measure.avoid = countries;
      measure.journey = null;
      measure.log = null;
      findWay(measure.ends);
      paintRuler();
    },
  });

  /** The moment a journey begins: the clock's day and hour, and the month, which is the one on the scrubber or else the one the clock's day falls in. */
  function journeyNow() {
    const calendar = manifest('nature')?.calendar;
    return { calendar, time: app.scene.timeNow(), month: app.monthNow() ?? monthOfDay(calendar, Math.round(app.view.clockDay)), dayHours: Number(app.params.dayLength) || 24 };
  }

  /** Asks the server for the way between two towns, and then for the journey along it. */
  function findWay(pair: Town[]): void {
    const avoid = measure.avoid;
    const current = () => measure.ends === pair && measure.avoid === avoid;
    measure.road = 'loading';
    api.route(world.keys.countries, pair[0].site, pair[1].site, avoid).then(
      (route) => {
        if (!current()) return; // other towns were picked meanwhile
        measure.road = route;
        paintRuler();
        // The heights along the way and the days by month follow; an older server has neither.
        if (route.found)
          api.profile(world.keys.countries, pair[0].site, pair[1].site, avoid).then(
            (journey) => {
              if (!current() || !journey.found) return;
              measure.journey = journey;
              paintRuler();
            },
            () => undefined,
          );
      },
      () => {
        if (!current()) return;
        measure.road = 'failed';
        paintRuler();
      },
    );
  }

  // The journey day by day: asked of the server for the clock's moment, and again once the clock has moved on and come to rest.
  let logFor = '';
  let logTimer: number | undefined;
  function wantLog(): void {
    const pair = measure.ends;
    if (!measure.on || pair.length !== 2 || !measure.journey) {
      logFor = '';
      window.clearTimeout(logTimer);
      return;
    }
    const avoid = measure.avoid;
    const start = Math.max(0, Math.round(app.scene.timeNow() * 50) / 50);
    const key = `${world.keys.countries}/${pair[0].site}/${pair[1].site}/${avoid.join(',')}/${start}`;
    if (key === logFor) return;
    logFor = key;
    window.clearTimeout(logTimer);
    logTimer = window.setTimeout(
      () => {
        api.journey(world.keys.countries, pair[0].site, pair[1].site, start, avoid).then(
          (log) => {
            if (logFor !== key || measure.ends !== pair) return;
            measure.log = log;
            paintRuler();
          },
          // An older server, or a world without months: the month's means stay.
          () => undefined,
        );
      },
      measure.log ? 400 : 0,
    );
  }

  function paintRuler(): void {
    if (!measure.on) {
      ruler.hide();
      wantLog();
    } else {
      wantLog();
      const list = app.places.towns();
      const road = measure.road;
      const via = road && typeof road === 'object' && road.found ? road.via.map((site) => list[site]?.name ?? '').filter((name) => name !== '') : [];
      const table = manifest('countries')?.countries ?? [];
      ruler.show(measure.ends, road, via, radiusKm(), measure.journey, {
        journey: journeyNow(),
        log: measure.log,
        avoid: measure.avoid,
        countryName: (id) => table.find((c) => c.id === id)?.name ?? '',
      });
    }
    app.scene.queueOverlays();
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
      app.tools.setEditing(false);
      app.tools.setRegioning(false);
      app.tools.setSculpting(false);
      app.tools.setNoting(false);
    }
    measure.on = on;
    measure.ends = [];
    measure.road = null;
    measure.journey = null;
    measure.log = null;
    measure.avoid = [];
    measureButton.setAttribute('aria-pressed', String(on));
    stageEl.toggleAttribute('data-measure', on);
    if (on) {
      app.places.closeCard();
      dropPin();
    }
    paintRuler();
    app.probe.queueProbe();
  }
  measureButton.addEventListener('click', () => setMeasuring(!measure.on));

  /** A click with the measure tool out: the town nearest the pointer becomes an end of the line. Degrees. */
  function measureAt(lonDeg: number, latDeg: number): void {
    // Within reach of the pointer: 40 pixels, and never more than a few degrees.
    const town = nearestTown(app.places.towns(), lonDeg, latDeg, Math.min(6, 40 / app.scene.scaleNow()));
    if (!town) {
      setStatus('No town there. Pick a town, or a spot close to its ring.', 'info', 5);
      return;
    }
    if (measure.ends.length === 2) {
      measure.ends = [];
      measure.road = null;
      measure.journey = null;
      measure.log = null;
      measure.avoid = [];
    }
    if (measure.ends[0]?.site === town.site) return;
    measure.ends.push(town);
    if (measure.ends.length === 2) findWay(measure.ends);
    paintRuler();
  }

  return { setMeasuring, paintRuler, measureAt };
}
