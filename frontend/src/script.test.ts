import { describe, expect, it } from 'vitest';
import type { Script } from './api/client';
import { scriptLetters, scriptLine, scriptNote, scriptOf, scriptSVG, scriptWidth } from './script';

const script = (over: Partial<Script> = {}): Script => ({
  id: 1,
  name: 'Velmish runes',
  family: 'Velmish',
  style: 'runes',
  direction: 'ltr',
  advance: 70,
  stroke: 8,
  cultures: [1, 3],
  glyphs: Array.from({ length: 26 }, (_, i) => ({ latin: String.fromCharCode(97 + i), path: `M0 0L${i} 90` })),
  note: 'Written left to right in signs of a few straight strokes.',
  ...over,
});

describe('a name in a script', () => {
  it('reads a text as signs and gaps', () => {
    expect(scriptLetters('Ab c')).toEqual([0, 1, -1, 2]);
    expect(scriptLetters('Sán-Tö  Ré!')).toEqual(scriptLetters('san to re'));
    expect(scriptLetters('…')).toEqual([]);
    expect(scriptLetters(' a ')).toEqual([0]);
  });

  it('measures it', () => {
    expect(scriptWidth(script(), 'ab', 50)).toBe(70);
    expect(scriptWidth(script(), 'a b', 100)).toBeCloseTo(70 + 42 + 70);
    expect(scriptWidth(script(), '', 100)).toBe(0);
  });

  it('draws a sign for each letter, in the colour of the text', () => {
    const svg = scriptSVG(script(), 'Ab c', 20);
    expect(svg.match(/<path /g)).toHaveLength(3);
    expect(svg).toContain('stroke="currentColor"');
    expect(svg).toContain('d="M0 0L0 90"');
    expect(svg.indexOf('L0 90')).toBeLessThan(svg.indexOf('L2 90'));
    expect(scriptSVG(script(), '123', 20)).toBe('');
  });

  it('writes from the right where the script does', () => {
    const svg = scriptSVG(script({ direction: 'rtl' }), 'ab', 20);
    expect(svg.indexOf('L1 90')).toBeLessThan(svg.indexOf('L0 90'));
  });

  it('finds the script of a culture and says it', () => {
    const all = [script(), script({ id: 2, name: 'Oshan hand', cultures: [2], direction: 'rtl', style: 'round', family: 'Oshan' })];
    expect(scriptOf(all, 3)?.name).toBe('Velmish runes');
    expect(scriptOf(all, 9)).toBeUndefined();
    expect(scriptOf(null, 1)).toBeUndefined();
    expect(scriptLine(all[1])).toBe('Oshan hand · written right to left');
    expect(scriptNote(all[0])).toBe('Runes of the Velmish family of languages. Written left to right in signs of a few straight strokes.');
  });
});
