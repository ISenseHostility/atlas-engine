import { h, select } from './controls';
import { ICONS } from './icons';

/** How long each stop shows while playing, at 1×: drift frames go by fast, eras slowly enough to read what happened. */
export const STOP_MS = { drift: 140, history: 900 };

/** A round step near a quarter of the span: 200 → 50, 24 → 5, 1000 → 250. */
export function tickStep(span: number): number {
  if (!(span > 0)) return 1;
  const rough = span / 4;
  const pow = Math.pow(10, Math.floor(Math.log10(rough)));
  const lead = rough / pow;
  return (lead >= 5 ? 5 : lead >= 2.5 ? 2.5 : lead >= 2 ? 2 : 1) * pow;
}

/** "1,250 years ago", or "Now". */
export function yearsAgo(years: number): string {
  return years <= 0 ? 'Now' : `${Math.round(years).toLocaleString('en-US')} years ago`;
}

/**
 * Where round-numbered labels go under a history scrubber whose stops are
 * the eras, years ago, oldest first, and then the present. The stops are
 * evenly spaced in time, so a label's place is its share of the way from the
 * first era to now.
 */
export function historyTicks(years: number[]): { label: string; at: number; end: 'start' | 'end' | '' }[] {
  if (years.length === 0 || !(years[0] > 0)) return [];
  const first = years[0];
  const step = tickStep(first);
  const ticks: { label: string; at: number; end: 'start' | 'end' | '' }[] = [{ label: yearsAgo(first), at: 0, end: 'start' }];
  for (let v = Math.floor((first - 1e-9) / step) * step; v > 1e-9; v -= step) {
    ticks.push({ label: Math.round(v).toLocaleString('en-US'), at: 1 - v / first, end: '' });
  }
  ticks.push({ label: 'Now', at: 1, end: 'end' });
  return ticks;
}

export type TimelineMode = 'drift' | 'history';

/** Something that happened in an era, as the list under the scrubber shows it. */
export interface TimelineEvent {
  kind: string;
  text: string;
  lon: number;
  lat: number;
}

interface Track {
  /** The stops before the last: drift frames in Myr, or eras in years ago. The last stop is the finished world. */
  times: number[];
  /** Per stop, and one more for the last: a few words after the time. */
  notes: string[];
  /** Per stop, and one more for the last: what happened then. Drift stops have none. */
  events: TimelineEvent[][];
  value: number;
}

/**
 * The timeline: a scrubber and a play button over the drift's snapshot frames
 * or over the eras of the history. The last stop on either is the finished
 * world. A switch picks which, when there is more than one to pick from.
 */
export class Timeline {
  private range = h('input');
  private play = h('button', 'play');
  private label = h('output');
  private ticks = h('div', 'ticks');
  private title = h('span', 'track-title', 'Drift timeline');
  private modes = h('div', 'seg modes');
  private modeButtons = new Map<TimelineMode, HTMLButtonElement>();
  private events = h('ol', 'events');
  private timer: number | undefined;
  private speedNow = 1;
  private tracks: Record<TimelineMode, Track> = {
    drift: { times: [], notes: [], events: [], value: 0 },
    history: { times: [], notes: [], events: [], value: 0 },
  };
  private current: TimelineMode = 'drift';

  /** index is a stop, or null for the finished world. */
  constructor(
    private root: HTMLElement,
    private onChange: (mode: TimelineMode, index: number | null) => void,
    private onEvent: (event: TimelineEvent) => void = () => undefined,
  ) {
    this.play.type = 'button';
    this.range.type = 'range';
    this.range.min = this.range.max = this.range.value = '0';
    this.range.step = '1';
    this.range.setAttribute('aria-label', 'Drift timeline');

    this.modes.setAttribute('role', 'group');
    this.modes.setAttribute('aria-label', 'What the timeline replays');
    for (const [mode, text] of [
      ['drift', 'Drift'],
      ['history', 'History'],
    ] as [TimelineMode, string][]) {
      const button = h('button', '', text);
      button.type = 'button';
      button.addEventListener('click', () => this.setMode(mode, true));
      this.modeButtons.set(mode, button);
      this.modes.append(button);
    }

    const head = h('div', 'track-head');
    head.append(this.title, this.modes, this.label);
    const track = h('div', 'track');
    this.ticks.setAttribute('aria-hidden', 'true');
    this.events.setAttribute('aria-live', 'polite');
    this.events.hidden = true;
    track.append(head, this.range, this.ticks, this.events);

    const speed = h('label', 'speed');
    const picker = select<number>(
      'Playback speed',
      [
        [0.5, '0.5×'],
        [1, '1×'],
        [2, '2×'],
        [4, '4×'],
      ],
      () => this.speedNow,
      (value) => {
        this.speedNow = value;
        if (this.timer !== undefined) this.run();
      },
    );
    speed.append(h('span', '', 'Speed'), picker.element);

    root.replaceChildren(this.play, track, speed);
    this.range.addEventListener('input', () => {
      this.stop();
      this.track.value = Number(this.range.value);
      this.emit();
    });
    this.play.addEventListener('click', () => (this.timer === undefined ? this.start() : this.stop()));
    this.paintModes();
    this.paintPlay();
    root.hidden = true;
    new ResizeObserver(() => this.declutter()).observe(this.ticks);
  }

  get mode(): TimelineMode {
    return this.current;
  }

  /** Whether there is anything to replay. */
  get shown(): boolean {
    return !this.root.hidden;
  }

  /** How many stops the track shown has before its last, which is the finished world or the present. */
  get stops(): number {
    return this.track.times.length;
  }

  /** How many times faster than usual the replay plays. */
  get speed(): number {
    return this.speedNow;
  }

  /** What the timeline says of the stop it stands on: when it is, and a few words on it. */
  get caption(): string {
    return this.label.textContent ?? '';
  }

  /** What happened at the stop the timeline stands on, as its list tells it; nothing for a drift frame. */
  get happened(): string[] {
    if (this.current !== 'history') return [];
    return (this.track.events[this.index ?? this.track.times.length] ?? []).map((e) => e.text);
  }

  /** Moves to a stop of the track shown, as the scrubber would; a stop past the last is the finished world or the present. */
  show(stop: number): void {
    this.stop();
    const track = this.track;
    track.value = Math.max(0, Math.min(track.times.length, Math.round(stop)));
    this.range.value = String(track.value);
    this.emit();
  }

  private get track(): Track {
    return this.tracks[this.current];
  }

  private get index(): number | null {
    const v = Number(this.range.value);
    return v >= this.track.times.length ? null : v;
  }

  private emit(): void {
    this.describe();
    this.onChange(this.current, this.index);
  }

  private paintPlay(): void {
    const playing = this.timer !== undefined;
    const what = this.current === 'history' ? 'the history' : 'the drift';
    this.play.innerHTML = playing ? ICONS.pause : ICONS.play;
    this.play.setAttribute('aria-label', playing ? `Pause ${what}` : `Play ${what}`);
  }

  /** The switch shows when both have stops; otherwise the title names the one there is. */
  private paintModes(): void {
    const both = this.tracks.drift.times.length >= 2 && this.tracks.history.times.length >= 1;
    this.modes.hidden = !both;
    this.title.hidden = both;
    this.title.textContent = this.current === 'history' ? 'History' : 'Drift timeline';
    for (const [mode, button] of this.modeButtons) button.setAttribute('aria-pressed', String(mode === this.current));
    this.range.setAttribute('aria-label', this.current === 'history' ? 'History' : 'Drift timeline');
    this.root.setAttribute('aria-label', this.current === 'history' ? 'History' : 'Drift timeline');
    this.root.dataset.mode = this.current;
  }

  private describe(): void {
    const track = this.track;
    const i = this.index;
    const stop = i ?? track.times.length;
    const note = track.notes[stop] ?? '';
    if (this.current === 'history') {
      this.label.textContent = [i === null ? 'Now' : yearsAgo(track.times[i]), note].filter(Boolean).join(' · ');
    } else {
      const end = track.times[track.times.length - 1];
      const at = Math.round(i === null ? end : track.times[i]);
      const time = Number.isFinite(at) ? `${at} Myr` : '';
      this.label.textContent = i === null ? ['Finished world', time].filter(Boolean).join(' · ') : time;
    }
    const max = Number(this.range.max) || 1;
    this.range.style.setProperty('--p', String(Number(this.range.value) / max));
    this.paintEvents(track.events[stop] ?? []);
  }

  private paintEvents(events: TimelineEvent[]): void {
    this.events.hidden = this.current !== 'history';
    if (this.events.hidden) return;
    if (events.length === 0) {
      this.events.replaceChildren(h('li', 'quiet', 'A quiet half-century.'));
      return;
    }
    this.events.replaceChildren(
      ...events.map((event) => {
        const item = h('li');
        item.dataset.kind = event.kind;
        const go = h('button', '', event.text);
        go.type = 'button';
        go.title = 'Show where';
        go.addEventListener('click', () => this.onEvent(event));
        item.append(go);
        return item;
      }),
    );
  }

  /** Round-numbered labels under the scrubber, placed where those times fall. */
  private drawTicks(): void {
    this.ticks.replaceChildren();
    if (this.current === 'history') {
      for (const tick of historyTicks(this.track.times)) {
        const span = h('span', tick.end, tick.label);
        span.style.left = `${tick.at * 100}%`;
        this.ticks.append(span);
      }
      this.declutter();
      return;
    }
    const myr = this.track.times;
    const stops = myr.length; // the scrubber runs 0…stops; the last stop is the finished world
    const first = myr[0];
    const last = myr[stops - 1];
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

  /** Puts the scrubber where the current track stands and redraws it. */
  private paint(): void {
    const track = this.track;
    this.root.hidden = this.tracks.drift.times.length < 2 && this.tracks.history.times.length < 1;
    this.range.max = String(track.times.length);
    track.value = Math.min(track.value, track.times.length);
    this.range.value = String(track.value);
    this.paintModes();
    this.paintPlay();
    this.drawTicks();
    this.describe();
  }

  /** Replaces the drift frames. Keeps the scrubber where it was unless follow is set, which also turns the timeline to the drift. */
  setFrames(myr: number[], follow: boolean): void {
    const track = this.tracks.drift;
    const atEnd = track.value >= track.times.length;
    track.times = myr;
    if (follow) {
      track.value = Math.max(0, myr.length - 1);
      if (this.current !== 'drift') this.stop();
      this.current = 'drift';
    } else if (atEnd) {
      track.value = myr.length;
    }
    if (this.current === 'history' && this.tracks.history.times.length === 0) this.current = 'drift';
    this.paint();
  }

  /**
   * Replaces the eras of the history: years ago of each, oldest first, without
   * the present. notes and events have one entry more than years, the last
   * for the present. An empty list takes the history away.
   */
  setEras(years: number[], notes: string[] = [], events: TimelineEvent[][] = []): void {
    const track = this.tracks.history;
    const atEnd = track.value >= track.times.length;
    track.times = years;
    track.notes = notes;
    track.events = events;
    track.value = atEnd ? years.length : Math.min(track.value, years.length);
    if (this.current === 'history' && years.length === 0) {
      this.stop();
      this.current = 'drift';
    }
    // Without drift frames there is nothing else to replay.
    if (this.current === 'drift' && this.tracks.drift.times.length < 2 && years.length > 0) this.current = 'history';
    this.paint();
  }

  /** Turns the timeline to the drift or the history. With announce, says where it now stands. */
  setMode(mode: TimelineMode, announce = false): void {
    if (mode === this.current || (mode === 'history' && this.tracks.history.times.length === 0)) return;
    this.stop();
    this.current = mode;
    this.paint();
    if (announce) this.onChange(this.current, this.index);
  }

  /** Turns the timeline to the history and to one of its eras, as a move of the scrubber would; an index past the last era is the present. Nothing without a history. */
  showEra(index: number): void {
    const track = this.tracks.history;
    if (track.times.length === 0) return;
    this.stop();
    this.current = 'history';
    track.value = Math.max(0, Math.min(track.times.length, Math.round(index)));
    this.paint();
    this.onChange(this.current, this.index);
  }

  showFinal(): void {
    this.stop();
    this.track.value = this.track.times.length;
    this.range.value = this.range.max;
    this.describe();
  }

  private start(): void {
    if (this.track.times.length < (this.current === 'history' ? 1 : 2)) return;
    if (this.index === null) this.range.value = '0';
    this.track.value = Number(this.range.value);
    this.emit();
    this.run();
  }

  private run(): void {
    if (this.timer !== undefined) window.clearInterval(this.timer);
    this.timer = window.setInterval(() => {
      const next = Number(this.range.value) + 1;
      this.range.value = String(next);
      this.track.value = next;
      this.emit();
      if (next >= this.track.times.length) this.stop();
    }, STOP_MS[this.current] / this.speedNow);
    this.paintPlay();
  }

  stop(): void {
    if (this.timer !== undefined) window.clearInterval(this.timer);
    this.timer = undefined;
    this.paintPlay();
  }
}
