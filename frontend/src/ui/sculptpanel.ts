import type { Tool } from '../sculpt';
import { h } from './controls';
import { ICONS } from './icons';

export interface SculptPanelActions {
  close(): void;
  tool(tool: Tool): void;
  size(degrees: number): void;
  strength(metres: number): void;
  /** Start the sketch from the land of the world on screen. */
  copyWorld(): void;
  clearSketch(): void;
  undoStroke(): void;
  clearStrokes(): void;
}

export interface SculptPanelState {
  tool: Tool;
  size: number;
  strength: number;
  /** Share of the globe the sketch makes land, 0…1; null without a sketch. */
  landFrac: number | null;
  strokes: number;
  /** A world is on screen whose land can be copied. */
  canCopy: boolean;
  /** The recipe on screen differs from the world: Generate draws it. */
  pending: boolean;
}

const TOOLS: { value: Tool; text: string; title: string }[] = [
  { value: 'land', text: 'Land', title: 'Paint land onto the sketch' },
  { value: 'sea', text: 'Sea', title: 'Paint sea onto the sketch' },
  { value: 'raise', text: 'Raise', title: 'Raise the ground along a stroke' },
  { value: 'lower', text: 'Lower', title: 'Lower the ground along a stroke' },
  { value: 'mountains', text: 'Peaks', title: 'Pile up a mountain range along a stroke' },
];

/** The Sculpt tool's panel: the brush, its size and strength, and what has been drawn. */
export class SculptPanel {
  constructor(
    private root: HTMLElement,
    private actions: SculptPanelActions,
  ) {
    root.hidden = true;
  }

  show(s: SculptPanelState): void {
    const head = h('header', 'card-head');
    const close = h('button', 'card-close');
    close.type = 'button';
    close.innerHTML = ICONS.close;
    close.setAttribute('aria-label', 'Put the sculpt tool away');
    close.title = 'Close';
    close.addEventListener('click', () => this.actions.close());
    head.append(h('h2', '', 'Sculpt'), close);

    const note = h(
      'p',
      'card-note',
      'Drag on the planet to draw. Land and Sea sketch where the continents go; the sea level then follows the sketch. Raise, Lower and Peaks shape the ground along the stroke. Press Generate to grow the world from it.',
    );

    const tools = h('div', 'seg region-choice sculpt-tools');
    tools.setAttribute('role', 'radiogroup');
    tools.setAttribute('aria-label', 'Brush');
    for (const t of TOOLS) {
      const b = h('button', '', t.text);
      b.type = 'button';
      b.setAttribute('role', 'radio');
      b.setAttribute('aria-checked', String(t.value === s.tool));
      b.title = t.title;
      b.addEventListener('click', () => this.actions.tool(t.value));
      tools.append(b);
    }

    const range = (label: string, min: number, max: number, step: number, value: number, unit: string, set: (v: number) => void) => {
      const row = h('label', 'sculpt-range');
      const input = h('input');
      input.type = 'range';
      input.min = String(min);
      input.max = String(max);
      input.step = String(step);
      input.value = String(value);
      const out = h('span', 'sculpt-value', `${value}${unit}`);
      input.addEventListener('input', () => {
        out.textContent = `${input.value}${unit}`;
        set(Number(input.value));
      });
      row.append(h('span', 'region-label', label), input, out);
      return row;
    };
    const brush = s.tool === 'raise' || s.tool === 'lower' || s.tool === 'mountains';

    const facts = h('p', 'card-note sculpt-facts');
    facts.textContent = [
      s.landFrac === null ? 'No sketch: the plates decide the land.' : `The sketch makes ${(100 * s.landFrac).toFixed(1)}% of the globe land.`,
      s.strokes ? `${s.strokes} ${s.strokes === 1 ? 'stroke' : 'strokes'}.` : '',
      s.pending ? 'Press Generate to see it.' : '',
    ]
      .filter(Boolean)
      .join(' ');

    const button = (text: string, act: () => void, disabled = false) => {
      const b = h('button', 'btn', text);
      b.type = 'button';
      b.disabled = disabled;
      b.addEventListener('click', act);
      return b;
    };
    const row1 = h('div', 'sculpt-buttons');
    row1.append(
      button('Start from this world', () => this.actions.copyWorld(), !s.canCopy),
      button('Clear sketch', () => this.actions.clearSketch(), s.landFrac === null),
    );
    const row2 = h('div', 'sculpt-buttons');
    row2.append(button('Undo stroke', () => this.actions.undoStroke(), !s.strokes), button('Clear strokes', () => this.actions.clearStrokes(), !s.strokes));

    this.root.replaceChildren(
      head,
      note,
      tools,
      range('Size', 1, 20, 1, s.size, '°', (v) => this.actions.size(v)),
      ...(brush ? [range('Height', 200, 6000, 100, s.strength, ' m', (v) => this.actions.strength(v))] : []),
      facts,
      row1,
      row2,
    );
    this.root.hidden = false;
  }

  hide(): void {
    this.root.hidden = true;
  }
}
