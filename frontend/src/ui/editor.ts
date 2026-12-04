import { NAME_LIMIT, type EditLine, type Edits } from '../edits';
import { h } from './controls';
import { ICONS } from './icons';
import { formatPosition } from './probe';

const RAD = Math.PI / 180;

/** What was clicked with the Edit tool out. Positions in degrees. */
export type EditTarget =
  | {
      type: 'thing';
      /** What the server knows it by; without one it cannot be renamed. */
      key?: string;
      /** "Country", "Capital of Monora", "River". */
      kind: string;
      name: string;
    }
  | {
      type: 'land';
      lon: number;
      lat: number;
      /** The country the spot lies in, or null for land no country holds. */
      country: { id: number; name: string; canRename: boolean } | null;
    };

export interface EditorActions {
  /** Put the tool away. */
  close(): void;
  /** Give the thing with this key the name typed; an empty name takes the hand-given one away. */
  rename(key: string, typed: string): void;
  /** Let go of what was picked. */
  cancel(): void;
  newCapital(lon: number, lat: number): void;
  newTown(lon: number, lat: number): void;
  moveCapital(country: number, lon: number, lat: number): void;
  /** Pick a country itself, to rename it. */
  pickCountry(country: number): void;
  /** Replace the edits: what an undo or "Clear all" leaves. */
  apply(edits: Edits): void;
}

export interface EditorState {
  target: EditTarget | null;
  /** Every edit in the recipe, in words. */
  lines: EditLine[];
  /** True while the planet is being generated: nothing can be changed until it is done. */
  busy: boolean;
}

/** The Edit tool's panel: what was picked and what can be done with it, and the list of edits made so far. */
export class Editor {
  private target: EditTarget | null = null;
  private input: HTMLInputElement | null = null;

  constructor(private root: HTMLElement, private actions: EditorActions) {
    root.hidden = true;
  }

  show(state: EditorState): void {
    const { target, lines, busy } = state;
    // The same thing is still picked: what was typed so far stays.
    const typed = this.input && target === this.target ? { value: this.input.value, focused: document.activeElement === this.input } : null;
    this.target = target;
    this.input = null;

    const head = h('header', 'card-head');
    const close = h('button', 'card-close');
    close.type = 'button';
    close.innerHTML = ICONS.close;
    close.setAttribute('aria-label', 'Put the edit tool away');
    close.title = 'Close';
    close.addEventListener('click', () => this.actions.close());
    head.append(h('h2', '', 'Edit'), close);
    const parts: HTMLElement[] = [head, h('p', 'card-note', 'Click a name or a town to rename it. Click land to put a town or a capital there.')];

    const button = (text: string, run: () => void, className = 'btn') => {
      const b = h('button', className, text);
      b.type = 'button';
      b.disabled = busy;
      b.addEventListener('click', run);
      return b;
    };

    if (target?.type === 'thing') {
      const box = h('div', 'edit-pick');
      box.append(h('p', 'eyebrow', target.kind));
      const key = target.key;
      if (!key) {
        box.append(h('p', 'edit-name', target.name), h('p', 'card-note', 'This server cannot rename it.'));
      } else {
        const input = h('input');
        input.type = 'text';
        input.value = typed ? typed.value : target.name;
        input.maxLength = NAME_LIMIT;
        input.autocomplete = 'off';
        input.spellcheck = false;
        input.setAttribute('enterkeyhint', 'done');
        input.setAttribute('aria-label', `New name for ${target.name}`);
        const submit = () => {
          if (!busy) this.actions.rename(key, input.value);
        };
        input.addEventListener('keydown', (e) => {
          if (e.key === 'Enter') {
            e.preventDefault();
            submit();
          } else if (e.key === 'Escape') {
            e.preventDefault();
            e.stopPropagation();
            this.actions.cancel();
          }
        });
        const row = h('div', 'edit-row');
        const cancel = button('Cancel', () => this.actions.cancel());
        // Cancel always works: it changes nothing on the planet.
        cancel.disabled = false;
        row.append(button('Rename', submit, 'btn primary'), cancel);
        box.append(input, row, h('p', 'card-note', 'Leave it empty to go back to the generated name.'));
        this.input = input;
      }
      parts.push(box);
    } else if (target?.type === 'land') {
      const box = h('div', 'edit-pick');
      const country = target.country;
      box.append(h('p', 'eyebrow', country ? `Land in ${country.name}` : 'Land in no country'), h('p', 'edit-name', formatPosition(target.lon * RAD, target.lat * RAD)));
      box.append(button('Add a town here', () => this.actions.newTown(target.lon, target.lat)));
      box.append(button('New capital here', () => this.actions.newCapital(target.lon, target.lat)));
      if (country) {
        box.append(button(`Move the capital of ${country.name} here`, () => this.actions.moveCapital(country.id, target.lon, target.lat)));
        if (country.canRename) box.append(button(`Rename ${country.name}`, () => this.actions.pickCountry(country.id)));
      }
      parts.push(box);
    }

    if (busy) parts.push(h('p', 'card-note', 'Generating. Edits can be made again once it is done.'));

    if (lines.length) {
      const list = h('ul', 'edit-list');
      for (const line of lines) {
        const item = h('li');
        const undo = h('button', 'card-close');
        undo.type = 'button';
        undo.innerHTML = ICONS.close;
        undo.setAttribute('aria-label', line.undo);
        undo.title = line.undo;
        undo.disabled = busy;
        undo.addEventListener('click', () => this.actions.apply(line.without));
        item.append(h('span', '', line.text), undo);
        list.append(item);
      }
      parts.push(h('h3', 'eyebrow', lines.length === 1 ? '1 edit' : `${lines.length} edits`), list);
      parts.push(button('Clear all', () => this.actions.apply({ names: {}, capitals: [], towns: [] })));
    }

    this.root.replaceChildren(...parts);
    this.root.hidden = false;
    if (this.input && (!typed || typed.focused)) {
      this.input.focus({ preventScroll: true });
      if (!typed) this.input.select();
    }
  }

  hide(): void {
    this.target = null;
    this.input = null;
    this.root.hidden = true;
  }
}
