// The Codex: the lore of the world in a dialog, a chapter to a subject.
// The server writes the chapters; this dialog lists them, finds entries in
// them and shows where on the planet an entry lies.

import type { LoreChapter, LoreEntry, LoreIndex } from '../api/client';
import { countText, entryCountries, filterEntries } from '../lore';
import { h } from './controls';

/** What the dialog is opened with. */
export interface CodexAsk {
  /** The chapters there are, and each one once the server has sent it. */
  index: LoreIndex;
  chapter(key: string): Promise<LoreChapter>;
  /** The name of a country by its id. */
  countryName(id: number): string;
  /** The chapter and the country to begin with. */
  start?: string;
  country?: number;
  /** Turns the planet to a place and closes the dialog. */
  show(e: LoreEntry): void;
  /** Opens the card of a country. */
  openCountry(id: number): void;
}

export interface CodexDialog {
  open(ask: CodexAsk): void;
  close(): void;
}

/** How many entries are drawn at once; the rest wait for "Show more". */
const PAGE = 40;

export function createCodexDialog(parent: HTMLElement): CodexDialog {
  const dialog = h('dialog', 'codex-dialog');
  dialog.setAttribute('aria-labelledby', 'codex-heading');
  const head = h('div', 'atlas-head');
  const heading = h('h2', '', 'Codex');
  heading.id = 'codex-heading';
  const close = h('button', 'btn icon', '✕');
  close.type = 'button';
  close.setAttribute('aria-label', 'Close');
  close.addEventListener('click', () => dialog.close());
  head.append(heading, close);

  const tabs = h('div', 'codex-tabs');
  tabs.setAttribute('role', 'tablist');
  tabs.setAttribute('aria-label', 'Chapters');
  const intro = h('p', 'codex-intro');
  const find = h('input');
  find.type = 'search';
  find.placeholder = 'Find in this chapter';
  find.setAttribute('aria-label', 'Find in this chapter');
  find.autocomplete = 'off';
  find.spellcheck = false;
  const countrySel = h('select');
  countrySel.setAttribute('aria-label', 'Country');
  const count = h('small', 'codex-count');
  const bar = h('div', 'codex-bar');
  bar.append(find, countrySel, count);
  const list = h('div', 'codex-list');
  list.setAttribute('role', 'tabpanel');
  list.tabIndex = 0;
  dialog.append(head, tabs, intro, bar, list);
  parent.append(dialog);

  let ask: CodexAsk | null = null;
  let key = '';
  let chapter: LoreChapter | null = null;
  let shown = PAGE;

  const entryNode = (e: LoreEntry): HTMLElement => {
    const item = h('article', 'codex-entry');
    const title = h('h3', '', e.title);
    item.append(title);
    if (e.sub) item.append(h('p', 'codex-sub', e.sub));
    if (e.facts?.length) {
      const facts = h('dl', 'codex-facts');
      for (const [name, value] of e.facts) facts.append(h('dt', '', name), h('dd', '', value));
      item.append(facts);
    }
    for (const line of e.lines ?? []) item.append(h('p', '', line));
    const links = h('div', 'codex-links');
    if (e.lon !== undefined && e.lat !== undefined) {
      const go = h('button', 'btn', 'Show on the planet');
      go.type = 'button';
      go.addEventListener('click', () => {
        ask?.show(e);
        dialog.close();
      });
      links.append(go);
    }
    if (e.country) {
      const name = ask?.countryName(e.country) ?? '';
      if (name) {
        const card = h('button', 'btn', name);
        card.type = 'button';
        card.title = `Open the card of ${name}`;
        card.addEventListener('click', () => {
          ask?.openCountry(e.country ?? 0);
          dialog.close();
        });
        links.append(card);
      }
    }
    if (links.childElementCount) item.append(links);
    return item;
  };

  const paint = () => {
    if (!chapter) return;
    const found = filterEntries(chapter.entries, find.value, Number(countrySel.value) || 0);
    count.textContent = countText(found.length, chapter.entries.length);
    const nodes: HTMLElement[] = found.slice(0, shown).map(entryNode);
    if (!found.length) nodes.push(h('p', 'hint', 'Nothing in this chapter says that.'));
    if (found.length > shown) {
      const more = h('button', 'btn', `Show ${Math.min(PAGE, found.length - shown)} more`);
      more.type = 'button';
      more.addEventListener('click', () => {
        shown += PAGE;
        paint();
      });
      nodes.push(more);
    }
    list.replaceChildren(...nodes);
  };

  const pick = (next: string, country = 0) => {
    if (!ask) return;
    const mine = ask;
    key = next;
    chapter = null;
    shown = PAGE;
    find.value = '';
    for (const tab of tabs.children) {
      const on = (tab as HTMLElement).dataset.key === key;
      tab.setAttribute('aria-selected', String(on));
      (tab as HTMLButtonElement).tabIndex = on ? 0 : -1;
    }
    const listed = mine.index.chapters.find((c) => c.key === key);
    intro.textContent = listed?.intro ?? '';
    count.textContent = '';
    list.replaceChildren(h('p', 'hint', 'Reading…'));
    countrySel.replaceChildren();
    countrySel.hidden = true;
    mine.chapter(key).then(
      (got) => {
        if (ask !== mine || key !== next) return;
        chapter = got;
        const ids = entryCountries(got.entries);
        const all = h('option', '', 'Every country');
        all.value = '0';
        countrySel.replaceChildren(
          all,
          ...ids.map((id) => {
            const o = h('option', '', mine.countryName(id) || `Country ${id}`);
            o.value = String(id);
            return o;
          }),
        );
        countrySel.hidden = ids.length < 2;
        countrySel.value = ids.includes(country) ? String(country) : '0';
        paint();
        list.scrollTop = 0;
      },
      () => {
        if (ask === mine && key === next) list.replaceChildren(h('p', 'hint', 'This chapter could not be read. Generate the world again, then open the Codex.'));
      },
    );
  };

  find.addEventListener('input', () => {
    shown = PAGE;
    paint();
  });
  countrySel.addEventListener('change', () => {
    shown = PAGE;
    paint();
  });
  tabs.addEventListener('keydown', (e) => {
    if (e.key !== 'ArrowRight' && e.key !== 'ArrowLeft') return;
    const all = [...tabs.children] as HTMLButtonElement[];
    const at = all.findIndex((t) => t.dataset.key === key);
    const next = all[(at + (e.key === 'ArrowRight' ? 1 : all.length - 1)) % all.length];
    if (!next) return;
    e.preventDefault();
    pick(next.dataset.key ?? '');
    next.focus();
  });
  dialog.addEventListener('keydown', (e) => {
    if (e.key !== 'Escape') return;
    e.preventDefault();
    e.stopPropagation();
    dialog.close();
  });
  dialog.addEventListener('click', (e) => {
    if (e.target === dialog) dialog.close();
  });

  return {
    open(next) {
      ask = next;
      tabs.replaceChildren(
        ...next.index.chapters.map((c) => {
          const tab = h('button', 'codex-tab', c.title);
          tab.type = 'button';
          tab.dataset.key = c.key;
          tab.setAttribute('role', 'tab');
          tab.title = `${c.title}: ${countText(c.entries, c.entries)}`;
          tab.addEventListener('click', () => pick(c.key));
          return tab;
        }),
      );
      const first = next.index.chapters.find((c) => c.key === next.start) ?? next.index.chapters[0];
      if (!first) return;
      pick(first.key, next.country ?? 0);
      if (!dialog.open) dialog.showModal();
    },
    close() {
      if (dialog.open) dialog.close();
    },
  };
}
