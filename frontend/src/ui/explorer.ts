// The seed explorer: many seeds looked over side by side, as small pictures
// with their sums, filtered by what kind of world they make.

import { api, type Explored, type Params } from '../api/client';
import { describeStats, matches, NO_FILTERS, type ExploreFilters } from '../explorer';
import { h, select } from './controls';

export interface SeedExplorer {
  /** Opens it for a recipe: its seeds are looked at with these settings. */
  open(params: Params): void;
}

/** Seeds looked at per press of the button, and the most it looks through to find that many that match. */
const BATCH = 8;
const MAX_TRIES = 48;

const FILTERS: { key: keyof ExploreFilters; label: string; options: [string, string][] }[] = [
  { key: 'continents', label: 'Continents', options: [['any', 'Any'], ['one', 'One'], ['few', '2–3'], ['many', '4 or more']] },
  { key: 'islands', label: 'Islands', options: [['any', 'Any'], ['few', 'Few'], ['many', 'Many']] },
  { key: 'seas', label: 'Inland seas', options: [['any', 'Any'], ['some', 'At least one'], ['none', 'None']] },
  { key: 'mountains', label: 'Mountains', options: [['any', 'Any'], ['gentle', 'Gentle'], ['rugged', 'Rugged']] },
];

export function createSeedExplorer(randomSeed: () => string, pick: (seed: string) => void): SeedExplorer {
  const filters: ExploreFilters = { ...NO_FILTERS };
  let results: Explored[] = [];
  let settings = ''; // the recipe the results belong to, less its seed
  let params: Params | null = null;
  let busy: AbortController | null = null;
  let error = '';

  const dialog = h('dialog', 'atlas-dialog explorer-dialog');
  dialog.id = 'explorer-dialog';
  dialog.setAttribute('aria-labelledby', 'explorer-heading');
  const head = h('div', 'atlas-head');
  const heading = h('h2', '', 'Seed explorer');
  heading.id = 'explorer-heading';
  const close = h('button', 'btn icon', '✕');
  close.type = 'button';
  close.setAttribute('aria-label', 'Close');
  close.addEventListener('click', () => dialog.close());
  head.append(heading, close);
  const about = h(
    'p',
    'about',
    'Random seeds worked out quickly with your other settings: the same continents Generate makes, with rougher coasts. Pick one to generate it. A sketch drawn with the Sculpt tool is set aside here, and dropped when you pick.',
  );

  const filterRow = h('div', 'explorer-filters');
  for (const f of FILTERS) {
    const label = h('label', 'explorer-filter');
    const control = select(
      f.label,
      f.options,
      () => filters[f.key],
      (value) => {
        (filters as unknown as Record<string, string>)[f.key] = value;
        paint();
      },
    );
    label.append(h('span', '', f.label), control.element);
    filterRow.append(label);
  }

  const grid = h('div', 'explorer-grid');
  const status = h('p', 'explorer-status');
  status.setAttribute('aria-live', 'polite');
  const more = h('button', 'btn primary', 'Look at more seeds');
  more.type = 'button';
  more.addEventListener('click', () => (busy ? stop() : void look()));
  const foot = h('div', 'explorer-foot');
  foot.append(status, more);
  dialog.append(head, about, filterRow, grid, foot);
  dialog.addEventListener('close', () => stop());
  document.body.append(dialog);

  function stop(): void {
    busy?.abort();
    busy = null;
    paint();
  }

  const shown = () => results.filter((r) => matches(r.stats, filters));

  function paint(): void {
    const list = shown();
    grid.replaceChildren(
      ...list.map((r) => {
        const card = h('article', 'explorer-card');
        const img = h('img');
        img.src = r.thumb;
        img.alt = `The world of seed ${r.seed}`;
        img.width = 320;
        img.height = 160;
        const use = h('button', 'btn', 'Generate this one');
        use.type = 'button';
        use.addEventListener('click', () => {
          dialog.close();
          pick(r.seed);
        });
        const lines = describeStats(r.stats);
        card.append(img, h('b', '', r.seed), ...lines.map((l) => h('small', '', l)), use);
        return card;
      }),
    );
    const looked = results.length;
    status.textContent = error
      ? error
      : `${looked ? `Looked at ${looked} ${looked === 1 ? 'seed' : 'seeds'}; ${list.length} ${list.length === 1 ? 'matches' : 'match'} the filters.` : ''}${busy ? ' Looking…' : ''}`;
    more.textContent = busy ? 'Stop' : 'Look at more seeds';
  }

  async function look(): Promise<void> {
    if (!params || busy) return;
    const abort = new AbortController();
    busy = abort;
    error = '';
    paint();
    let found = 0;
    try {
      for (let tries = 0; tries < MAX_TRIES && found < BATCH; tries++) {
        const r = await api.explore({ ...params, seed: randomSeed() }, abort.signal);
        if (busy !== abort) return;
        results.push(r);
        if (matches(r.stats, filters)) found++;
        paint();
      }
    } catch (err) {
      if (!abort.signal.aborted) error = `Could not look at a seed: ${err instanceof Error ? err.message : String(err)}`;
    } finally {
      if (busy === abort) busy = null;
      paint();
    }
  }

  return {
    open(next: Params) {
      const { seed: _seed, sketch: _sketch, brushes: _brushes, edits: _edits, ...rest } = next as Record<string, unknown>;
      const key = JSON.stringify(rest);
      if (key !== settings) {
        // Other settings make other worlds: what was looked at no longer holds.
        results = [];
        settings = key;
      }
      params = next;
      paint();
      dialog.showModal();
      if (!results.length) void look();
    },
  };
}
