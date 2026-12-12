// The writing of a world: a name set in the script of the people who bear
// it. The server draws the signs of each script, one to a letter; this file
// puts them in a row, as the server does on a page of the atlas. Free of
// the DOM, so it can be tested.

import type { Script } from './api/client';

/** The height of a sign in the units its path is drawn in, where the server does not say. */
export const SCRIPT_EM = 100;
/** The width of the gap between two words, beside a sign's. */
const GAP = 0.6;

/** The letters with marks that names use, each with the bare letter a script has a sign for. */
const PLAIN: Record<string, string> = { ð: 'd', þ: 't', ß: 's', ł: 'l', ø: 'o', ı: 'i' };

/**
 * A text as the signs to write it with: 0 to 25, and -1 for a gap between
 * words. What a script has no sign for is a gap; two running are one, and
 * none stands at either end.
 */
export function scriptLetters(text: string): number[] {
  const out: number[] = [];
  const bare = text
    .toLowerCase()
    .normalize('NFD')
    .replace(/[\u0300-\u036f]/g, '');
  for (const ch of bare) {
    const c = PLAIN[ch] ?? ch;
    if (c >= 'a' && c <= 'z' && c.length === 1) out.push(c.charCodeAt(0) - 97);
    else if (out.length > 0 && out[out.length - 1] >= 0) out.push(-1);
  }
  while (out.length > 0 && out[out.length - 1] < 0) out.pop();
  return out;
}

/** How wide a text comes out with signs of a height. */
export function scriptWidth(script: Pick<Script, 'advance'>, text: string, height: number, em = SCRIPT_EM): number {
  let wide = 0;
  for (const l of scriptLetters(text)) wide += l < 0 ? GAP * script.advance : script.advance;
  return (wide * height) / em;
}

const num = (v: number): string => String(Math.round(v * 100) / 100);

/**
 * A text in a script as an SVG picture, its signs `height` pixels high, in
 * the colour of the text around it. '' for a text with no letter in it.
 */
export function scriptSVG(script: Script, text: string, height: number, em = SCRIPT_EM): string {
  const letters = scriptLetters(text);
  if (letters.length === 0) return '';
  if (script.direction === 'rtl') letters.reverse();
  const pad = script.stroke;
  let wide = 0;
  const signs: string[] = [];
  for (const l of letters) {
    if (l < 0) {
      wide += GAP * script.advance;
      continue;
    }
    const glyph = script.glyphs[l];
    if (glyph) signs.push(`<path transform="translate(${num(wide)} 0)" d="${glyph.path}"/>`);
    wide += script.advance;
  }
  const k = height / em;
  return (
    `<svg xmlns="http://www.w3.org/2000/svg" viewBox="${num(-pad)} ${num(-pad)} ${num(wide + 2 * pad)} ${num(em + 2 * pad)}" width="${num((wide + 2 * pad) * k)}" height="${num((em + 2 * pad) * k)}" role="img">` +
    `<g fill="none" stroke="currentColor" stroke-width="${num(script.stroke)}" stroke-linecap="round" stroke-linejoin="round">${signs.join('')}</g></svg>`
  );
}

/** The script a culture writes in; undefined where the world has none for it. */
export const scriptOf = (scripts: Script[] | null | undefined, culture: number): Script | undefined => scripts?.find((s) => s.cultures.includes(culture));

const STYLE_WORD: Record<string, string> = { runes: 'Runes', round: 'A rounded hand', seal: 'A seal script', notch: 'A notch script', hanging: 'A line script' };

/** A script in a line, for a card: "Yesaimian runes · written right to left". */
export function scriptLine(script: Script): string {
  return `${script.name}${script.direction === 'rtl' ? ' · written right to left' : ''}`;
}

/** What a tooltip says of a script. */
export const scriptNote = (script: Script): string => `${STYLE_WORD[script.style] ?? 'A script'} of the ${script.family} family of languages. ${script.note}`;
