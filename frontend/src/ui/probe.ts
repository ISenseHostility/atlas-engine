import { h } from './controls';

const DEG = 180 / Math.PI;

/** "41.6° N · 18.2° E" from radians. */
export function formatPosition(lon: number, lat: number): string {
  const part = (value: number, positive: string, negative: string) => `${Math.abs(value * DEG).toFixed(1)}° ${value >= 0 ? positive : negative}`;
  return `${part(lat, 'N', 'S')} · ${part(lon, 'E', 'W')}`;
}

/** Whole number with thousands separators and a real minus sign. */
export function formatWhole(value: number): string {
  const rounded = Math.round(value);
  return `${rounded < 0 ? '−' : ''}${Math.abs(rounded).toLocaleString('en-US')}`;
}

/** The card that reads out the world under the pointer. */
export class Probe {
  private where = h('p', 'probe-where');
  private list = h('dl');

  constructor(private root: HTMLElement) {
    root.replaceChildren(h('p', 'eyebrow', 'Under cursor'), this.where, this.list);
    root.hidden = true;
  }

  show(lon: number, lat: number, rows: [string, string][]): void {
    this.where.textContent = formatPosition(lon, lat);
    const nodes: HTMLElement[] = [];
    for (const [name, value] of rows) nodes.push(h('dt', '', name), h('dd', '', value));
    this.list.replaceChildren(...nodes);
    this.root.hidden = false;
  }

  hide(): void {
    this.root.hidden = true;
  }
}
