// The worlds this browser has made lately, so that closing the tab does not
// lose them: each as the link that opens it again. The list lives in the
// browser's own storage and goes nowhere else; this file keeps it in order
// and reads it back with suspicion. Free of the page.

/** A world that was generated here: its seed, the link that opens it, when, and a few words on it. */
export interface RecentWorld {
  seed: string;
  /** The query of its link: '' or '?…', the recipe and the view. */
  query: string;
  /** When it was last generated or looked at, ms since 1970. */
  at: number;
  /** A few words on it: how many countries it has. */
  note: string;
}

/** How many worlds are remembered. */
export const RECENT_MAX = 12;
/** The key the list is kept under. */
export const RECENT_KEY = 'atlas-engine:recent-worlds';
/** The longest link that is remembered: a world sculpted by hand can have a longer one, and is left out. */
const QUERY_MAX = 16_000;

/** What makes two links the same world: everything but the view, whatever the order. */
export function recipeKey(query: string): string {
  const params = new URLSearchParams(query);
  params.delete('view');
  return [...params.entries()]
    .map(([k, v]) => `${k}=${v}`)
    .sort()
    .join('&');
}

const isWorld = (v: unknown): v is RecentWorld => {
  if (typeof v !== 'object' || v === null) return false;
  const w = v as Record<string, unknown>;
  return (
    typeof w.seed === 'string' &&
    w.seed.length <= 200 &&
    typeof w.query === 'string' &&
    (w.query === '' || w.query.startsWith('?')) &&
    w.query.length <= QUERY_MAX &&
    typeof w.at === 'number' &&
    Number.isFinite(w.at) &&
    typeof w.note === 'string' &&
    w.note.length <= 200
  );
};

/** Reads the list as it was stored. What is not a list of worlds is no list; what is not a world is left out. */
export function parseRecent(text: string | null | undefined): RecentWorld[] {
  if (!text) return [];
  try {
    const data: unknown = JSON.parse(text);
    if (!Array.isArray(data)) return [];
    return data
      .filter(isWorld)
      .map(({ seed, query, at, note }) => ({ seed, query, at, note }))
      .slice(0, RECENT_MAX);
  } catch {
    return [];
  }
}

/**
 * The list with a world put first. A world that is there already, whatever
 * its view was, is replaced; the oldest fall off the end. A world whose link
 * is too long to keep leaves the list as it was.
 */
export function remembered(list: RecentWorld[], world: RecentWorld): RecentWorld[] {
  if (!isWorld(world)) return list;
  const key = recipeKey(world.query);
  return [world, ...list.filter((w) => recipeKey(w.query) !== key)].slice(0, RECENT_MAX);
}

/** The list with the view of one of its worlds brought up to date; unchanged when the world is not in it. */
export function reviewed(list: RecentWorld[], query: string, at: number): RecentWorld[] {
  const key = recipeKey(query);
  return list.map((w) => (recipeKey(w.query) === key && query.length <= QUERY_MAX ? { ...w, query, at } : w));
}

/** How long ago, in words: "just now", "5 minutes ago", "yesterday", "3 weeks ago". */
export function agoText(at: number, now: number): string {
  const minutes = Math.floor((now - at) / 60_000);
  if (minutes < 1) return 'just now';
  const some = (n: number, unit: string) => `${n} ${unit}${n === 1 ? '' : 's'} ago`;
  if (minutes < 60) return some(minutes, 'minute');
  const hours = Math.floor(minutes / 60);
  if (hours < 24) return some(hours, 'hour');
  const days = Math.floor(hours / 24);
  if (days === 1) return 'yesterday';
  if (days < 14) return some(days, 'day');
  if (days < 60) return some(Math.floor(days / 7), 'week');
  if (days < 730) return some(Math.floor(days / 30.44), 'month');
  return some(Math.floor(days / 365.25), 'year');
}
