// Peoples and their languages: the families the cultures belong to, who
// branched from whom, and what a name means. Free of rendering, so it can be
// tested.

import type { CultureRow, FamilyRow, Word } from './api/client';
import { formatWhole } from './ui/probe';

/** A name's meaning as it is written beside the name: “black water”. Nothing for a name that is only a sound. */
export const meaningText = (meaning: string | undefined): string => (meaning ? `“${meaning}”` : '');

/** " · “black water”" after a name's other details, or nothing. */
export const andMeaning = (meaning: string | undefined): string => (meaning ? ` · ${meaningText(meaning)}` : '');

/** The family a culture belongs to, or undefined on a server that has none. */
export function familyOf(culture: CultureRow | undefined, families: FamilyRow[] = []): FamilyRow | undefined {
  return culture?.family ? families.find((f) => f.id === culture.family) : undefined;
}

/** The cultures in the order a key lists them: family by family, each from its homeland outward. Cultures no family lists come last. */
export function byFamily(cultures: CultureRow[], families: FamilyRow[] = []): CultureRow[] {
  const byId = new Map(cultures.map((c) => [c.id, c]));
  const out: CultureRow[] = [];
  const seen = new Set<number>();
  for (const f of families) {
    for (const id of f.cultures) {
      const c = byId.get(id);
      if (c && !seen.has(id)) {
        seen.add(id);
        out.push(c);
      }
    }
  }
  for (const c of cultures) if (!seen.has(c.id)) out.push(c);
  return out;
}

/** One line on where a language comes from: "Arnic family · branched from Flokan 2,800 years ago". '' when nothing is known. */
export function languageOrigin(culture: CultureRow, cultures: CultureRow[], families: FamilyRow[] = []): string {
  const family = familyOf(culture, families);
  if (!family) return '';
  const alone = family.cultures.length <= 1;
  const parent = culture.parent ? cultures.find((c) => c.id === culture.parent) : undefined;
  let text = alone ? `${family.name} family, of which it is the only language` : `${family.name} family`;
  if (parent) text += ` · branched from ${parent.name}${culture.splitYearsAgo ? ` ${formatWhole(culture.splitYearsAgo)} years ago` : ''}`;
  else if (!alone) text += ' · its homeland';
  return text;
}

/** A people moving from the hearth of the culture it branched from to its own. Degrees. */
export interface Migration {
  from: { lon: number; lat: number };
  to: { lon: number; lat: number };
  /** The culture that moved, for its colour. */
  culture: number;
  yearsAgo: number;
}

/** Every branching as a journey between two hearths, the oldest first. */
export function migrations(cultures: CultureRow[]): Migration[] {
  const byId = new Map(cultures.map((c) => [c.id, c]));
  const out: Migration[] = [];
  for (const c of cultures) {
    const parent = c.parent ? byId.get(c.parent) : undefined;
    if (!parent || c.lon === undefined || c.lat === undefined || parent.lon === undefined || parent.lat === undefined) continue;
    out.push({ from: { lon: parent.lon, lat: parent.lat }, to: { lon: c.lon, lat: c.lat }, culture: c.id, yearsAgo: c.splitYearsAgo ?? 0 });
  }
  return out.sort((a, b) => b.yearsAgo - a.yearsAgo);
}

/** A language's words as "root: idea" pairs, at most count of them, the ones a map's names use most first. */
export function glossaryLines(words: Word[] | undefined, count = 16): string[] {
  if (!words?.length) return [];
  const first = ['water', 'sea', 'river', 'mountain', 'town', 'ford', 'haven', 'island', 'great', 'black', 'white', 'red', 'new', 'old', 'high', 'holy'];
  const byIdea = new Map(words.map((w) => [w.means, w]));
  const picked: Word[] = [];
  for (const idea of first) {
    const w = byIdea.get(idea);
    if (w) picked.push(w);
  }
  for (const w of words) if (!picked.includes(w)) picked.push(w);
  return picked.slice(0, count).map((w) => `${w.root} ${w.means}`);
}

/** The same idea in every language of a family, to show how alike they are: "kar · gar · khar". */
export function cognates(idea: string, family: FamilyRow, glossaries: Word[][] = []): string {
  const roots: string[] = [];
  for (const id of family.cultures) {
    const root = glossaries[id - 1]?.find((w) => w.means === idea)?.root;
    if (root) roots.push(root);
  }
  return roots.join(' · ');
}
