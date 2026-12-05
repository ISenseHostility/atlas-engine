// The current seed + params live in the URL's query string, so a shared link
// is a recipe, and one the server can read: it draws the planet for the
// picture a chat app shows with the link. Only values that differ from the
// defaults are written. Older links carried the recipe after a "#"; those
// still open.

export type ParamValues = Record<string, string | number>;

export function encodeRecipe(params: ParamValues, defaults: ParamValues): string {
  const out = new URLSearchParams();
  for (const key of Object.keys(defaults)) {
    if (params[key] !== undefined && params[key] !== defaults[key]) out.set(key, String(params[key]));
  }
  return out.toString();
}

/** Reads a recipe from a query string or a hash; a leading "?" or "#" is fine. */
export function decodeRecipe(text: string, defaults: ParamValues): ParamValues {
  const params: ParamValues = { ...defaults };
  const query = new URLSearchParams(text.replace(/^[?#]/, ''));
  for (const [key, value] of query) {
    if (!(key in defaults)) continue;
    if (typeof defaults[key] === 'number') {
      const n = Number(value);
      if (value.trim() !== '' && Number.isFinite(n)) params[key] = n;
    } else {
      params[key] = value;
    }
  }
  return params;
}

/** The recipe an address carries: its query string, or the hash of an older link when the query names no setting. */
export function readRecipe(search: string, hash: string, defaults: ParamValues): ParamValues {
  const inQuery = [...new URLSearchParams(search).keys()].some((key) => key in defaults);
  return decodeRecipe(inQuery ? search : hash, defaults);
}

/** The address of a recipe on this page: the path, and the query when anything differs from the defaults. */
export function recipeURL(path: string, params: ParamValues, defaults: ParamValues): string {
  const query = encodeRecipe(params, defaults);
  return query ? `${path}?${query}` : path;
}

/** A starting point from the server: settings laid over the defaults. */
export interface PresetValues {
  id: string;
  params: Record<string, string | number>;
}

/** The settings after picking a preset: the defaults, the preset's own, and the seed as it was. */
export function applyPreset(preset: PresetValues, current: ParamValues, defaults: ParamValues): ParamValues {
  const next: ParamValues = { ...defaults };
  for (const [key, value] of Object.entries(preset.params)) {
    if (key in defaults && typeof value === typeof defaults[key]) next[key] = value;
  }
  if ('seed' in current) next.seed = current.seed;
  if ('view' in current && 'view' in defaults) next.view = current.view;
  return next;
}

/** The id of the preset the settings match exactly, whatever the seed; null when they match none. */
export function presetOf(presets: PresetValues[], current: ParamValues, defaults: ParamValues): string | null {
  for (const preset of presets) {
    const want = applyPreset(preset, current, defaults);
    // What the page shows is no setting of the world: a view in the link leaves the preset as it is.
    if (Object.keys(defaults).every((key) => key === 'view' || current[key] === want[key])) return preset.id;
  }
  return null;
}
