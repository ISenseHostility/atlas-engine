import { NAME_LIMIT } from '../edits';
import { NOTE_ICONS, NOTE_ICON_WORD, NOTE_LIMIT, NOTE_MARK, NOTE_TEXT_LIMIT, type Note, type NoteIcon } from '../notes';
import { h } from './controls';
import { ICONS } from './icons';
import { formatPosition } from './probe';

const RAD = Math.PI / 180;

/** What was clicked with the Notes tool out: a note, by its place in the list, or a bare spot in degrees. */
export type NoteTarget = { type: 'note'; index: number } | { type: 'spot'; lon: number; lat: number };

export interface NotesActions {
  /** Put the tool away. */
  close(): void;
  /** Let go of what was picked. */
  cancel(): void;
  add(lon: number, lat: number, title: string, text: string, icon: NoteIcon): void;
  save(index: number, title: string, text: string, icon: NoteIcon): void;
  remove(index: number): void;
  /** Pick a note from the list and show where it is. */
  pick(index: number): void;
}

/** The Notes tool's panel: the note being written, and every note on the planet. */
export class NotesPanel {
  private target: NoteTarget | null = null;
  private form: { title: HTMLInputElement; text: HTMLTextAreaElement; icon: NoteIcon } | null = null;

  constructor(private root: HTMLElement, private actions: NotesActions) {
    root.hidden = true;
  }

  show(notes: Note[], target: NoteTarget | null): void {
    // The same thing is still picked: what was typed so far stays.
    const same = !!this.form && !!target && !!this.target && JSON.stringify(target) === JSON.stringify(this.target);
    const typed = same && this.form ? { title: this.form.title.value, text: this.form.text.value, icon: this.form.icon, focus: document.activeElement === this.form.text ? 'text' : document.activeElement === this.form.title ? 'title' : '' } : null;
    this.target = target;
    this.form = null;

    const head = h('header', 'card-head');
    const close = h('button', 'card-close');
    close.type = 'button';
    close.innerHTML = ICONS.close;
    close.setAttribute('aria-label', 'Put the notes away');
    close.title = 'Close';
    close.addEventListener('click', () => this.actions.close());
    head.append(h('h2', '', 'Notes'), close);
    const parts: HTMLElement[] = [head];

    const old = target?.type === 'note' ? notes[target.index] : undefined;
    if (target && (target.type === 'spot' || old)) {
      const at = target.type === 'spot' ? target : old!;
      const full = target.type === 'spot' && notes.length >= NOTE_LIMIT;
      parts.push(h('p', 'card-note', `${old ? 'A note' : 'A new note'} at ${formatPosition(at.lon * RAD, at.lat * RAD)}`));
      if (full) {
        parts.push(h('p', 'card-note', `A planet holds ${NOTE_LIMIT} notes at most. Take one away first.`));
      } else {
        const title = h('input', 'note-title');
        title.type = 'text';
        title.maxLength = NAME_LIMIT;
        title.placeholder = 'Title';
        title.setAttribute('aria-label', 'Title of the note');
        title.value = typed?.title ?? old?.title ?? '';
        const text = h('textarea', 'note-text');
        text.rows = 4;
        text.maxLength = NOTE_TEXT_LIMIT;
        text.placeholder = 'What is here?';
        text.setAttribute('aria-label', 'Text of the note');
        text.value = typed?.text ?? old?.text ?? '';
        const form = { title, text, icon: typed?.icon ?? old?.icon ?? ('pin' as NoteIcon) };
        this.form = form;
        const icons = h('div', 'note-icons');
        icons.setAttribute('role', 'radiogroup');
        icons.setAttribute('aria-label', 'Mark');
        for (const icon of NOTE_ICONS) {
          const b = h('button', '', NOTE_MARK[icon]);
          b.type = 'button';
          b.title = NOTE_ICON_WORD[icon];
          b.setAttribute('role', 'radio');
          b.setAttribute('aria-label', NOTE_ICON_WORD[icon]);
          b.setAttribute('aria-checked', String(icon === form.icon));
          b.addEventListener('click', () => {
            form.icon = icon;
            for (const other of icons.children) other.setAttribute('aria-checked', String(other === b));
          });
          icons.append(b);
        }
        const commit = () => {
          if (target.type === 'spot') this.actions.add(target.lon, target.lat, title.value, text.value, form.icon);
          else this.actions.save(target.index, title.value, text.value, form.icon);
        };
        title.addEventListener('keydown', (e) => {
          if (e.key === 'Enter') commit();
        });
        const row = h('div', 'note-buttons');
        const save = h('button', 'btn primary', old ? 'Save' : 'Add note');
        save.type = 'button';
        save.addEventListener('click', commit);
        row.append(save);
        if (target.type === 'note') {
          const index = target.index;
          const del = h('button', 'btn', 'Take it away');
          del.type = 'button';
          del.addEventListener('click', () => this.actions.remove(index));
          row.append(del);
        }
        const cancel = h('button', 'btn', 'Cancel');
        cancel.type = 'button';
        cancel.addEventListener('click', () => this.actions.cancel());
        row.append(cancel);
        parts.push(title, text, icons, row);
        queueMicrotask(() => {
          if (typed?.focus === 'text') text.focus();
          else if (!typed || typed.focus === 'title') title.focus();
        });
      }
    } else {
      parts.push(h('p', 'card-note', 'Click a spot on the planet to pin a note there, or a note to change it. Notes are kept in the link and the saved file, and printed in the gazetteer.'));
    }

    if (notes.length) {
      const list = h('ul', 'note-list');
      notes.forEach((n, i) => {
        const item = h('li');
        const go = h('button', 'card-link', `${NOTE_MARK[n.icon ?? 'pin']} ${n.title}`);
        go.type = 'button';
        go.title = n.text || `Show ${n.title}`;
        if (target?.type === 'note' && target.index === i) go.setAttribute('aria-current', 'true');
        go.addEventListener('click', () => this.actions.pick(i));
        item.append(go);
        list.append(item);
      });
      parts.push(h('h3', 'eyebrow', `${notes.length} ${notes.length === 1 ? 'note' : 'notes'}`), list);
    }
    this.root.replaceChildren(...parts);
    this.root.hidden = false;
  }

  hide(): void {
    this.target = null;
    this.form = null;
    this.root.hidden = true;
  }
}
