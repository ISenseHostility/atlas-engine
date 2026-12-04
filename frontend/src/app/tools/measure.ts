import { api } from '../../api/client';
import { nearestTown } from '../../measure';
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
      paintRuler();
    },
    close: () => setMeasuring(false),
    goTo: (town) => app.places.showPlace(town.lon, town.lat, town.name, 0, false),
  });

  function paintRuler(): void {
    if (!measure.on) {
      ruler.hide();
    } else {
      const list = app.places.towns();
      const road = measure.road;
      const via = road && typeof road === 'object' && road.found ? road.via.map((site) => list[site]?.name ?? '').filter((name) => name !== '') : [];
      ruler.show(measure.ends, road, via, radiusKm(), measure.journey);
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
          // The heights along the way and the days by month follow; an older server has neither.
          if (route.found)
            api.profile(world.keys.countries, pair[0].site, pair[1].site).then(
              (journey) => {
                if (measure.ends !== pair || !journey.found) return;
                measure.journey = journey;
                paintRuler();
              },
              () => undefined,
            );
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

  return { setMeasuring, paintRuler, measureAt };
}
