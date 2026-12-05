import { describe, expect, it } from 'vitest';
import { parseEdits } from './edits';
import { applyPreset, decodeRecipe, encodeRecipe, presetOf, readRecipe, recipeURL, type PresetValues } from './state';

const defaults = { seed: 'terra', landPct: 29, cratonCount: 4, axialTilt: 23.5 };

describe('the recipe in the address', () => {
  it('stores only what differs from the defaults', () => {
    expect(encodeRecipe({ ...defaults }, defaults)).toBe('');
    expect(encodeRecipe({ ...defaults, landPct: 40 }, defaults)).toBe('landPct=40');
    expect(recipeURL('/', { ...defaults }, defaults)).toBe('/');
    expect(recipeURL('/', { ...defaults, landPct: 40 }, defaults)).toBe('/?landPct=40');
  });

  it('round-trips seeds with awkward characters', () => {
    const p = { ...defaults, seed: 'héllo wörld & co=1', axialTilt: 31.5 };
    expect(decodeRecipe('?' + encodeRecipe(p, defaults), defaults)).toEqual(p);
    expect(decodeRecipe('#' + encodeRecipe(p, defaults), defaults)).toEqual(p);
  });

  it('ignores unknown keys and keeps number types', () => {
    const p = decodeRecipe('?landPct=55&bogus=1&cratonCount=abc&axialTilt=', defaults);
    expect(p).toEqual({ ...defaults, landPct: 55 });
    expect(typeof p.landPct).toBe('number');
  });

  it('carries the hand edits, which are JSON, through the address and back', () => {
    const withEdits = { ...defaults, edits: '' };
    const edits = '{"names":{"c12":"Gondor & Arnor","t9":"Minas Tirith #1","p-river-5":"Brandywine+50% = “Baranduin”"},"capitals":[{"lon":12.5,"lat":-3.25,"from":[10.1,-2]},{"lon":-170,"lat":60}]}';
    const p = { ...withEdits, seed: 'vesper', edits };
    const query = encodeRecipe(p, withEdits);
    // Nothing of the JSON is left bare in the address.
    expect(query).not.toMatch(/[{}"\[\] #]/);
    expect(decodeRecipe(`?${query}`, withEdits)).toEqual(p);
    expect(new URL(recipeURL('/', p, withEdits), 'http://localhost').searchParams.get('edits')).toBe(edits);
    expect(readRecipe(`?${query}`, '', withEdits).edits).toBe(edits);
    // No edits: nothing in the address.
    expect(encodeRecipe({ ...withEdits }, withEdits)).toBe('');
    expect(decodeRecipe('?seed=vesper', withEdits).edits).toBe('');
  });

  it('hands on edits that are broken as they came, for the reader of edits to make nothing of', () => {
    const withEdits = { ...defaults, edits: '' };
    const p = decodeRecipe('?edits=%7B%22names%22%3A%7B%22c1&landPct=40', withEdits);
    expect(p.edits).toBe('{"names":{"c1');
    expect(p.landPct).toBe(40);
    expect(parseEdits(p.edits)).toEqual({ names: {}, capitals: [], towns: [] });
    // And they travel on unchanged.
    expect(decodeRecipe(`?${encodeRecipe(p, withEdits)}`, withEdits)).toEqual(p);
  });

  it('reads the query first, and the hash of an older link otherwise', () => {
    expect(readRecipe('?landPct=55', '#landPct=70', defaults).landPct).toBe(55);
    expect(readRecipe('', '#landPct=70', defaults).landPct).toBe(70);
    // A query that names no setting, such as a tracking tag, does not hide an old link's recipe.
    expect(readRecipe('?utm_source=chat', '#seed=vesper', defaults).seed).toBe('vesper');
    expect(readRecipe('', '', defaults)).toEqual(defaults);
  });
});

describe('presets', () => {
  const presets: PresetValues[] = [
    { id: 'earth', params: {} },
    { id: 'water', params: { landPct: 8, cratonCount: 3, bogus: 1, axialTilt: 'steep' } },
  ];

  it('lay their settings over the defaults and keep the seed', () => {
    const next = applyPreset(presets[1], { ...defaults, seed: 'vesper', axialTilt: 40 }, defaults);
    // Settings the preset does not name go back to their defaults; keys that are not settings, or of the wrong type, are left out.
    expect(next).toEqual({ seed: 'vesper', landPct: 8, cratonCount: 3, axialTilt: 23.5 });
  });

  it('leave no hand edits behind, and keep the seed', () => {
    const withEdits = { ...defaults, edits: '' };
    const next = applyPreset(presets[1], { ...withEdits, seed: 'vesper', edits: '{"names":{"c12":"Gondor"}}' }, withEdits);
    expect(next.edits).toBe('');
    expect(next.seed).toBe('vesper');
  });

  it('are recognised from the settings, whatever the seed', () => {
    expect(presetOf(presets, { ...defaults, seed: 'vesper' }, defaults)).toBe('earth');
    expect(presetOf(presets, { ...defaults, landPct: 8, cratonCount: 3 }, defaults)).toBe('water');
    expect(presetOf(presets, { ...defaults, landPct: 8 }, defaults)).toBeNull();
  });

  it('take no notice of what the page shows', () => {
    // The view a link carries is no setting of the world: a preset keeps it, and is still recognised with it.
    const withView = { ...defaults, view: '' };
    const seen = { ...withView, seed: 'vesper', view: 'Ltides_D12_T750_C3' };
    expect(presetOf(presets, seen, withView)).toBe('earth');
    expect(applyPreset(presets[1], seen, withView).view).toBe('Ltides_D12_T750_C3');
    expect(recipeURL('/', seen, withView)).toBe('/?seed=vesper&view=Ltides_D12_T750_C3');
    expect(readRecipe('?seed=vesper&view=Ltides_D12_T750_C3_P12.5x-33.25', '', withView).view).toBe('Ltides_D12_T750_C3_P12.5x-33.25');
  });
});
