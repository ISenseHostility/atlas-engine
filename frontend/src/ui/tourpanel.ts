// The panel of the guided tour: what the stop on screen tells, how far the
// tour has come, and the buttons to step through it, hold it or end it.

import { tourCount, type TourStop } from '../tour';
import { h } from './controls';
import { ICONS } from './icons';

export interface TourPanelActions {
  back(): void;
  next(): void;
  /** Holds the tour where it is, or lets it run on. */
  hold(on: boolean): void;
  end(): void;
}

export class TourPanel {
  private root = h('section', 'tour-panel');
  private count = h('p', 'eyebrow');
  private title = h('h2');
  private text = h('p', 'tour-text');
  private bar = h('span');
  private backButton = h('button', 'btn', 'Back');
  private holdButton = h('button', 'btn icon');
  private nextButton = h('button', 'btn primary', 'Next');
  private held = false;

  constructor(parent: HTMLElement, actions: TourPanelActions) {
    this.root.setAttribute('aria-label', 'Guided tour');
    this.root.setAttribute('aria-live', 'polite');
    this.root.hidden = true;
    this.title.id = 'tour-title';
    const progress = h('div', 'tour-progress');
    progress.append(this.bar);
    const end = h('button', 'btn', 'End tour');
    for (const b of [this.backButton, this.holdButton, this.nextButton, end]) b.type = 'button';
    this.backButton.addEventListener('click', () => actions.back());
    this.nextButton.addEventListener('click', () => actions.next());
    this.holdButton.addEventListener('click', () => actions.hold(!this.held));
    end.addEventListener('click', () => actions.end());
    const buttons = h('div', 'tour-buttons');
    const steps = h('div', 'tour-steps');
    steps.append(this.backButton, this.holdButton, this.nextButton);
    buttons.append(end, steps);
    this.root.append(progress, this.count, this.title, this.text, buttons);
    parent.append(this.root);
  }

  get shown(): boolean {
    return !this.root.hidden;
  }

  /** Shows a stop: the at-th of count. */
  show(stop: TourStop, at: number, count: number): void {
    this.count.textContent = tourCount(at, count);
    this.title.textContent = stop.title;
    this.text.textContent = stop.text;
    this.backButton.disabled = at === 0;
    this.nextButton.textContent = at === count - 1 ? 'Done' : 'Next';
    this.root.hidden = false;
    this.progress(0);
  }

  /** How much of the stop's time has run, 0 to 1: the bar under the panel's top edge. */
  progress(share: number): void {
    this.bar.style.width = `${Math.round(Math.max(0, Math.min(1, share)) * 1000) / 10}%`;
  }

  /** Whether the tour is held where it is; runs: whether it moves on by itself at all. */
  paintHold(held: boolean, runs: boolean): void {
    this.held = held;
    this.holdButton.hidden = !runs;
    this.holdButton.innerHTML = held ? ICONS.play : ICONS.pause;
    this.holdButton.setAttribute('aria-label', held ? 'Let the tour run on' : 'Hold the tour here');
    this.holdButton.title = held ? 'Let the tour run on' : 'Hold the tour here';
    this.root.dataset.held = String(held);
  }

  focus(): void {
    this.nextButton.focus({ preventScroll: true });
  }

  hide(): void {
    this.root.hidden = true;
  }
}
