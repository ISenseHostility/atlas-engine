// The lore of a world as the Codex and the country card show it: finding
// entries, and folding a long line away under its first words.

import type { LoreEntry, LoreSection } from './api/client';

/** The stages the lore is read from, the richest first: it is asked for by the key of the last one the world has. */
export const LORE_STAGES = ['trade', 'chronicle', 'faiths', 'history'] as const;

/** The key the lore of a world is asked by; null while it has no history. */
export function loreKey(keys: Record<string, string | undefined>, has: (stage: string) => boolean): string | null {
  for (const stage of LORE_STAGES) {
    const key = keys[stage];
    if (key && has(stage)) return key;
  }
  return null;
}

/** Everything an entry says, in lower case, for searching. */
export function entryText(e: LoreEntry): string {
  return [e.title, e.sub ?? '', ...(e.facts ?? []).flat(), ...(e.lines ?? [])].join(' ').toLowerCase();
}

/** The entries that say every word of what was typed and, when a country is picked, belong to it. */
export function filterEntries(entries: LoreEntry[], typed: string, country = 0): LoreEntry[] {
  const words = typed.toLowerCase().split(/\s+/).filter(Boolean);
  return entries.filter((e) => {
    if (country && e.country !== country) return false;
    if (!words.length) return true;
    const text = entryText(e);
    return words.every((w) => text.includes(w));
  });
}

/** The countries a chapter's entries belong to, each once, in the order of their ids. */
export function entryCountries(entries: LoreEntry[]): number[] {
  return [...new Set(entries.map((e) => e.country ?? 0).filter((id) => id > 0))].sort((a, b) => a - b);
}

/** A line as the card shows it: short ones whole, long ones folded away under their first sentence. */
export function foldLine(line: string, limit = 220): { head: string; rest: string } {
  if (line.length <= limit) return { head: line, rest: '' };
  const stop = line.indexOf('. ');
  if (stop > 0 && stop <= 90) return { head: line.slice(0, stop + 1), rest: line.slice(stop + 2) };
  const cut = line.lastIndexOf(' ', 80);
  return { head: `${line.slice(0, cut > 40 ? cut : 80)}…`, rest: line };
}

/** How many things a section says. */
export function sectionSize(s: LoreSection): number {
  return (s.facts?.length ?? 0) + (s.lines?.length ?? 0);
}

/** "1 entry", "12 entries", and "3 of 12 entries" when some are filtered away. */
export function countText(shown: number, all: number): string {
  const noun = all === 1 ? 'entry' : 'entries';
  return shown === all ? `${all} ${noun}` : `${shown} of ${all} ${noun}`;
}
