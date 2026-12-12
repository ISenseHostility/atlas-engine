import { api, fantasyTag, type LoreIndex, type LoreOf } from '../api/client';
import { loreKey } from '../lore';
import { createCodexDialog } from '../ui/codexdialog';
import type { App } from './app';
import { el } from './dom';

/** The Codex: the lore of the world on screen, chapter by chapter, and what it says of each country. */
export interface CodexPart {
  /** Opens the Codex, at a chapter and a country when they are named. */
  open(chapter?: string, country?: number): void;
  /** What the lore says of a country; null where the world has no lore, or the server none to give. */
  of(country: number): Promise<LoreOf | null>;
}

export function createCodexPart(app: App): CodexPart {
  const { world, manifest } = app;
  const dialog = createCodexDialog(document.body);
  let held: { tag: string; asked: Promise<LoreIndex | null> } | null = null;

  /** The key the lore is asked by now, with the switches it is read under. */
  const keyNow = (): string | null => loreKey(world.keys, (stage) => !!manifest(stage));

  function index(key: string): Promise<LoreIndex | null> {
    const tag = key + fantasyTag();
    // An older server has no lore to tell.
    const mine = held?.tag === tag ? held : { tag, asked: api.lore(key).catch((): LoreIndex | null => null) };
    held = mine;
    return mine.asked;
  }

  function open(chapter?: string, country?: number): void {
    const key = keyNow();
    if (!key) {
      app.status.setStatus('The Codex is read off the history of the world: generate it through its history first.', 'info', 6);
      return;
    }
    void index(key).then((got) => {
      if (!got?.chapters.length) {
        app.status.setStatus('This world has no lore to tell yet. Generate it through its history, then open the Codex.', 'info', 6);
        return;
      }
      const countries = manifest('countries')?.countries ?? [];
      dialog.open({
        index: got,
        chapter: (name) => api.loreChapter(key, name),
        countryName: (id) => countries.find((c) => c.id === id)?.name ?? '',
        start: chapter,
        country,
        show: (e) => {
          if (e.lon !== undefined && e.lat !== undefined) app.places.showPlace(e.lon, e.lat, e.title, 0);
        },
        openCountry: (id) => app.places.openCountry(id, true),
      });
    });
  }

  el<HTMLButtonElement>('codex-toggle').addEventListener('click', () => open(undefined, app.places.card.country ?? undefined));
  return {
    open,
    of(country) {
      const key = keyNow();
      if (!key) return Promise.resolve(null);
      return api.loreOf(key, country).catch((): LoreOf | null => null);
    },
  };
}
