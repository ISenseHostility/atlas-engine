// Recording the timeline as a video: which kind of file this browser can
// write, how large the picture is, how long each stop is held and what is
// written over it. The recording itself is in app/record.ts.

import { STOP_MS, type TimelineMode } from './ui/timeline';

/** The kinds of video a browser may be able to record, the most widely played first. */
export const VIDEO_TYPES: { mime: string; ext: string }[] = [
  { mime: 'video/mp4;codecs=avc1.42E01F', ext: 'mp4' },
  { mime: 'video/mp4', ext: 'mp4' },
  { mime: 'video/webm;codecs=vp9', ext: 'webm' },
  { mime: 'video/webm;codecs=vp8', ext: 'webm' },
  { mime: 'video/webm', ext: 'webm' },
];

/** The first kind of video the browser says it records, or null when it records none. */
export function videoType(supported: (mime: string) => boolean): { mime: string; ext: string } | null {
  return VIDEO_TYPES.find((t) => supported(t.mime)) ?? null;
}

/**
 * The size of the video for a picture of width × height pixels: the same
 * shape, its longer side at most `most`, and both sides even, as the
 * encoders want them.
 */
export function videoSize(width: number, height: number, most = 1920): [number, number] {
  const k = Math.min(1, most / Math.max(width, height, 1));
  const even = (v: number) => Math.max(2, Math.floor((v * k) / 2) * 2);
  return [even(width), even(height)];
}

/** How long the first stop stands before the replay moves, and the last after it has ended, ms. */
export const LEAD_MS = 700;
export const TAIL_MS = 2500;

/**
 * How long each stop of a replay is held in the video, ms: the stops of the
 * track and then the last, the finished world or the present. They go by as
 * they do on screen at that speed, but the first stands a moment before the
 * replay moves and the last a while after it.
 */
export function holds(mode: TimelineMode, stops: number, speed = 1): number[] {
  const step = STOP_MS[mode] / (speed > 0 ? speed : 1);
  const out = Array.from({ length: Math.max(0, stops) + 1 }, () => step);
  out[0] += LEAD_MS;
  out[out.length - 1] = Math.max(step, TAIL_MS);
  return out;
}

/** The name of the file: the seed, what was replayed, and the kind of video. */
export function videoName(seed: string, mode: TimelineMode, ext: string): string {
  const stem = seed.replace(/[^a-zA-Z0-9_-]+/g, '-').replace(/^-+|-+$/g, '') || 'world';
  return `${stem}-${mode}.${ext}`;
}

/** Text cut to a width, with an ellipsis where it was cut. */
export function fitText(text: string, width: number, measure: (s: string) => number): string {
  if (measure(text) <= width) return text;
  let lo = 0;
  let hi = text.length;
  while (lo < hi) {
    const mid = (lo + hi + 1) >> 1;
    if (measure(`${text.slice(0, mid).trimEnd()}…`) <= width) lo = mid;
    else hi = mid - 1;
  }
  return lo > 0 ? `${text.slice(0, lo).trimEnd()}…` : '';
}

/**
 * Writes over a frame what it shows, in its lower left corner: the world's
 * name, when the frame is, and the first things that happened then.
 */
export function drawCaption(ctx: CanvasRenderingContext2D, width: number, height: number, title: string, when: string, happened: string[] = []): void {
  const u = Math.max(11, Math.round(Math.min(width, height) / 38));
  const left = Math.round(u * 1.4);
  const room = width - 2 * left;
  ctx.save();
  ctx.setTransform(1, 0, 0, 1, 0, 0);
  ctx.textAlign = 'left';
  ctx.textBaseline = 'alphabetic';
  ctx.shadowColor = '#05080d';
  ctx.shadowBlur = u / 2.5;
  const line = (text: string, y: number, font: string, color: string) => {
    ctx.font = font;
    ctx.fillStyle = color;
    const fitted = fitText(text, room, (s) => ctx.measureText(s).width);
    // Twice, so the halo is dense enough to read over bright ground.
    ctx.fillText(fitted, left, y);
    ctx.fillText(fitted, left, y);
  };
  const family = 'system-ui, -apple-system, "Segoe UI", sans-serif';
  let y = height - Math.round(u * 1.3);
  for (const text of happened.slice(0, 3).reverse()) {
    line(text, y, `400 ${Math.round(u * 0.82)}px ${family}`, '#d9dee6');
    y -= Math.round(u * 1.15);
  }
  if (happened.length > 0) y -= Math.round(u * 0.25);
  line(when, y, `600 ${Math.round(u * 1.3)}px ${family}`, '#f4f1e8');
  y -= Math.round(u * 1.6);
  if (title) line(title, y, `500 ${Math.round(u * 0.85)}px ${family}`, '#c3cad6');
  ctx.restore();
}
