// The current seed + params live in the URL hash, so a shared link is a
// recipe. Only values that differ from the defaults are written.

export type ParamValues = Record<string, string | number>;

export function encodeHash(params: ParamValues, defaults: ParamValues): string {
  const out = new URLSearchParams();
  for (const key of Object.keys(defaults)) {
    if (params[key] !== undefined && params[key] !== defaults[key]) out.set(key, String(params[key]));
  }
  return out.toString();
}

export function decodeHash(hash: string, defaults: ParamValues): ParamValues {
  const params: ParamValues = { ...defaults };
  const query = new URLSearchParams(hash.replace(/^#/, ''));
  for (const [key, value] of query) {
    if (!(key in defaults)) continue;
    if (typeof defaults[key] === 'number') {
      const n = Number(value);
      if (Number.isFinite(n)) params[key] = n;
    } else {
      params[key] = value;
    }
  }
  return params;
}
