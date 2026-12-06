import { describeDetail, kmText, latLonText, REGION_DETAILS, regionSizes, savedRegionText, type SavedRegion } from '../region';
import { h } from './controls';
import { ICONS } from './icons';
import { distanceIn, distanceText, distanceUnit } from '../units';

export interface RegionPanelActions {
  /** Put the tool away. */
  close(): void;
  /** Another size or detail was picked. */
  change(sizeKm: number, size: number): void;
  /** Work the square out. */
  zoom(): void;
  /** Stop working it out. */
  cancel(): void;
  /** Open a kept region again. */
  reopen(index: number): void;
  /** Take a kept region off the list. */
  forget(index: number): void;
}

export interface RegionPanelState {
  /** The middle of the square, degrees; null before a spot is picked. */
  centre: [number, number] | null;
  sizeKm: number;
  size: number;
  radiusKm: number;
  /** The world's own cell spacing, km. */
  worldKm: number;
  busy: boolean;
  error: string;
  /** The regions kept with the recipe. */
  kept: SavedRegion[];
}

/** The regional zoom's panel: where, how big, how fine, and the button that works it out. */
export class RegionPanel {
  constructor(
    private root: HTMLElement,
    private actions: RegionPanelActions,
  ) {
    root.hidden = true;
  }

  show(s: RegionPanelState): void {
    const head = h('header', 'card-head');
    const close = h('button', 'card-close');
    close.type = 'button';
    close.innerHTML = ICONS.close;
    close.setAttribute('aria-label', 'Put the regional zoom away');
    close.title = 'Close';
    close.addEventListener('click', () => this.actions.close());
    head.append(h('h2', '', 'Regional zoom'), close);
    const parts: HTMLElement[] = [head];

    if (!s.centre) {
      parts.push(
        h('p', 'card-note', `Pick a spot on the planet. The square around it is worked out again at much finer detail than the world's ${distanceText(s.worldKm)} grid: its rivers, lakes, peaks and coast.`),
      );
    } else {
      parts.push(h('p', 'card-capital', latLonText(s.centre[0], s.centre[1])));
    }

    const choice = <T extends number>(label: string, options: { value: T; text: string; title?: string }[], now: T, set: (v: T) => void) => {
      const group = h('div', 'seg region-choice');
      group.setAttribute('role', 'radiogroup');
      group.setAttribute('aria-label', label);
      for (const o of options) {
        const b = h('button', '', o.text);
        b.type = 'button';
        b.setAttribute('role', 'radio');
        b.setAttribute('aria-checked', String(o.value === now));
        if (o.title) b.title = o.title;
        b.disabled = s.busy;
        b.addEventListener('click', () => set(o.value));
        group.append(b);
      }
      const row = h('div', 'region-row');
      row.append(h('span', 'region-label', label), group);
      return row;
    };
    const sizes = regionSizes(s.radiusKm);
    parts.push(
      choice(
        `Across (${distanceUnit()})`,
        sizes.map((km) => ({ value: km, text: kmText(distanceIn(km)), title: `${distanceText(km)} across` })),
        s.sizeKm,
        (km) => this.actions.change(km, s.size),
      ),
      choice(
        'Detail',
        REGION_DETAILS.map((d) => ({ value: d.size, text: d.name, title: `${d.size} pixels a side` })),
        s.size,
        (size) => this.actions.change(s.sizeKm, size),
      ),
      h('p', 'card-note', describeDetail(s.sizeKm, s.size, s.worldKm)),
    );
    if (s.error) {
      const err = h('p', 'region-error', s.error);
      err.setAttribute('role', 'alert');
      parts.push(err);
    }
    const go = h('button', 'btn primary', s.busy ? 'Working it out…' : 'Zoom in');
    go.type = 'button';
    go.disabled = s.busy || !s.centre;
    go.addEventListener('click', () => this.actions.zoom());
    parts.push(go);
    if (s.busy) {
      const stop = h('button', 'btn', 'Cancel');
      stop.type = 'button';
      stop.addEventListener('click', () => this.actions.cancel());
      parts.push(stop, h('p', 'card-note', 'A region takes a few seconds: its ground is worn down by rain and rivers again, pixel by pixel.'));
    }
    if (s.kept.length) {
      const list = h('ul', 'region-kept');
      s.kept.forEach((r, i) => {
        const item = h('li');
        const open = h('button', 'card-link', savedRegionText(r));
        open.type = 'button';
        open.title = `Open it again: ${distanceText(r.sizeKm)} around ${latLonText(r.lon, r.lat)}`;
        open.disabled = s.busy;
        open.addEventListener('click', () => this.actions.reopen(i));
        const drop = h('button', 'card-close');
        drop.type = 'button';
        drop.innerHTML = ICONS.close;
        drop.title = 'Forget this region';
        drop.setAttribute('aria-label', `Forget ${savedRegionText(r)}`);
        drop.addEventListener('click', () => this.actions.forget(i));
        item.append(open, drop);
        list.append(item);
      });
      parts.push(h('h3', 'eyebrow', `Kept regions · ${s.kept.length}`), list);
    }
    this.root.replaceChildren(...parts);
    this.root.hidden = false;
  }

  hide(): void {
    this.root.hidden = true;
  }
}
