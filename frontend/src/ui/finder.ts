import type { Found } from '../search';
import { h } from './controls';
import { ICONS } from './icons';

export interface FinderActions {
  /** The best matches for what was typed; null while the planet has no names yet. */
  search(typed: string): Found[] | null;
  go(found: Found): void;
}

/** The box that finds a place by name: type, pick with the arrow keys or the pointer, and the view flies there. */
export class Finder {
  private input = h('input');
  private list = h('ul');
  private note = h('p', 'finder-note');
  private results: Found[] = [];
  private active = 0;
  /** What had the focus before the box opened, to hand it back. */
  private opener: HTMLElement | null = null;

  constructor(private root: HTMLElement, private actions: FinderActions) {
    const box = h('div', 'finder-box');
    const glass = h('span');
    glass.innerHTML = ICONS.search;
    this.input.type = 'text';
    this.input.placeholder = 'Find a country, town, river, ruler…';
    this.input.autocomplete = 'off';
    this.input.spellcheck = false;
    this.input.setAttribute('autocapitalize', 'off');
    this.input.setAttribute('enterkeyhint', 'go');
    this.input.setAttribute('role', 'combobox');
    this.input.setAttribute('aria-label', 'Find a place by name');
    this.input.setAttribute('aria-autocomplete', 'list');
    this.input.setAttribute('aria-controls', 'finder-list');
    this.input.setAttribute('aria-expanded', 'false');
    const close = h('button', 'finder-close');
    close.type = 'button';
    close.innerHTML = ICONS.close;
    close.setAttribute('aria-label', 'Close the search');
    close.title = 'Close';
    close.addEventListener('click', () => this.close());
    box.append(glass, this.input, close);
    this.list.id = 'finder-list';
    this.list.setAttribute('role', 'listbox');
    this.list.setAttribute('aria-label', 'Places found');
    this.note.setAttribute('role', 'status');
    root.replaceChildren(box, this.list, this.note);
    root.hidden = true;

    this.input.addEventListener('input', () => this.refresh());
    this.input.addEventListener('keydown', (e) => {
      if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
        e.preventDefault();
        if (this.results.length) this.mark((this.active + (e.key === 'ArrowDown' ? 1 : -1) + this.results.length) % this.results.length);
      } else if (e.key === 'Enter') {
        e.preventDefault();
        const found = this.results[this.active];
        if (found) this.pick(found);
      } else if (e.key === 'Escape') {
        e.preventDefault();
        e.stopPropagation();
        this.close();
      }
    });
    // A press anywhere else puts the box away.
    document.addEventListener('pointerdown', (e) => {
      if (!root.hidden && !root.contains(e.target as Node) && !(e.target as HTMLElement).closest('#find')) this.close(false);
    });
  }

  get isOpen(): boolean {
    return !this.root.hidden;
  }

  open(): void {
    if (this.isOpen) {
      this.input.select();
      return;
    }
    this.opener = document.activeElement as HTMLElement | null;
    this.root.hidden = false;
    this.refresh();
    this.input.focus();
    this.input.select();
  }

  /** refocus: hand the focus back to where it was, unless the pointer already went elsewhere. */
  close(refocus = true): void {
    if (!this.isOpen) return;
    this.root.hidden = true;
    this.input.setAttribute('aria-expanded', 'false');
    if (refocus) this.opener?.focus();
    this.opener = null;
  }

  private pick(found: Found): void {
    this.close(false);
    this.input.blur();
    this.actions.go(found);
  }

  private mark(index: number): void {
    this.active = index;
    [...this.list.children].forEach((item, k) => {
      item.setAttribute('aria-selected', String(k === index));
      if (k === index) {
        this.input.setAttribute('aria-activedescendant', item.id);
        item.scrollIntoView({ block: 'nearest' });
      }
    });
  }

  private refresh(): void {
    const typed = this.input.value;
    const found = this.actions.search(typed);
    this.results = found ?? [];
    this.active = 0;
    this.list.replaceChildren(
      ...this.results.map((f, k) => {
        const item = h('li');
        item.id = `finder-option-${k}`;
        item.setAttribute('role', 'option');
        item.append(h('b', '', f.name), h('small', '', f.detail));
        // pointerdown, not click: the choice is made before the input loses the focus.
        item.addEventListener('pointerdown', (e) => {
          e.preventDefault();
          this.pick(f);
        });
        item.addEventListener('pointermove', () => {
          if (this.active !== k) this.mark(k);
        });
        return item;
      }),
    );
    this.list.hidden = this.results.length === 0;
    this.input.setAttribute('aria-expanded', String(this.results.length > 0));
    this.input.removeAttribute('aria-activedescendant');
    if (this.results.length) this.mark(0);
    if (found === null) this.note.textContent = 'Names appear once the planet has been generated. Press Generate first.';
    else if (!typed.trim()) this.note.textContent = 'Type a name: the view flies to it. Enter takes the first match.';
    else if (!this.results.length) this.note.textContent = `Nothing on this planet is called “${typed.trim()}”.`;
    else this.note.textContent = '';
    this.note.hidden = this.note.textContent === '';
  }
}
