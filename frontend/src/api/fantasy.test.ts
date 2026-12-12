import { afterEach, describe, expect, it } from 'vitest';
import { api, fantasy, fantasyQuery, fantasyTag, readFantasyFrom } from './client';

afterEach(() => readFantasyFrom(() => ({})));

describe('what no stage reads is sent with the request', () => {
  it('is on, and unsaid of the kinds, where the recipe says nothing', () => {
    expect(fantasy()).toEqual({ monsters: true, races: true, kinds: null });
    expect(fantasyQuery()).toBe('&monsters=1&races=1');
    expect(fantasyTag()).toBe('');
  });
  it('follows the recipe as it stands', () => {
    const recipe = { monsters: 0, fantasyRaces: 1, speciesRichness: 2 } as Record<string, unknown>;
    readFantasyFrom(() => recipe);
    expect(fantasyQuery()).toBe('&monsters=0&races=1&kinds=2');
    expect(fantasyTag()).toBe('/no-monsters/x2');
    recipe.monsters = 1;
    recipe.fantasyRaces = 0;
    recipe.speciesRichness = 3.5;
    expect(fantasyQuery()).toBe('&monsters=1&races=0&kinds=3.5');
    expect(fantasyTag()).toBe('/no-races/x3.5');
    // Life made for the world is said only where there is some.
    recipe.strangeLife = 0.5;
    expect(fantasyQuery()).toBe('&monsters=1&races=0&kinds=3.5&strange=0.5');
    expect(fantasyTag()).toBe('/no-races/x3.5/s0.5');
    recipe.strangeLife = 0;
    // Peoples of the world's own stand in for those of the tales, and say nothing in a world of humans.
    recipe.madeRaces = 1;
    expect(fantasyQuery()).toBe('&monsters=1&races=0&kinds=3.5');
    recipe.fantasyRaces = 1;
    expect(fantasyQuery()).toBe('&monsters=1&races=2&kinds=3.5');
    expect(fantasyTag()).toBe('/own-races/x3.5');
    recipe.madeRaces = 0;
    recipe.fantasyRaces = 0;
    expect(fantasyQuery()).toBe('&monsters=1&races=0&kinds=3.5');
    expect(api.gazetteerURL('k1', 'md')).toBe('/api/export/gazetteer?key=k1&format=md&monsters=1&races=0&kinds=3.5');
    expect(api.regionHexKeyURL('r1', 'csv')).toBe('/api/regions/r1/hexkey?format=csv&monsters=1&races=0&kinds=3.5');
    expect(api.wildlifeLayerURL('k1', 1024)).toBe('/api/stages/k1/wildlife/layer?size=1024');
  });
});
