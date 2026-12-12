import { api, fantasyTag, type Bestiary, type Peoples, type Script } from '../api/client';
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

let writing: { key: string; asked: Promise<Script[] | null> } | null = null;

/** The scripts of the world on screen, one to a family of its languages; null where the server has none. */
export function loadScripts(app: App): Promise<Script[] | null> {
  const key = app.world.keys.countries;
  if (!key || !app.manifest('countries')?.countries) return Promise.resolve(null);
  if (writing?.key !== key) {
    writing = {
      key,
      asked: api.scripts(key).then(
        (got) => got.scripts,
        () => null, // an older server
      ),
    };
  }
  return writing.asked;
}

const LETTERED = 'atlas.flags.lettered';

/** Whether the flags are lettered with their countries' names: kept from one visit to the next. */
export function flagsLettered(): boolean {
  try {
    return localStorage.getItem(LETTERED) === '1';
  } catch {
    return false;
  }
}
export function setFlagsLettered(on: boolean): void {
  try {
    if (on) localStorage.setItem(LETTERED, '1');
    else localStorage.removeItem(LETTERED);
  } catch {
    // Storage is off: the switch holds for this visit.
  }
}

let beasts: { key: string; data: Bestiary | null } | null = null;

/**
 * The beasts and plants of the world on screen as far as they are known
 * now, with the herds its peoples keep and the lairs of its monsters; asks
 * for them where they are not. Null before the countries are drawn, and on
 * a server that has none to tell of.
 */
export function bestiaryNow(app: App): Bestiary | null {
  const key = app.world.keys.countries;
  if (!key || !app.manifest('countries')?.countries) return null;
  const tag = key + fantasyTag();
  if (beasts?.key !== tag) {
    const mine = { key: tag, data: null as Bestiary | null };
    beasts = mine;
    api.wildlife(key).then(
      (data) => {
        mine.data = data;
        if (beasts !== mine) return;
        // The lairs are named on the map and found by name: draw them.
        app.scene.queueOverlays();
        app.probe.queueProbe();
      },
      () => undefined, // an older server
    );
  }
  return beasts.data;
}

/** The races as far as they are known now; asks for them where they are not. */
export function peoplesNow(app: App): Peoples | null {
  void loadPeoples(app);
  return held?.data ?? null;
}
