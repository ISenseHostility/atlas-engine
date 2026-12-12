// The Atlas print dialog: how the page looks, which part of the world, the
// paper, the hexes, the title and the file. Its choices stay for the next time.

import {
  atlasEra,
  describeBounds,
  HEXES_MAX,
  HEXES_MIN,
  isThematic,
  MAX_CANVAS_PIXELS,
  MAX_CANVAS_SIDE,
  PAPERS,
  pixelSize,
  type AtlasFormat,
  type HexKeyFormat,
  type AtlasOptions,
  type AtlasStyle,
  type BBox,
  type Orientation,
  type Paper,
} from '../atlas';
import { h } from './controls';

export interface AtlasRequest {
  options: AtlasOptions;
  format: AtlasFormat;
}

export interface AtlasDialog {
  /**
   * Opens the dialog. bounds is the part of the world on screen, or null
   * when it shows all of it. eras are the eras of the world's history
   * before the present, the oldest first, each by how many years ago it
   * was (none for a world without a history), and era the one the timeline
   * stands on, null for the present.
   */
  open(context: { bounds: BBox | null; seed: string; eras?: number[]; era?: number | null }): void;
}

const STYLES: { value: AtlasStyle; label: string; about: string }[] = [
  { value: 'parchment', label: 'Parchment', about: 'Drawn by hand on old paper, in soft colour.' },
  { value: 'ink', label: 'Ink', about: 'The same drawing in black on white. Cheap to print, good to colour in.' },
  { value: 'hex', label: 'Hex grid', about: 'Numbered hexes of terrain for tabletop games.' },
  { value: 'diplomacy', label: 'Diplomacy', about: 'The blocs of allies in colour, and the land they quarrel over.' },
  { value: 'languages', label: 'Languages', about: 'Who speaks what, each dialect a shade of its language.' },
  { value: 'swing', label: 'Daily swing', about: 'How much warmer the afternoon is than the night.' },
];

const FORMATS: { value: string; label: string }[] = [
  { value: 'svg', label: 'SVG: sharp at any size' },
  { value: '150', label: 'PNG at 150 dpi' },
  { value: '300', label: 'PNG at 300 dpi' },
];

export function createAtlasDialog(onDownload: (request: AtlasRequest) => void, onHexKey?: (options: AtlasOptions, format: HexKeyFormat) => void): AtlasDialog {
  const state: AtlasOptions & { format: AtlasFormat; area: 'world' | 'view' } = {
    style: 'parchment',
    paper: 'a3',
    orient: 'auto',
    bbox: null,
    hexes: 40,
    title: '',
    flags: true,
    format: 'svg',
    area: 'world',
  };
  let bounds: BBox | null = null;
  let eras: number[] = [];

  const dialog = h('dialog', 'atlas-dialog');
  dialog.id = 'atlas-dialog';
  dialog.setAttribute('aria-labelledby', 'atlas-heading');
  const form = h('form');
  form.method = 'dialog';
  dialog.append(form);

  const head = h('div', 'atlas-head');
  const heading = h('h2', '', 'Atlas print');
  heading.id = 'atlas-heading';
  const close = h('button', 'btn icon', '✕');
  close.type = 'button';
  close.setAttribute('aria-label', 'Close');
  close.addEventListener('click', () => dialog.close());
  head.append(heading, close);
  form.append(head, h('p', 'about', 'A page of this world to print or hang on the wall, laid out on a sheet of paper with a frame, a title, a scale and a key.'));

  // Look: a card for each, the drawn ones first and the thematic ones under them.
  const looks = h('fieldset', 'atlas-looks');
  looks.append(h('legend', '', 'Look'));
  const styleInputs = STYLES.map((s) => {
    const label = h('label', 'atlas-look');
    label.dataset.look = s.value;
    const input = h('input');
    input.type = 'radio';
    input.name = 'atlas-style';
    input.value = s.value;
    const swatch = h('span', 'atlas-swatch');
    swatch.setAttribute('aria-hidden', 'true');
    label.append(input, swatch, h('b', '', s.label), h('small', '', s.about));
    looks.append(label);
    return input;
  });

  // Area: the whole world, or what is on screen.
  const area = h('fieldset', 'atlas-area');
  area.append(h('legend', '', 'Area'));
  const areaInput = (value: 'world' | 'view', text: string) => {
    const label = h('label', 'atlas-choice');
    const input = h('input');
    input.type = 'radio';
    input.name = 'atlas-area';
    input.value = value;
    const words = h('span');
    words.append(h('b', '', text));
    label.append(input, words);
    area.append(label);
    return { input, words };
  };
  const worldArea = areaInput('world', 'The whole world');
  const viewArea = areaInput('view', 'What is on screen now');
  const viewNote = h('small');
  viewArea.words.append(viewNote);

  // When: today, an era of the history, or every era in one ZIP. Filled when the dialog opens.
  const whenLabel = h('label', 'atlas-field');
  const whenSel = h('select');
  const whenNote = h('small', 'hint');
  whenLabel.append(h('span', '', 'When'), whenSel, whenNote);

  // Paper and orientation side by side.
  const select = (labelText: string, options: { value: string; label: string }[]) => {
    const label = h('label', 'atlas-field');
    const sel = h('select');
    for (const o of options) {
      const opt = h('option', '', o.label);
      opt.value = o.value;
      sel.append(opt);
    }
    label.append(h('span', '', labelText), sel);
    return { label, sel };
  };
  const paper = select(
    'Paper',
    (Object.keys(PAPERS) as Paper[]).map((p) => ({ value: p, label: `${PAPERS[p].label} · ${Math.round(PAPERS[p].mm[0])} × ${Math.round(PAPERS[p].mm[1])} mm` })),
  );
  const orient = select('Turned', [
    { value: 'auto', label: 'Whichever fits the map' },
    { value: 'landscape', label: 'Landscape' },
    { value: 'portrait', label: 'Portrait' },
  ]);
  const row = h('div', 'atlas-row');
  row.append(paper.label, orient.label);

  // Hexes across, for the hex grid only.
  const hexLabel = h('label', 'atlas-field');
  const hexInput = h('input');
  hexInput.type = 'number';
  hexInput.min = String(HEXES_MIN);
  hexInput.max = String(HEXES_MAX);
  hexInput.step = '1';
  hexLabel.append(h('span', '', 'Hexes across'), hexInput, h('small', 'hint', 'More hexes make each one smaller. The page says how many km a hex is.'));

  // The key to the hexes: a table to go with the page, for the hex grid only.
  const keyRow = h('div', 'atlas-key');
  const keyButtons = h('div', 'atlas-key-buttons');
  for (const [format, text, about] of [
    ['csv', 'CSV', 'Save the hex key as a table for a spreadsheet'],
    ['json', 'JSON', 'Save the hex key as JSON for a tool'],
    ['md', 'Encounter tables', 'Save a booklet of encounters and rumours for every hex, in Markdown'],
  ] as [HexKeyFormat, string, string][]) {
    const b = h('button', 'btn', text);
    b.type = 'button';
    b.title = about;
    b.setAttribute('aria-label', about);
    b.addEventListener('click', () => {
      sync();
      onHexKey?.({ ...state, bbox: state.area === 'view' ? bounds : null }, format);
    });
    keyButtons.append(b);
  }
  keyRow.append(
    h('span', '', 'Hex key'),
    keyButtons,
    h('small', 'hint', 'A row for every numbered hex of this page: its terrain, country, river, road, town and sights. The tables give each hex a d6 of encounters and its rumours, made from its hazards, ruins, quarrels and trade.'),
  );

  const titleLabel = h('label', 'atlas-field');
  const titleInput = h('input');
  titleInput.type = 'text';
  titleInput.maxLength = 60;
  titleInput.autocomplete = 'off';
  titleLabel.append(h('span', '', 'Title'), titleInput);

  const flagsLabel = h('label', 'atlas-check');
  const flagsInput = h('input');
  flagsInput.type = 'checkbox';
  flagsLabel.append(flagsInput, h('span', '', 'Flags over the country names'));
  const scriptLabel = h('label', 'atlas-check');
  const scriptInput = h('input');
  scriptInput.type = 'checkbox';
  scriptLabel.append(scriptInput, h('span', '', 'Countries and towns in their own scripts'));
  scriptLabel.title = 'Letters the names of countries and towns in the writing of their peoples, and writes each country’s name on its flag. The seas, ranges and rivers keep the page’s letters.';

  const format = select('File', FORMATS);
  const sizeNote = h('p', 'hint atlas-size');
  sizeNote.setAttribute('aria-live', 'polite');

  const foot = h('div', 'atlas-foot');
  const cancel = h('button', 'btn', 'Cancel');
  cancel.type = 'button';
  cancel.addEventListener('click', () => dialog.close());
  const go = h('button', 'btn primary', 'Download');
  go.type = 'submit';
  foot.append(cancel, go);
  form.append(looks, area, whenLabel, row, hexLabel, keyRow, titleLabel, flagsLabel, scriptLabel, format.label, sizeNote, foot);
  document.body.append(dialog);

  /** Reads the form into the state and shows what the choices mean. */
  const sync = () => {
    state.style = (styleInputs.find((i) => i.checked)?.value as AtlasStyle) ?? 'parchment';
    state.area = viewArea.input.checked && bounds ? 'view' : 'world';
    state.paper = paper.sel.value as Paper;
    state.orient = orient.sel.value as Orientation;
    const n = Math.round(Number(hexInput.value));
    if (Number.isFinite(n) && n >= HEXES_MIN && n <= HEXES_MAX) state.hexes = n;
    state.title = titleInput.value;
    state.flags = flagsInput.checked;
    state.script = scriptInput.checked;
    state.format = format.sel.value === 'svg' ? 'svg' : (Number(format.sel.value) as 150 | 300);
    // The past is drawn in the three looks of the terrain; the thematic ones are of today.
    whenLabel.hidden = eras.length === 0;
    whenSel.disabled = isThematic(state.style);
    state.era = whenSel.value === 'all' ? 'all' : whenSel.value === '' ? null : Number(whenSel.value);
    const era = atlasEra(state);
    whenNote.textContent = whenSel.disabled
      ? 'This look is of today only.'
      : era === null
        ? ''
        : 'The states, their seats and the towns of then, on the ground of today. The roads of the past are not known, and the hex key is of today.';
    // Every era comes as a ZIP of SVG pages.
    format.sel.disabled = era === 'all';
    if (era === 'all') state.format = 'svg';
    hexLabel.hidden = state.style !== 'hex';
    keyRow.hidden = state.style !== 'hex' || !onHexKey;
    const mm = PAPERS[state.paper].mm;
    if (era === 'all') {
      sizeNote.textContent = `A ZIP with an SVG page for each of the ${eras.length} eras, the oldest first, and one for today. Drawing them takes a little while.`;
      go.disabled = false;
    } else if (state.format === 'svg') {
      sizeNote.textContent =
        `${PAPERS[state.paper].label} is ${mm[0]} × ${mm[1]} mm. An SVG keeps every line sharp whatever it is printed at.` +
        (isThematic(state.style) && state.style !== 'swing' ? ' This look is drawn from the chronicle, which is worked out first if the world stopped short of it.' : '');
      go.disabled = false;
    } else {
      const [w, hgt] = pixelSize(mm, state.format);
      const tooBig = w * hgt > MAX_CANVAS_PIXELS || w > MAX_CANVAS_SIDE;
      sizeNote.textContent = tooBig
        ? `${w.toLocaleString()} × ${hgt.toLocaleString()} pixels is more than a browser can draw. Pick 150 dpi or SVG.`
        : `${w.toLocaleString()} × ${hgt.toLocaleString()} pixels. Your browser draws it, which can take a while on a large sheet.`;
      go.disabled = tooBig;
    }
  };
  form.addEventListener('input', sync);
  form.addEventListener('change', sync);
  form.addEventListener('submit', (e) => {
    e.preventDefault();
    sync();
    if (go.disabled) return;
    dialog.close();
    onDownload({ options: { ...state, bbox: state.area === 'view' ? bounds : null }, format: state.format });
  });

  return {
    open({ bounds: seen, seed, eras: past = [], era = null }) {
      bounds = seen;
      eras = past;
      // Today first, then the eras from the latest back to the oldest, then all of them at once.
      const option = (value: string, text: string) => {
        const o = h('option', '', text);
        o.value = value;
        return o;
      };
      whenSel.replaceChildren(
        option('', 'Today'),
        ...eras.map((years, e) => option(String(e), years > 0 ? `${years.toLocaleString('en-US')} years ago` : 'Just before the present')).reverse(),
        ...(eras.length ? [option('all', 'Every era, and today: a ZIP of pages')] : []),
      );
      whenSel.value = era !== null && era >= 0 && era < eras.length ? String(era) : '';
      viewArea.input.disabled = !bounds;
      viewNote.textContent = bounds ? describeBounds(bounds) : 'The view shows the whole world.';
      // Zoomed in, the view is what is wanted; the whole world otherwise.
      const view = !!bounds;
      viewArea.input.checked = view;
      worldArea.input.checked = !view;
      for (const i of styleInputs) i.checked = i.value === state.style;
      paper.sel.value = state.paper;
      orient.sel.value = state.orient;
      hexInput.value = String(state.hexes);
      titleInput.value = state.title;
      titleInput.placeholder = seed;
      flagsInput.checked = state.flags !== false;
      scriptInput.checked = state.script === true;
      format.sel.value = String(state.format);
      sync();
      dialog.showModal();
      go.focus();
    },
  };
}
