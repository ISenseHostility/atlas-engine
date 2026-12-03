import { describe, expect, it } from 'vitest';
import { arcDeg, extend, parseStrokes, Sketch, SKETCH_W, strokesText, type Stroke } from './sculpt';

describe('the sketch', () => {
  it('writes and reads back as the server does', () => {
    const s = new Sketch();
    expect(s.text()).toBe('');
    expect(s.paint(30, 10, 20, true)).toBe(true);
    const text = s.text();
    expect(text.startsWith('s1:')).toBe(true);
    expect(Sketch.parse(text).land).toEqual(s.land);
    expect(Sketch.parse('nonsense').empty).toBe(true);
    expect(Sketch.parse('s1:zzzzzz').empty).toBe(true);
  });

  it('starts with a sea run, even when the first cell is land', () => {
    const s = new Sketch();
    s.land[0] = 1;
    expect(s.text().startsWith('s1:0.1.')).toBe(true);
  });

  it('paints a cap of the asked radius, and its share of the globe', () => {
    const s = new Sketch();
    s.paint(0, 90, 30, true);
    // A cap of 30° holds (1 - cos 30°)/2 of the sphere.
    expect(s.landFrac()).toBeCloseTo((1 - Math.cos(Math.PI / 6)) / 2, 2);
    s.paint(0, 90, 40, false);
    expect(s.empty).toBe(true);
  });

  it('copies a world and outlines its coast', () => {
    const s = new Sketch();
    s.copy((lon) => lon > 0);
    expect(s.landFrac()).toBeCloseTo(0.5, 2);
    // Two meridians of coast, 90 cells each.
    expect(s.coast().length).toBe(180);
    expect(s.land[SKETCH_W - 1]).toBe(1);
  });
});

describe('the strokes', () => {
  it('round and read back', () => {
    const strokes: Stroke[] = [{ k: 'mountains', r: 2.345, s: 3200.4, p: [[10.04, 20.06]] }];
    const text = strokesText(strokes);
    expect(text).toBe('[{"k":"mountains","r":2.3,"s":3200,"p":[[10,20.1]]}]');
    expect(parseStrokes(text)[0].k).toBe('mountains');
    expect(parseStrokes('[{"k":"bogus","p":[[0,0]]}]')).toEqual([]);
    expect(parseStrokes('{')).toEqual([]);
    expect(strokesText([])).toBe('');
  });

  it('only grow by points far enough apart', () => {
    const s: Stroke = { k: 'raise', r: 4, s: 900, p: [] };
    expect(extend(s, 0, 0)).toBe(true);
    expect(extend(s, 0.2, 0)).toBe(false);
    expect(extend(s, 2, 0)).toBe(true);
    expect(arcDeg(0, 0, 90, 0)).toBeCloseTo(90, 6);
  });
});
