import { drawNames } from '../capture';
import { drawCaption, holds, videoName, videoSize, videoType } from '../record';
import type { App } from './app';
import { download } from './dom';

export interface Recording {
  /** Records the timeline as it replays, and saves the video; while one is being recorded, ends it and saves what there is. */
  record(): Promise<void>;
  recording(): boolean;
}

/** How long a stop may take to load before the recording goes on without it, ms. */
const LOAD_MS = 30_000;

/**
 * Recording the timeline: the drift or the history, stop by stop, as the
 * view stands, into a video. Every stop is loaded before it is filmed, so
 * the video does not wait where the screen would; the names and what
 * happened are written into the frames.
 */
export function createRecording(app: App): Recording {
  const { setStatus } = app.status;
  let stopEarly: (() => void) | null = null;

  async function record(): Promise<void> {
    if (stopEarly) {
      stopEarly();
      return;
    }
    const { timeline } = app.controls;
    const { canvas, labelOverlay } = app.scene;
    const mode = timeline.mode;
    const stops = timeline.stops;
    if (!timeline.shown || stops < (mode === 'history' ? 1 : 2)) {
      setStatus('There is no timeline to record. Generate the world with its drift frames or its history first.');
      return;
    }
    const type = typeof MediaRecorder !== 'undefined' && typeof canvas.captureStream === 'function' ? videoType((mime) => MediaRecorder.isTypeSupported(mime)) : null;
    if (!type) {
      setStatus('This browser cannot record video.', 'error', 8);
      return;
    }
    const [width, height] = videoSize(canvas.width, canvas.height);
    const film = document.createElement('canvas');
    film.width = width;
    film.height = height;
    const ctx = film.getContext('2d');
    if (!ctx) {
      setStatus('This browser cannot record video.', 'error', 8);
      return;
    }
    const what = mode === 'history' ? 'the history' : 'the drift';
    const title = String(app.params.seed ?? '');
    /** The picture as it stands, with its names and its caption, onto the film. */
    const paint = () => {
      app.scene.renderFrame();
      ctx.setTransform(1, 0, 0, 1, 0, 0);
      ctx.globalAlpha = 1;
      ctx.shadowBlur = 0;
      ctx.drawImage(canvas, 0, 0, width, height);
      drawNames(ctx, labelOverlay.shown(), width / Math.max(canvas.clientWidth, 1));
      ctx.globalAlpha = 1;
      drawCaption(ctx, width, height, title, timeline.caption, mode === 'history' ? timeline.happened : []);
    };

    let stopped = false;
    stopEarly = () => (stopped = true);
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape') return;
      e.preventDefault();
      e.stopPropagation();
      stopped = true;
    };
    window.addEventListener('keydown', onKey, true);
    /** Films for so long, a frame every time the browser paints. */
    const hold = (ms: number) =>
      new Promise<void>((done) => {
        const end = performance.now() + ms;
        const tick = () => {
          paint();
          if (stopped || performance.now() >= end) done();
          else requestAnimationFrame(tick);
        };
        tick();
      });
    const recorder = new MediaRecorder(film.captureStream(30), { mimeType: type.mime, videoBitsPerSecond: 10_000_000 });
    const chunks: Blob[] = [];
    recorder.ondataavailable = (e) => {
      if (e.data.size > 0) chunks.push(e.data);
    };
    const ended = new Promise<void>((done) => (recorder.onstop = () => done()));
    const times = holds(mode, stops, timeline.speed);
    const started = performance.now();
    let filmed = 0;
    try {
      for (let stop = 0; stop <= stops && !stopped; stop++) {
        // The film stands still while the stop loads.
        if (recorder.state === 'recording') recorder.pause();
        setStatus(`Recording ${what}: ${stop + 1} of ${stops + 1}. Keep this tab in front; Esc ends it and saves what there is.`);
        timeline.show(stop);
        await Promise.race([app.display.settled(), new Promise((r) => window.setTimeout(r, LOAD_MS))]);
        if (stopped) break;
        paint();
        if (recorder.state === 'inactive') recorder.start(1000);
        else recorder.resume();
        await hold(times[stop]);
        filmed += times[stop];
      }
      if (recorder.state !== 'inactive') {
        recorder.stop();
        await ended;
      }
      for (const track of recorder.stream.getTracks()) track.stop();
      if (chunks.length === 0) {
        setStatus('Nothing was recorded.', 'info', 6);
        return;
      }
      const url = URL.createObjectURL(new Blob(chunks, { type: type.mime.split(';')[0] }));
      download(url, videoName(title, mode, type.ext));
      window.setTimeout(() => URL.revokeObjectURL(url), 60_000);
      const seconds = Math.round(Math.min(filmed, performance.now() - started) / 100) / 10;
      setStatus(`Video of ${what} saved: about ${seconds} s, ${width} × ${height}, .${type.ext}.`, 'info', 8);
    } catch (err) {
      if (recorder.state !== 'inactive') recorder.stop();
      setStatus(`Could not record the video: ${(err as Error).message}`, 'error', 8);
    } finally {
      window.removeEventListener('keydown', onKey, true);
      stopEarly = null;
    }
  }

  return { record, recording: () => stopEarly !== null };
}
