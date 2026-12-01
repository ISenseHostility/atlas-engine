import { h, select } from './controls';
import { ICONS } from './icons';

const FRAME_MS = 140;

/** A round step near a quarter of the span: 200 → 50, 24 → 5, 1000 → 250. */
export function tickStep(span: number): number {
  if (!(span > 0)) return 1;
  const rough = span / 4;
  const pow = Math.pow(10, Math.floor(Math.log10(rough)));
  const lead = rough / pow;
  return (lead >= 5 ? 5 : lead >= 2.5 ? 2.5 : lead >= 2 ? 2 : 1) * pow;
}

/**
 * Drift timeline: a scrubber and a play button over the snapshot frames. The
 * last stop on the scrubber is the finished world.
 */
export class Timeline {
  private range = h('input');
  private play = h('button', 'play');
  private label = h('output');
  private ticks = h('div', 'ticks');
  private myr: number[] = [];
  private timer: number | undefined;
  private speed = 1;

  /** index is a frame number, or null for the finished world. */
  constructor(private root: HTMLElement, private onChange: (index: number | null) => void) {
    this.play.type = 'button';
    this.range.type = 'range';
    this.range.min = this.range.max = this.range.value = '0';
    this.range.step = '1';
    this.range.setAttribute('aria-label', 'Drift timeline');

    const head = h('div', 'track-head');
    head.append(h('span', '', 'Drift timeline'), this.label);
    const track = h('div', 'track');
    this.ticks.setAttribute('aria-hidden', 'true');
    track.append(head, this.range, this.ticks);

    const speed = h('label', 'speed');
    const picker = select<number>(
      'Playback speed',
      [
        [0.5, '0.5×'],
        [1, '1×'],
        [2, '2×'],
        [4, '4×'],
      ],
      () => this.speed,
      (value) => {
        this.speed = value;
        if (this.timer !== undefined) this.run();
      },
    );
    speed.append(h('span', '', 'Speed'), picker.element);

    root.replaceChildren(this.play, track, speed);
    this.range.addEventListener('input', () => {
      this.stop();
      this.emit();
    });
    this.play.addEventListener('click', () => (this.timer === undefined ? this.start() : this.stop()));
    this.paintPlay();
    root.hidden = true;
    new ResizeObserver(() => this.declutter()).observe(this.ticks);
  }

  private get index(): number | null {
    const v = Number(this.range.value);
    return v >= this.myr.length ? null : v;
  }

  private emit(): void {
    this.describe();
    this.onChange(this.index);
  }

  private paintPlay(): void {
    const playing = this.timer !== undefined;
    this.play.innerHTML = playing ? ICONS.pause : ICONS.play;
    this.play.setAttribute('aria-label', playing ? 'Pause the drift' : 'Play the drift');
  }

  private describe(): void {
    const i = this.index;
    const end = this.myr[this.myr.length - 1];
    const at = Math.round(i === null ? end : this.myr[i]);
    const time = Number.isFinite(at) ? `${at} Myr` : '';
    this.label.textContent = i === null ? ['Finished world', time].filter(Boolean).join(' · ') : time;
    const max = Number(this.range.max) || 1;
    this.range.style.setProperty('--p', String(Number(this.range.value) / max));
  }

  /** Round-numbered labels under the scrubber, placed where those times fall. */
  private drawTicks(): void {
    const { myr } = this;
    const stops = myr.length; // the scrubber runs 0…stops; the last stop is the finished world
    const first = myr[0];
    const last = myr[stops - 1];
    this.ticks.replaceChildren();
    if (stops < 2 || !Number.isFinite(first) || !Number.isFinite(last) || last <= first) return;
    const step = tickStep(last - first);
    for (let v = Math.ceil(first / step) * step; v <= last + 1e-9; v += step) {
      const atEnd = Math.abs(v - last) < 1e-9;
      const position = atEnd ? 1 : (((v - first) / (last - first)) * (stops - 1)) / stops;
      const start = v === first;
      const tick = h('span', start ? 'start' : atEnd ? 'end' : '', start ? `${v} Myr${v === 0 ? ' · supercontinent' : ''}` : String(v));
      tick.style.left = `${position * 100}%`;
      this.ticks.append(tick);
    }
    this.declutter();
  }

  /** Hides labels that would run into a neighbour. The two ends always stay. */
  private declutter(): void {
    const labels = [...this.ticks.children] as HTMLElement[];
    if (labels.length < 3) return;
    const gap = 10;
    const endLeft = labels[labels.length - 1].getBoundingClientRect().left;
    let lastRight = labels[0].getBoundingClientRect().right;
    for (const label of labels.slice(1, -1)) {
      const box = label.getBoundingClientRect();
      const fits = box.left >= lastRight + gap && box.right <= endLeft - gap;
      label.style.visibility = fits ? '' : 'hidden';
      if (fits) lastRight = box.right;
    }
  }

  /** Replaces the frame list. Keeps the scrubber where it was unless follow is set. */
  setFrames(myr: number[], follow: boolean): void {
    const atEnd = this.index === null;
    this.myr = myr;
    this.root.hidden = myr.length < 2;
    this.range.max = String(myr.length);
    if (follow) this.range.value = String(Math.max(0, myr.length - 1));
    else if (atEnd) this.range.value = String(myr.length);
    this.drawTicks();
    this.describe();
  }

  showFinal(): void {
    this.stop();
    this.range.value = this.range.max;
    this.describe();
  }

  private start(): void {
    if (this.myr.length < 2) return;
    if (this.index === null) this.range.value = '0';
    this.emit();
    this.run();
  }

  private run(): void {
    if (this.timer !== undefined) window.clearInterval(this.timer);
    this.timer = window.setInterval(() => {
      const next = Number(this.range.value) + 1;
      this.range.value = String(next);
      this.emit();
      if (next >= this.myr.length) this.stop();
    }, FRAME_MS / this.speed);
    this.paintPlay();
  }

  stop(): void {
    if (this.timer !== undefined) window.clearInterval(this.timer);
    this.timer = undefined;
    this.paintPlay();
  }
}
