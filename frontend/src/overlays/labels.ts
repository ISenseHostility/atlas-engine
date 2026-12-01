import { declutter, labelShows, type LabelKind, type MapLabel } from '../countries';

const RAD = Math.PI / 180;

/** Rough text metrics per kind, matching .map-label in style.css: width per character and line height, in pixels. */
const METRICS: Record<LabelKind, { char: number; height: number }> = {
  country: { char: 10.5, height: 17 },
  capital: { char: 7.2, height: 15 },
  city: { char: 6.4, height: 14 },
};
/** A place's name starts this far right of its marker. */
const MARKER_GAP = 9;

/**
 * Names of countries, capitals and cities, as text laid over the picture.
 * Which names show depends on the scale; one that would cover a more
 * important name is left out.
 */
export class LabelOverlay {
  private labels: MapLabel[] = [];
  private nodes: HTMLElement[] = [];

  constructor(private root: HTMLElement) {}

  /** Replaces the names. The array is kept, so pass the same one to change nothing. */
  set(labels: MapLabel[]): void {
    if (labels === this.labels) return;
    this.labels = labels;
    this.nodes = labels.map((label) => {
      const node = document.createElement('span');
      node.className = 'map-label';
      node.dataset.kind = label.kind;
      node.textContent = label.text;
      node.hidden = true;
      return node;
    });
    this.root.replaceChildren(...this.nodes);
  }

  /**
   * Moves every name to where its place is now. project gives a point's
   * position in canvas pixels (lon/lat in radians), or null when it is hidden.
   */
  update(project: (lon: number, lat: number) => [number, number] | null, pixelsPerDegree: number, width: number, height: number): void {
    const shown: number[] = [];
    const boxes: { x: number; y: number; w: number; h: number }[] = [];
    this.labels.forEach((label, i) => {
      const at = labelShows(label.kind, pixelsPerDegree) ? project(label.lon * RAD, label.lat * RAD) : null;
      if (!at || at[0] < 0 || at[1] < 0 || at[0] > width || at[1] > height) {
        this.nodes[i].hidden = true;
        return;
      }
      const m = METRICS[label.kind];
      const w = label.text.length * m.char;
      // A country's name is centred on its point; a place's name sits beside its marker.
      const x = label.kind === 'country' ? at[0] - w / 2 : at[0] + MARKER_GAP;
      shown.push(i);
      boxes.push({ x, y: at[1] - m.height / 2, w, h: m.height });
    });
    declutter(boxes).forEach((keep, k) => {
      const node = this.nodes[shown[k]];
      node.hidden = !keep;
      if (keep) node.style.transform = `translate(${Math.round(boxes[k].x)}px, ${Math.round(boxes[k].y)}px)`;
    });
  }
}
