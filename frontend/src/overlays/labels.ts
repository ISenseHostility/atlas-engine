import { declutter, labelCentred, labelMarked, labelShows, type LabelBox, type LabelKind, type MapLabel } from '../countries';
import { nameAlong, pathMiddle, type NameLine } from '../namepath';

const RAD = Math.PI / 180;

/** Rough text metrics per kind, matching .map-label in style.css: width per character and line height, in pixels. */
const METRICS: Record<LabelKind, { char: number; height: number }> = {
  country: { char: 10.5, height: 17 },
  capital: { char: 7.2, height: 15 },
  city: { char: 6.4, height: 14 },
  sight: { char: 6.3, height: 14 },
  deposit: { char: 6.3, height: 14 },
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
/** The name of a sight or a deposit starts with its mark, which is set on the point itself. */
const MARK_HALF = 5;

/** One letter of a name that runs along a line: the middle of it in canvas pixels, and its turn in radians. */
export interface ShownGlyph {
  text: string;
  x: number;
  y: number;
  angle: number;
}

/** A name as it stands on screen right now: its element and the top left corner of its box, in canvas pixels. */
export interface ShownLabel {
  node: HTMLElement;
  x: number;
  y: number;
  /** For a name that runs along a line: its letters, each where it stands. */
  glyphs?: ShownGlyph[];
}

/** A name that runs along a line: its letters, and where they stood when the view was last worked out. */
interface Curve {
  /** The place of the line's middle among its vertices. */
  middle: number;
  /** The letters as written, after the style's capitals; spaces included. */
  chars: string[] | null;
  /** The element of each letter; null for a space. */
  spans: (HTMLElement | null)[];
  /** The width of each letter, in pixels; null until measured. */
  advances: number[] | null;
  height: number;
  /** Where three points of the line were on screen when the name was last laid out. */
  seen: number[] | null;
  laid: NameLine | null;
  glyphs: ShownGlyph[];
  reversed?: boolean;
}

let ruler: CanvasRenderingContext2D | null | undefined;

/** The width of every letter of a text as an element would write it, kerning and letter spacing included. */
function measure(chars: string[], style: CSSStyleDeclaration, fallback: number): number[] {
  if (ruler === undefined) ruler = document.createElement('canvas').getContext('2d');
  if (!ruler) return chars.map(() => fallback);
  ruler.font = `${style.fontStyle} ${style.fontWeight} ${style.fontSize} ${style.fontFamily}`;
  const spacing = parseFloat(style.letterSpacing) || 0;
  let before = 0;
  let text = '';
  return chars.map((c) => {
    text += c;
    const width = ruler!.measureText(text).width;
    const advance = width - before + spacing;
    before = width;
    return advance;
  });
}

/**
 * Names of countries, towns and geography, as text laid over the picture.
 * Which names show depends on the scale; one that would cover a more
 * important name is left out. The name of a river or a range runs along its
 * line, and is left out while the line is too short on screen for it or
 * partly out of sight.
 */
export class LabelOverlay {
  private labels: MapLabel[] = [];
  private nodes: HTMLElement[] = [];
  private curves: (Curve | null)[] = [];
  private placed: ShownLabel[] = [];

  constructor(private root: HTMLElement) {
    // Letters measured before the page's font arrived were measured in another font.
    document.fonts?.addEventListener?.('loadingdone', () => {
      for (const curve of this.curves) {
        if (!curve) continue;
        curve.advances = null;
        curve.seen = null;
      }
    });
  }

  /** Replaces the names. The array is kept, so pass the same one to change nothing. */
  set(labels: MapLabel[]): void {
    if (labels === this.labels) return;
    this.labels = labels;
    this.placed = [];
    this.curves = labels.map((label) =>
      label.path && label.path.length >= 2 ? { middle: pathMiddle(label.path), chars: null, spans: [], advances: null, height: METRICS[label.kind].height, seen: null, laid: null, glyphs: [] } : null,
    );
    this.nodes = labels.map((label, i) => {
      const node = document.createElement('span');
      node.className = 'map-label';
      node.dataset.kind = label.kind;
      if (label.sight) node.dataset.sight = label.sight;
      if (label.deposit) node.dataset.deposit = label.deposit;
      if (label.port) node.dataset.port = '';
      // The letters of a name along a line are made when it first shows.
      if (this.curves[i]) node.dataset.curved = '';
      else node.textContent = label.text;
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
   * position in canvas pixels (lon/lat in radians), or null when it is hidden;
   * jump says whether the stretch between two longitudes crosses the edge of
   * a flat map.
   */
  update(
    project: (lon: number, lat: number) => [number, number] | null,
    pixelsPerDegree: number,
    width: number,
    height: number,
    jump?: (lonA: number, lonB: number) => boolean,
  ): void {
    const shown: number[] = [];
    const boxes: LabelBox[] = [];
    this.labels.forEach((label, i) => {
      if (!labelShows(label.kind, pixelsPerDegree, label.extent, label.major)) {
        this.nodes[i].hidden = true;
        return;
      }
      const curve = this.curves[i];
      if (curve) {
        const laid = this.lay(label, curve, this.nodes[i], project, jump);
        const cx = laid ? laid.box.x + laid.box.w / 2 : -1;
        const cy = laid ? laid.box.y + laid.box.h / 2 : -1;
        if (!laid || cx < 0 || cy < 0 || cx > width || cy > height) {
          this.nodes[i].hidden = true;
          return;
        }
        shown.push(i);
        boxes.push({ ...laid.box, parts: laid.parts });
        return;
      }
      const at = project(label.lon * RAD, label.lat * RAD);
      if (!at || at[0] < 0 || at[1] < 0 || at[0] > width || at[1] > height) {
        this.nodes[i].hidden = true;
        return;
      }
      const m = METRICS[label.kind];
      const w = label.text.length * m.char;
      // An area's name is centred on its point; a town's name sits beside its marker.
      const x = labelCentred(label.kind) ? at[0] - w / 2 : labelMarked(label.kind) ? at[0] - MARK_HALF : at[0] + MARKER_GAP;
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
      const curve = this.curves[shown[k]];
      // The letters of a name along a line each carry their own place.
      if (curve) this.placed.push({ node, x, y, glyphs: curve.glyphs });
      else {
        node.style.transform = `translate(${x}px, ${y}px)`;
        this.placed.push({ node, x, y });
      }
    });
  }

  /** Where a name runs along its line right now, or null when it does not fit. Worked out again only when the view has moved. */
  private lay(
    label: MapLabel,
    curve: Curve,
    node: HTMLElement,
    project: (lon: number, lat: number) => [number, number] | null,
    jump: ((lonA: number, lonB: number) => boolean) | undefined,
  ): NameLine | null {
    const path = label.path!;
    // The two points around the name's middle, and the ends, stand where they stood: the view has not moved, and neither has the name.
    // A point out of sight counts as standing still; while both middle points are out of sight the name does not fit anyway.
    const seen: number[] = [];
    const i0 = Math.min(Math.max(Math.floor(curve.middle), 0), path.length - 2);
    for (const i of [i0, i0 + 1, 0, path.length - 1]) {
      const p = project(path[i][0] * RAD, path[i][1] * RAD);
      if (p) seen.push(p[0], p[1]);
      else seen.push(Infinity, Infinity);
    }
    if (curve.seen && curve.advances && seen.every((v, k) => v === curve.seen![k])) return curve.laid;
    curve.seen = seen;

    if (!curve.chars || !curve.advances) {
      const style = getComputedStyle(node);
      if (!curve.chars) {
        curve.chars = Array.from(style.textTransform === 'uppercase' ? label.text.toUpperCase() : label.text);
        curve.spans = curve.chars.map((c) => {
          if (c.trim() === '') return null;
          const span = document.createElement('span');
          span.textContent = c;
          return span;
        });
        node.replaceChildren(...curve.spans.filter((s): s is HTMLElement => s !== null));
      }
      curve.advances = measure(curve.chars, style, METRICS[label.kind].char);
      curve.height = parseFloat(style.lineHeight) || METRICS[label.kind].height;
    }

    const laid = nameAlong(path, curve.middle, curve.advances, project, jump, { height: curve.height, was: curve.reversed });
    curve.laid = laid;
    if (!laid) return null;
    curve.reversed = laid.reversed;
    const chars = curve.chars;
    const advances = curve.advances;
    curve.glyphs = [];
    laid.glyphs.forEach((g, k) => {
      const span = curve.spans[k];
      if (!span) return;
      span.style.transform = `translate(${(g.x - advances[k] / 2).toFixed(1)}px, ${(g.y - curve.height / 2).toFixed(1)}px) rotate(${g.angle.toFixed(3)}rad)`;
      curve.glyphs.push({ text: chars[k], x: g.x, y: g.y, angle: g.angle });
    });
    return laid;
  }
}
