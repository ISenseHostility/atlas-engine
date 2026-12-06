import { agoText, parseRecent, RECENT_KEY, recipeKey, remembered, reviewed, type RecentWorld } from '../recent';
import { h } from '../ui/controls';
import { attachMenu } from '../ui/menu';
import type { App } from './app';
import { el } from './dom';

export interface Recent {
  /** A world has been generated: it goes to the top of the list, with the link that opens it as it stands. */
  remember(): void;
  /** The address changed: if it is of a remembered world, the list keeps the newer view. */
  review(): void;
}

/**
 * The worlds generated in this browser, under Recent in the top bar. They
 * are kept in the browser's own storage, here and nowhere else; where the
 * browser gives none (a private window may not), there is no list and
 * nothing else changes.
 */
export function createRecent(app: App): Recent {
  const { setStatus } = app.status;

  const read = (): RecentWorld[] => {
    try {
      return parseRecent(window.localStorage.getItem(RECENT_KEY));
    } catch {
      return [];
    }
  };
  const write = (list: RecentWorld[]): void => {
    try {
      if (list.length === 0) window.localStorage.removeItem(RECENT_KEY);
      else window.localStorage.setItem(RECENT_KEY, JSON.stringify(list));
    } catch {
      // No storage, or no room in it: the list is a convenience.
    }
  };

  function remember(): void {
    // A world that has not come as far as its terrain is not worth coming back to.
    if (!app.manifest('erosion')) return;
    app.link.capture();
    const countries = app.manifest('countries')?.countries?.length ?? 0;
    const reached = [...app.schema.stages].reverse().find((s) => app.manifest(s));
    const note = countries > 0 ? `${countries} ${countries === 1 ? 'country' : 'countries'}` : reached ? `generated through ${reached}` : '';
    const before = read();
    const first = before[0];
    // Asked again of the world that is first already: nothing to write.
    if (first && first.query === location.search && first.note === note) return;
    const after = remembered(before, { seed: String(app.params.seed ?? ''), query: location.search, at: Date.now(), note });
    if (after !== before) write(after);
  }

  function review(): void {
    const before = read();
    const key = recipeKey(location.search);
    const known = before.find((w) => recipeKey(w.query) === key);
    if (!known || known.query === location.search) return;
    write(reviewed(before, location.search, Date.now()));
  }

  const menu = el<HTMLDivElement>('recent-menu');
  const opening = attachMenu(el<HTMLButtonElement>('recent'), menu, () => {
    const list = read();
    const here = recipeKey(location.search);
    menu.replaceChildren(h('p', 'menu-heading', 'Recent worlds · kept in this browser only'));
    if (list.length === 0) {
      menu.append(h('p', 'menu-empty', 'The worlds you generate are listed here, so you can come back to them after closing the tab.'));
      return;
    }
    const now = Date.now();
    for (const world of list) {
      const item = h('button');
      item.type = 'button';
      item.setAttribute('role', 'menuitem');
      const current = recipeKey(world.query) === here;
      if (current) item.setAttribute('aria-current', 'true');
      item.append(h('b', '', world.seed || 'An unnamed world'), h('small', '', [world.note, current ? 'open now' : agoText(world.at, now)].filter(Boolean).join(' · ')));
      item.addEventListener('click', () => {
        opening.close();
        if (current) return;
        // The link is this page's own: a query and nothing else.
        location.assign(location.pathname + world.query);
      });
      menu.append(item);
    }
    const forget = h('button', 'menu-forget');
    forget.type = 'button';
    forget.setAttribute('role', 'menuitem');
    forget.append(h('b', '', 'Forget these'), h('small', '', 'Empties the list. The worlds themselves are their seeds and settings: a link or a saved file still opens them.'));
    forget.addEventListener('click', () => {
      opening.close();
      write([]);
      setStatus('The list of recent worlds is empty again.', 'info', 5);
    });
    menu.append(forget);
  });

  // A page opened without a link starts on the default world: say where the last one is.
  const last = read()[0];
  if (last && location.search === '' && last.query !== '') {
    setStatus(`Last time you were on “${last.seed}”. It is under Recent.`, 'info', 10);
  }

  return { remember, review };
}
