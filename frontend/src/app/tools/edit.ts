import { COUNTRY_UNCLAIMED, COUNTRY_WATER, labelShows } from '../../countries';
import { addCapital, addTown, cleanName, describeEdits, moveCapital, parseEdits, rename, serialiseEdits, type Edits } from '../../edits';
import { namedNear, namedThings, thingsByKey, type Named } from '../../renames';
import { recipeURL } from '../../state';
import { sampleCategory, sampleScalar } from '../../textures';
import { Editor } from '../../ui/editor';
import type { App } from '../app';
import { RAD } from '../constants';
import { el } from '../dom';

export interface Editing {
  setEditing(on: boolean): void;
  paintEditor(): void;
  /** The button is there once there are countries to edit, on a server that takes edits. */
  syncEditButton(): void;
  /** Everything on this world that has a name, or null before the countries stage has run. */
  namedNow(): { key: string; list: Named[]; byKey: ReturnType<typeof thingsByKey> } | null;
  pickNothing(): void;
  /** Picks a named thing for renaming. spot, in degrees, is ringed. */
  pickThing(thing: Named, spot: [number, number] | null): void;
  /** After the settings were replaced from outside: what was picked and remembered belongs to the edits that were there. */
  editsReplaced(): void;
  /** Hand edits name the things of one world: under another seed they mean nothing. */
  dropEdits(): void;
  /** A click with the edit tool out: the nearest name or town within reach, else the land under the pointer. Degrees. */
  editAt(lonDeg: number, latDeg: number): void;
}

/** The edit tool: names and capitals changed by hand. */
export function createEditing(app: App): Editing {
  const { params, defaults, view, shown, edit, canEdit, state, manifest, atPresent, toPresent, dropPin } = app;
  const { setStatus } = app.status;
  const { stageEl } = app.scene;

  const editButton = el<HTMLButtonElement>('edit-toggle');
  /** The button is there once there are countries to edit, on a server that takes edits. */
  const syncEditButton = () => {
    editButton.hidden = !canEdit || !(edit.on || manifest('countries')?.countries);
  };

  let nameList: { key: string; list: Named[]; byKey: ReturnType<typeof thingsByKey> } | null = null;
  /** Everything on this world that has a name, or null before the countries stage has run. */
  function namedNow(): typeof nameList {
    const political = manifest('countries');
    if (!political?.countries) return null;
    if (nameList?.key !== political.key) {
      const list = namedThings(political);
      nameList = { key: political.key, list, byKey: thingsByKey(list) };
    }
    return nameList;
  }

  const editor = new Editor(el('editor'), {
    close: () => setEditing(false),
    cancel: () => pickNothing(),
    rename: (key, typed) => {
      const now = parseEdits(params.edits);
      const name = cleanName(typed);
      const generated = namedNow()?.byKey.get(key);
      if (now.names[key] === undefined) {
        // Nothing typed, or the name it has: there is nothing to change.
        if (name === '' || name === generated?.name) return pickNothing();
        if (generated) edit.before[key] = generated.name;
      }
      commitEdits(rename(now, key, name));
    },
    newCapital: (lon, lat) => commitEdits(addCapital(parseEdits(params.edits), lon, lat)),
    newTown: (lon, lat) => commitEdits(addTown(parseEdits(params.edits), lon, lat)),
    moveCapital: (id, lon, lat) => {
      const row = manifest('countries')?.countries?.find((r) => r.id === id);
      if (row) commitEdits(moveCapital(parseEdits(params.edits), row, lon, lat));
    },
    pickCountry: (id) => {
      const thing = namedNow()?.list.find((n) => n.country === id);
      if (thing) pickThing(thing, null);
    },
    apply: (next) => commitEdits(next),
  });

  function paintEditor(): void {
    if (!edit.on) return editor.hide();
    const political = manifest('countries');
    const text = String(params.edits ?? '');
    // While the countries are drawn again there is no table to read names from: the list stays as it was worded.
    if (political?.countries || edit.linesFor !== text) {
      edit.lines = describeEdits(parseEdits(text), {
        things: namedNow()?.byKey,
        capitals: political?.countries,
        before: edit.before,
        placed: political?.cities?.filter((c) => c.placed),
      });
      edit.linesFor = text;
    }
    editor.show({ target: edit.target, lines: edit.lines, busy: !!state.job || state.starting });
  }

  function pickNothing(): void {
    if (edit.target) dropPin();
    edit.target = null;
    paintEditor();
    app.probe.queueProbe();
  }

  /** Picks a named thing for renaming. spot, in degrees, is ringed. */
  function pickThing(thing: Named, spot: [number, number] | null): void {
    edit.target = { type: 'thing', key: thing.key, kind: thing.kind, name: thing.name };
    dropPin();
    if (spot) state.pin = [spot[0] * RAD, spot[1] * RAD];
    paintEditor();
    app.probe.queueProbe();
  }

  function setEditing(on: boolean): void {
    if (on === edit.on) return;
    if (on && !canEdit) return;
    if (on && !manifest('countries')?.countries) {
      setStatus('Names, towns and capitals can be edited once the planet has been generated.', 'info', 8);
      return;
    }
    if (on && !atPresent()) {
      setStatus(toPresent('edit its names and capitals'), 'info', 8);
      return;
    }
    if (on) {
      app.tools.setMeasuring(false);
      app.tools.setRegioning(false);
      app.tools.setSculpting(false);
      app.tools.setNoting(false);
    }
    if (edit.target) dropPin();
    edit.on = on;
    edit.target = null;
    editButton.setAttribute('aria-pressed', String(on));
    stageEl.toggleAttribute('data-edit', on);
    if (on) {
      app.places.closeCard();
      dropPin();
    }
    syncEditButton();
    paintEditor();
    app.scene.queueOverlays();
    app.probe.queueProbe();
  }
  editButton.addEventListener('click', () => setEditing(!edit.on));

  /** Writes the edits into the recipe and the address, and draws the countries again at once. */
  function commitEdits(next: Edits): void {
    if (state.job || state.starting) return;
    const text = serialiseEdits(next);
    if (text === params.edits) return pickNothing();
    params.edits = text;
    for (const key of Object.keys(edit.before)) if (next.names[key] === undefined) delete edit.before[key];
    history.replaceState(null, '', recipeURL(location.pathname, params, defaults));
    app.run.syncChrome();
    const run = app.run.generate();
    pickNothing();
    // If the run could not start, the buttons come back.
    void run.then(() => paintEditor());
  }

  /** After the settings were replaced from outside: what was picked and remembered belongs to the edits that were there. */
  function editsReplaced(): void {
    edit.before = {};
    edit.linesFor = null;
    if (edit.target) dropPin();
    edit.target = null;
    paintEditor();
    app.tools.notesReplaced();
  }

  /** Hand edits name the things of one world: under another seed they mean nothing. */
  function dropEdits(): void {
    const hadNotes = typeof params.notes === 'string' && params.notes !== '';
    if (typeof params.edits === 'string' && params.edits !== '') {
      params.edits = '';
      setStatus(hadNotes ? 'The hand edits and the notes belonged to the old seed and were dropped.' : 'The hand edits belonged to the old seed and were dropped.', 'info', 7);
    } else if (hadNotes) {
      setStatus('The notes belonged to the old seed and were dropped.', 'info', 7);
    }
    // Notes are pinned to places of one world too, and so are the squares of the regional zoom.
    if (hadNotes) params.notes = '';
    if ('regions' in params) params.regions = '';
    if ('region' in params) params.region = '';
    editsReplaced();
    app.tools.notesReplaced();
    app.tools.regionsReplaced();
  }

  /** A click with the edit tool out: the nearest name or town within reach, else the land under the pointer. Degrees. */
  function editAt(lonDeg: number, latDeg: number): void {
    const political = manifest('countries');
    const things = namedNow();
    if (!atPresent()) {
      setStatus(toPresent('edit its names and capitals'), 'info', 5);
      return;
    }
    if (!political?.countries || !things) {
      setStatus('The countries are not drawn yet. Wait for them, or press Generate.', 'info', 5);
      return;
    }
    // The same reach as the measure tool: 40 pixels, and never more than a few degrees.
    const scale = app.scene.scaleNow();
    const hit = namedNear(things.list, lonDeg, latDeg, Math.min(6, 40 / scale), (n) => {
      // Only what is drawn can be clicked: a town always, the rest by its switch and at the scale its name shows from.
      if (n.label === 'capital' || n.label === 'city') return true;
      const on = n.label === 'sight' ? view.sights : n.label === 'deposit' ? view.deposits : view.names;
      return on && labelShows(n.label!, scale, n.extent, n.major);
    });
    if (hit) return pickThing(hit.thing, [hit.lon, hit.lat]);

    const lon = lonDeg * RAD;
    const lat = latDeg * RAD;
    const layer = state.probeData.country;
    const id = layer ? sampleCategory(layer, lon, lat) : -1;
    const dry = layer ? id > COUNTRY_WATER : !!shown.elevation && sampleScalar(shown.elevation, lon, lat) >= shown.sea;
    if (!dry) {
      setStatus('That is water. Click land, a name or a town.', 'info', 5);
      return pickNothing();
    }
    const row = id === COUNTRY_UNCLAIMED ? undefined : political.countries.find((r) => r.id === id);
    edit.target = { type: 'land', lon: lonDeg, lat: latDeg, country: row ? { id: row.id, name: row.name, canRename: !!row.key } : null };
    dropPin();
    state.pin = [lon, lat];
    paintEditor();
    app.probe.queueProbe();
  }

  return { setEditing, paintEditor, syncEditButton, namedNow, pickNothing, pickThing, editsReplaced, dropEdits, editAt };
}
