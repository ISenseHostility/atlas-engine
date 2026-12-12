import { api, type Sky } from '../api/client';
import { skyTowns } from '../sky';
import { createSkyDialog } from '../ui/skydialog';
import type { App } from './app';
import { download, el } from './dom';

/** The night sky: a chart of the stars over any town of the world on screen. */
export interface SkyPart {
  /** Opens the chart over a town, by its name; over the largest capital when none is named. */
  open(town?: string): void;
}

export function createSkyPart(app: App): SkyPart {
  const { world, view, manifest } = app;
  const dialog = createSkyDialog(document.body, download);
  let held: { key: string; asked: Promise<Sky | null> } | null = null;

  function open(town?: string): void {
    const political = manifest('countries');
    const key = world.keys.countries;
    if (!political?.countries?.length || !key) {
      app.status.setStatus('The stars are named by the peoples of the world: generate it through its countries first.', 'info', 6);
      return;
    }
    dialog.open({
      towns: skyTowns(political.countries, political.cities ?? []),
      cultures: political.cultures ?? [],
      calendar: manifest('nature')?.calendar,
      town,
      day: Math.max(0, Math.round(view.clockDay)),
      chartURL: (t, day, time, culture, width) => api.skyChartURL(key, { place: t.name, lat: t.lat, day, time, culture, width }),
      sky: () => {
        // An older server has no sky to tell of: the chart is all there is.
        const mine = held?.key === key ? held : { key, asked: api.sky(key).catch((): Sky | null => null) };
        held = mine;
        return mine.asked;
      },
    });
  }

  // Over the capital of the country on the card, where one is out.
  el<HTMLButtonElement>('sky-toggle').addEventListener('click', () => {
    const id = app.places.card.country;
    open(id === null ? undefined : manifest('countries')?.countries?.find((r) => r.id === id)?.capital);
  });
  return { open };
}
