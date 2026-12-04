import { el } from './dom';

export interface StatusLine {
  /** The element the note over the planet is written in. */
  statusEl: HTMLParagraphElement;
  /** The note over the planet. seconds > 0 clears it again after that long. */
  setStatus(text: string, tone?: 'info' | 'error', seconds?: number): void;
  /** The short line in the top bar: where the pipeline stands. */
  setPill(state: 'idle' | 'ready' | 'pending' | 'running' | 'error', text: string): void;
  /** The bar under the top bar: how far a run has come, or null for none. */
  setProgress(frac: number | null): void;
}

/** The three places the app says how things stand: the note over the planet, the pill in the top bar and the progress bar. */
export function createStatus(): StatusLine {
  const statusEl = el<HTMLParagraphElement>('status');
  const progressEl = el<HTMLDivElement>('progress');
  const pillEl = el<HTMLParagraphElement>('pill');
  let statusTimer: number | undefined;
  /** The note over the planet. seconds > 0 clears it again after that long. */
  const setStatus = (text: string, tone: 'info' | 'error' = 'info', seconds = 0) => {
    window.clearTimeout(statusTimer);
    statusEl.textContent = text;
    statusEl.dataset.tone = tone;
    if (seconds > 0) {
      statusTimer = window.setTimeout(() => {
        if (statusEl.textContent === text) statusEl.textContent = '';
      }, seconds * 1000);
    }
  };
  /** The short line in the top bar: where the pipeline stands. */
  const setPill = (state: 'idle' | 'ready' | 'pending' | 'running' | 'error', text: string) => {
    pillEl.dataset.state = state;
    el('pill-text').textContent = text;
  };
  const setProgress = (frac: number | null) => {
    progressEl.hidden = frac === null;
    (progressEl.firstElementChild as HTMLElement).style.width = `${Math.round((frac ?? 0) * 100)}%`;
  };
  return { statusEl, setStatus, setPill, setProgress };
}
