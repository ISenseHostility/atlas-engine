import { describe, expect, it } from 'vitest';
import { drawCaption, fitText, holds, LEAD_MS, TAIL_MS, videoName, videoSize, videoType } from './record';

describe('recording the timeline', () => {
  it('takes the first kind of video the browser records', () => {
    expect(videoType(() => true)).toEqual({ mime: 'video/mp4;codecs=avc1.42E01F', ext: 'mp4' });
    expect(videoType((m) => m.startsWith('video/webm'))).toEqual({ mime: 'video/webm;codecs=vp9', ext: 'webm' });
    expect(videoType((m) => m === 'video/webm')?.ext).toBe('webm');
    expect(videoType(() => false)).toBeNull();
  });

  it('keeps the shape of the picture, with even sides no longer than asked', () => {
    expect(videoSize(1500, 900)).toEqual([1500, 900]);
    expect(videoSize(3000, 1800)).toEqual([1920, 1152]);
    expect(videoSize(1801, 3001)).toEqual([1152, 1920]);
    expect(videoSize(1001, 777)).toEqual([1000, 776]);
    expect(videoSize(0, 0)).toEqual([2, 2]);
    expect(videoSize(4000, 2000, 1280)).toEqual([1280, 640]);
  });

  it('holds every stop as the replay does, the first and the last longer', () => {
    const history = holds('history', 10);
    expect(history).toHaveLength(11);
    expect(history[0]).toBe(900 + LEAD_MS);
    expect(history[5]).toBe(900);
    expect(history[10]).toBe(TAIL_MS);
    const drift = holds('drift', 40, 2);
    expect(drift).toHaveLength(41);
    expect(drift[1]).toBe(70);
    expect(drift[40]).toBe(TAIL_MS);
    // A track of no stops is the last picture alone.
    expect(holds('history', 0)).toEqual([TAIL_MS]);
    // A slow replay holds its last stop as long as its others.
    expect(holds('history', 2, 0.25)[2]).toBe(3600);
  });

  it('names the file after the seed and what was replayed', () => {
    expect(videoName('terra', 'history', 'mp4')).toBe('terra-history.mp4');
    expect(videoName('  my world! ', 'drift', 'webm')).toBe('my-world-drift.webm');
    expect(videoName('', 'drift', 'webm')).toBe('world-drift.webm');
  });

  it('cuts text to a width', () => {
    const measure = (s: string) => s.length * 10;
    expect(fitText('short', 100, measure)).toBe('short');
    expect(fitText('a long line of text', 100, measure)).toBe('a long li…');
    expect(fitText('word then more', 60, measure)).toBe('word…');
    expect(fitText('anything', 5, measure)).toBe('');
  });

  it('writes the name, the time and what happened into the corner of a frame', () => {
    const drawn: { text: string; x: number; y: number; font: string }[] = [];
    const pen = {
      font: '',
      save() {},
      restore() {},
      setTransform() {},
      measureText: (s: string) => ({ width: s.length * 8 }),
      fillText(text: string, x: number, y: number) {
        drawn.push({ text, x, y, font: pen.font });
      },
    };
    const ctx = pen as unknown as CanvasRenderingContext2D;
    drawCaption(ctx, 1920, 1080, 'terra', '500 years ago · 31 states', ['Benos fell to Feklos', 'A plague in Velm', 'Third', 'Fourth']);
    const texts = [...new Set(drawn.map((d) => d.text))];
    expect(texts).toEqual(['Third', 'A plague in Velm', 'Benos fell to Feklos', '500 years ago · 31 states', 'terra']);
    // Read from the top: the name, the time, then what happened in its order.
    const ys = (t: string) => drawn.find((d) => d.text === t)!.y;
    expect(ys('terra')).toBeLessThan(ys('500 years ago · 31 states'));
    expect(ys('500 years ago · 31 states')).toBeLessThan(ys('Benos fell to Feklos'));
    expect(ys('Benos fell to Feklos')).toBeLessThan(ys('A plague in Velm'));
    expect(ys('Third')).toBeLessThan(1080);
    // Each line is drawn twice, for its halo.
    expect(drawn).toHaveLength(10);
  });
});
