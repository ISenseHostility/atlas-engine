import { api, fantasyTag, type Peoples } from '../api/client';
import type { App } from './app';

// The races of the world on screen's peoples. The server shares them out
// from the finished map; they are asked for once for each world, and again
// when the fantasy races are switched on or off.

let held: { key: string; data: Peoples | null; asked: Promise<Peoples | null> } | null = null;

/** The races once the server has said them; null where it has none to say. */
export function loadPeoples(app: App): Promise<Peoples | null> {
  const key = app.world.keys.countries;
  if (!key || !app.manifest('countries')?.cultures?.length) return Promise.resolve(null);
  const tag = key + fantasyTag();
  if (held?.key !== tag) {
    const mine = {
      key: tag,
      data: null as Peoples | null,
      asked: api.peoples(key).then(
        (data) => {
          mine.data = data;
          if (held === mine) {
            // The key of the cultures and the readout say the races: draw them again.
            app.display.queueDisplay();
            app.probe.queueProbe();
          }
          return data;
        },
        () => null, // an older server
      ),
    };
    held = mine;
  }
  return held.asked;
}

/** The races as far as they are known now; asks for them where they are not. */
export function peoplesNow(app: App): Peoples | null {
  void loadPeoples(app);
  return held?.data ?? null;
}
