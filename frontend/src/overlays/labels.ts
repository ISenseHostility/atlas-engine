import { declutter, labelCentred, labelShows, type LabelBox, type LabelKind, type MapLabel } from '../countries';

const RAD = Math.PI / 180;

/** Rough text metrics per kind, matching .map-label in style.css: width per character and line height, in pixels. */
const METRICS: Record<LabelKind, { char: number; height: number }> = {
  country: { char: 10.5, height: 17 },
  capital: { char: 7.2, height: 15 },
  city: { char: 6.4, height: 14 },
  sight: { char: 6.3, height: 14 },
  continent: { char: 20, height: 25 },
  ocean: { char: 13.4, height: 18 },
  sea: { char: 7.1, height: 16 },
  range: { char: 7.4, height: 15 },
  desert: { char: 7.4, height: 15 },
  lake: { char: 5.9, height: 14 },
  river: { char: 5.9, height: 14 },
  island: { char: 5.9, height: 14 },
};
/** A place's name starts this far right of its marker. */
const MARKER_GAP = 9;
/** A sight's name starts with its mark, which is set on the point itself. */
const MARK_HALF = 5;

/** A name as it stands on screen right now: its element and the top left corner of its box, in canvas pixels. */
export interface ShownLabel {
  node: HTMLElement;
  x: number;
  y: number;
}

/**
 * Names of countries, towns and geography, as text laid over the picture.
 * Which names show depends on the scale; one that would cover a more
 * important name is left out.
 */
export class LabelOverlay {
  private labels: MapLabel[] = [];
  private nodes: HTMLElement[] = [];
  private placed: ShownLabel[] = [];

  constructor(private root: HTMLElement) {}

  /** Replaces the names. The array is kept, so pass the same one to change nothing. */
  set(labels: MapLabel[]): void {
    if (labels === this.labels) return;
    this.labels = labels;
    this.placed = [];
    this.nodes = labels.map((label) => {
      const node = document.createElement('span');
      node.className = 'map-label';
      node.dataset.kind = label.kind;
      if (label.sight) node.dataset.sight = label.sight;
      node.textContent = label.text;
      node.hidden = true;
      return node;
    });
    this.root.replaceChildren(...this.nodes);
  }

  /** The names drawn by the last update, for copying onto a saved picture. */
  shown(): ShownLabel[] {
    return this.placed;
  }

  /**
   * Moves every name to where its place is now. project gives a point's
   * position in canvas pixels (lon/lat in radians), or null when it is hidden.
   */
  update(project: (lon: number, lat: number) => [number, number] | null, pixelsPerDegree: number, width: number, height: number): void {
    const shown: number[] = [];
    const boxes: LabelBox[] = [];
    this.labels.forEach((label, i) => {
      const at = labelShows(label.kind, pixelsPerDegree, label.extent, label.major) ? project(label.lon * RAD, label.lat * RAD) : null;
      if (!at || at[0] < 0 || at[1] < 0 || at[0] > width || at[1] > height) {
        this.nodes[i].hidden = true;
        return;
      }
      const m = METRICS[label.kind];
      const w = label.text.length * m.char;
      // An area's name is centred on its point; a town's name sits beside its marker.
      const x = labelCentred(label.kind) ? at[0] - w / 2 : label.kind === 'sight' ? at[0] - MARK_HALF : at[0] + MARKER_GAP;
      shown.push(i);
      // A continent's name lies faintly under the others.
      boxes.push({ x, y: at[1] - m.height / 2, w, h: m.height, under: label.kind === 'continent' });
    });
    this.placed = [];
    declutter(boxes).forEach((keep, k) => {
      const node = this.nodes[shown[k]];
      node.hidden = !keep;
      if (!keep) return;
      const x = Math.round(boxes[k].x);
      const y = Math.round(boxes[k].y);
      node.style.transform = `translate(${x}px, ${y}px)`;
      this.placed.push({ node, x, y });
    });
  }
}
