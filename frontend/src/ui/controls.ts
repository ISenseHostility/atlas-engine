// Small form controls shared by the toolbar and the settings panel. Each
// returns its element and a refresh() that re-reads the bound value.

import { ICONS } from './icons';

export interface Control {
  element: HTMLElement;
  refresh(): void;
}

let nextId = 0;
const uid = (prefix: string) => `${prefix}-${++nextId}`;

export function h<K extends keyof HTMLElementTagNameMap>(tag: K, className = '', text = ''): HTMLElementTagNameMap[K] {
  const node = document.createElement(tag);
  if (className) node.className = className;
  if (text) node.textContent = text;
  return node;
}

/** Decimal places a step implies: 1 → 0, 0.5 → 1, 0.05 → 2. */
export function decimalsFor(step: number): number {
  const text = String(step);
  const dot = text.indexOf('.');
  return dot < 0 ? 0 : text.length - dot - 1;
}

/** "Slab speed, old floor (cm/yr)" → label and unit; "Land %" → "Land", "%". */
export function splitUnit(label: string): { label: string; unit: string } {
  const bracket = /^(.*\S)\s*\(([^)]+)\)$/.exec(label);
  if (bracket) return { label: bracket[1], unit: bracket[2] };
  if (label.endsWith(' %')) return { label: label.slice(0, -2), unit: '%' };
  return { label, unit: '' };
}

export interface SliderOptions {
  label: string;
  hint?: string;
  min: number;
  max: number;
  step: number;
  unit?: string;
  get(): number;
  /** final is false while the thumb is still being dragged. */
  set(value: number, final: boolean): void;
}

/** A labelled slider. The value on the right is also a box to type in. */
export function slider(o: SliderOptions): Control {
  const id = uid('slider');
  const decimals = decimalsFor(o.step);
  const tight = o.unit === '°' || o.unit === '%' || o.unit === '×';
  const format = (v: number) => v.toFixed(decimals);
  const snap = (v: number) => {
    const clamped = Math.min(o.max, Math.max(o.min, v));
    return Number((o.min + Math.round((clamped - o.min) / o.step) * o.step).toFixed(6));
  };

  const element = h('div', 'field');
  const head = h('div', 'field-head');
  const label = h('label', '', o.label);
  label.htmlFor = id;
  const value = h('span', 'field-value');
  const box = h('input', 'num');
  box.type = 'text';
  box.inputMode = 'decimal';
  box.autocomplete = 'off';
  box.setAttribute('aria-label', `${o.label}, exact value`);
  value.append(box);
  if (o.unit) value.append(h('span', tight ? 'unit tight' : 'unit', o.unit));
  head.append(label, value);

  const range = h('input');
  range.type = 'range';
  range.id = id;
  range.min = String(o.min);
  range.max = String(o.max);
  range.step = String(o.step);
  element.append(head, range);
  if (o.hint) {
    element.append(h('p', 'hint', o.hint));
  }

  const paint = (v: number) => {
    range.value = String(v);
    range.style.setProperty('--p', String((v - o.min) / (o.max - o.min || 1)));
    box.value = format(v);
    box.style.width = `${box.value.length + 0.6}ch`;
  };
  range.addEventListener('input', () => {
    const v = snap(Number(range.value));
    paint(v);
    o.set(v, false);
  });
  range.addEventListener('change', () => o.set(snap(Number(range.value)), true));
  box.addEventListener('focus', () => box.select());
  box.addEventListener('keydown', (e) => {
    if (e.key === 'Enter') box.blur();
  });
  box.addEventListener('change', () => {
    const typed = Number(box.value.replace(',', '.'));
    const v = Number.isFinite(typed) ? snap(typed) : o.get();
    paint(v);
    if (v !== o.get()) o.set(v, true);
  });

  const refresh = () => paint(o.get());
  refresh();
  return { element, refresh };
}

/** A row of buttons where exactly one is on. */
export function segmented<T extends string>(name: string, options: [T, string][], get: () => T, set: (value: T) => void): Control {
  const element = h('div', 'seg');
  element.setAttribute('role', 'radiogroup');
  element.setAttribute('aria-label', name);
  const buttons = options.map(([value, text]) => {
    const b = h('button', '', text);
    b.type = 'button';
    b.setAttribute('role', 'radio');
    b.addEventListener('click', () => {
      set(value);
      refresh();
    });
    element.append(b);
    return [value, b] as const;
  });
  const refresh = () => {
    for (const [value, b] of buttons) b.setAttribute('aria-checked', String(value === get()));
  };
  refresh();
  return { element, refresh };
}

/** An on/off button; group several in a .seg wrapper. */
export function toggle(text: string, get: () => boolean, set: (value: boolean) => void): Control {
  const element = h('button', '', text);
  element.type = 'button';
  const refresh = () => element.setAttribute('aria-pressed', String(get()));
  element.addEventListener('click', () => {
    set(!get());
    refresh();
  });
  refresh();
  return { element, refresh };
}

/** A native select with the app's look. label may be empty when the caller labels it. */
export function select<T extends string | number>(name: string, options: [T, string][], get: () => T, set: (value: T) => void): Control {
  const element = h('span', 'select');
  const box = h('select');
  box.setAttribute('aria-label', name);
  options.forEach(([, text], i) => {
    const opt = h('option', '', text);
    opt.value = String(i);
    box.append(opt);
  });
  const chevron = h('span', 'select-chevron');
  chevron.innerHTML = ICONS.chevron;
  element.append(box, chevron);
  box.addEventListener('change', () => set(options[Number(box.value)][0]));
  const refresh = () => {
    box.value = String(Math.max(0, options.findIndex(([value]) => value === get())));
  };
  refresh();
  return { element, refresh };
}
