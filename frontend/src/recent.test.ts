import { describe, expect, it } from 'vitest';
import { agoText, parseRecent, recipeKey, RECENT_MAX, remembered, reviewed, type RecentWorld } from './recent';

const world = (seed: string, extra = '', at = 1000): RecentWorld => ({ seed, query: `?seed=${seed}${extra}`, at, note: '40 countries' });

describe('the worlds a browser remembers', () => {
  it('knows a world by its recipe, whatever the view and the order', () => {
    expect(recipeKey('?seed=a&landPct=40&view=Ltides')).toBe(recipeKey('?landPct=40&seed=a'));
    expect(recipeKey('?seed=a&landPct=40')).not.toBe(recipeKey('?seed=a&landPct=41'));
    expect(recipeKey('')).toBe('');
    expect(recipeKey('?view=Fm')).toBe('');
  });

  it('puts the newest first, each world once, and forgets the oldest', () => {
    let list: RecentWorld[] = [];
    list = remembered(list, world('a'));
    list = remembered(list, world('b'));
    list = remembered(list, world('a', '&view=Ltides', 2000));
    expect(list.map((w) => w.seed)).toEqual(['a', 'b']);
    expect(list[0]).toMatchObject({ query: '?seed=a&view=Ltides', at: 2000 });
    for (let k = 0; k < 20; k++) list = remembered(list, world(`w${k}`));
    expect(list).toHaveLength(RECENT_MAX);
    expect(list[0].seed).toBe('w19');
    expect(list.some((w) => w.seed === 'a')).toBe(false);
    // The world of the default seed has a link with no query at all.
    expect(remembered([], { seed: 'terra', query: '', at: 1, note: '' })).toHaveLength(1);
    // A link too long to keep, or one that is no query, changes nothing.
    expect(remembered(list, world('long', `&edits=${'x'.repeat(20_000)}`))).toBe(list);
    expect(remembered(list, { seed: 'x', query: 'https://elsewhere.example/', at: 1, note: '' })).toBe(list);
  });

  it('brings the view of a remembered world up to date, and only of that one', () => {
    const list = [world('a'), world('b')];
    const next = reviewed(list, '?seed=b&view=Fm_V10x20x250', 5000);
    expect(next[1]).toEqual({ seed: 'b', query: '?seed=b&view=Fm_V10x20x250', at: 5000, note: '40 countries' });
    expect(next[0]).toBe(list[0]);
    expect(reviewed(list, '?seed=c', 5000)).toEqual(list);
  });

  it('reads back what was stored, and nothing that was not', () => {
    const list = [world('a'), world('b', '&view=Ltides')];
    expect(parseRecent(JSON.stringify(list))).toEqual(list);
    expect(parseRecent(null)).toEqual([]);
    expect(parseRecent('')).toEqual([]);
    expect(parseRecent('not json')).toEqual([]);
    expect(parseRecent('{"seed":"a"}')).toEqual([]);
    const mixed = [world('a'), { seed: 'b', query: 'javascript:alert(1)', at: 1, note: '' }, { seed: 3, query: '', at: 1, note: '' }, null, 'x', { ...world('c'), at: 'now' }, { ...world('d'), extra: 'dropped' }];
    expect(parseRecent(JSON.stringify(mixed))).toEqual([world('a'), world('d')]);
    expect(parseRecent(JSON.stringify(Array.from({ length: 30 }, (_, k) => world(`w${k}`))))).toHaveLength(RECENT_MAX);
  });

  it('says how long ago', () => {
    const min = 60_000;
    const day = 24 * 60 * min;
    expect(agoText(0, 30_000)).toBe('just now');
    expect(agoText(0, min)).toBe('1 minute ago');
    expect(agoText(0, 59 * min)).toBe('59 minutes ago');
    expect(agoText(0, 60 * min)).toBe('1 hour ago');
    expect(agoText(0, 23 * 60 * min)).toBe('23 hours ago');
    expect(agoText(0, day)).toBe('yesterday');
    expect(agoText(0, 3 * day)).toBe('3 days ago');
    expect(agoText(0, 21 * day)).toBe('3 weeks ago');
    expect(agoText(0, 100 * day)).toBe('3 months ago');
    expect(agoText(0, 800 * day)).toBe('2 years ago');
    // A clock that went back is no time ago.
    expect(agoText(5000, 0)).toBe('just now');
  });
});
