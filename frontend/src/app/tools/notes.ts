import { addNote, noteNear, parseNotes, removeNote, serialiseNotes, updateNote, type Note } from '../../notes';
import { recipeURL } from '../../state';
import { NotesPanel } from '../../ui/notespanel';
import type { App } from '../app';
import { RAD } from '../constants';
import { el } from '../dom';

export interface Noting {
  setNoting(on: boolean): void;
  paintNotes(): void;
  /** The notes in the recipe, read once per text. */
  notesNow(): Note[];
  /** A click with the notes tool out: the note within reach, else the spot itself. Degrees. */
  noteAt(lonDeg: number, latDeg: number): void;
  /** After the settings were replaced from outside: what was picked belongs to the notes that were there. */
  notesReplaced(): void;
}

/** The notes tool: pins with a title and a few lines, stuck on the planet by hand. */
export function createNoting(app: App): Noting {
  const { params, defaults, notes, state, dropPin } = app;
  const { stageEl } = app.scene;
  const button = el<HTMLButtonElement>('notes-toggle');
  // Notes need a server that keeps them: it lists the setting they travel in.
  button.hidden = !app.schema.params.some((s) => s.key === 'notes');

  let read: { text: string; list: Note[] } | null = null;
  function notesNow(): Note[] {
    const text = String(params.notes ?? '');
    if (read?.text !== text) read = { text, list: parseNotes(text) };
    return read.list;
  }

  /** Writes the notes into the recipe and the address. No stage reads them, so nothing is drawn again. */
  function commit(next: Note[]): void {
    params.notes = serialiseNotes(next);
    history.replaceState(null, '', recipeURL(location.pathname, params, defaults));
    notes.target = null;
    dropPin();
    paintNotes();
    app.probe.queueProbe();
  }

  const panel = new NotesPanel(el('notes-tool'), {
    close: () => setNoting(false),
    cancel: () => {
      notes.target = null;
      dropPin();
      paintNotes();
    },
    add: (lon, lat, title, text, icon) => commit(addNote(notesNow(), { lon, lat, title, text, icon })),
    save: (index, title, text, icon) => commit(updateNote(notesNow(), index, { title, text, icon })),
    remove: (index) => commit(removeNote(notesNow(), index)),
    pick: (index) => {
      const note = notesNow()[index];
      if (!note) return;
      notes.target = { type: 'note', index };
      app.places.showPlace(note.lon, note.lat, note.title, 0, false);
      state.pin = [note.lon * RAD, note.lat * RAD];
      paintNotes();
    },
  });

  function paintNotes(): void {
    if (notes.on) panel.show(notesNow(), notes.target);
    else panel.hide();
    app.scene.queueOverlays();
  }

  function setNoting(on: boolean): void {
    if (on === notes.on) return;
    if (on && button.hidden) return;
    if (on) {
      app.tools.setMeasuring(false);
      app.tools.setEditing(false);
      app.tools.setRegioning(false);
      app.tools.setSculpting(false);
      app.places.closeCard();
    }
    if (notes.target) dropPin();
    notes.on = on;
    notes.target = null;
    button.setAttribute('aria-pressed', String(on));
    stageEl.toggleAttribute('data-notes', on);
    paintNotes();
    app.probe.queueProbe();
  }
  button.addEventListener('click', () => setNoting(!notes.on));

  function noteAt(lonDeg: number, latDeg: number): void {
    // The same reach as the other tools: 40 pixels, and never more than a few degrees.
    const hit = noteNear(notesNow(), lonDeg, latDeg, Math.min(6, 40 / app.scene.scaleNow()));
    dropPin();
    if (hit >= 0) {
      const note = notesNow()[hit];
      notes.target = { type: 'note', index: hit };
      state.pin = [note.lon * RAD, note.lat * RAD];
    } else {
      notes.target = { type: 'spot', lon: lonDeg, lat: latDeg };
      state.pin = [lonDeg * RAD, latDeg * RAD];
    }
    paintNotes();
    app.probe.queueProbe();
  }

  function notesReplaced(): void {
    if (notes.target) dropPin();
    notes.target = null;
    paintNotes();
  }

  return { setNoting, paintNotes, notesNow, noteAt, notesReplaced };
}
