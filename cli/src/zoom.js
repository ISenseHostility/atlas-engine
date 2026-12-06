// The regional zoom from the command line: --zoom "lon,lat,km" or the name
// of a place, worked out by the engine as the web app's zoom tool has it.

import { UsageError } from './args.js';
import { plain, slug } from './util.js';

/** The rasters a region comes in, pixels a side. */
export const ZOOM_SIZES = [512, 768, 1024];

/**
 * @typedef {{ lon?: number, lat?: number, name?: string, sizeKm?: number, size?: number }} ZoomSpec
 */

/**
 * Reads "lon,lat[,km[,pixels]]" or "Name[,km[,pixels]]".
 * @param {string} text
 * @returns {ZoomSpec}
 */
export function parseZoom(text) {
  const parts = text.split(',').map((p) => p.trim());
  const number = (p) => (p !== undefined && p !== '' && Number.isFinite(Number(p)) ? Number(p) : undefined);
  /** @type {ZoomSpec} */
  const spec = {};
  let rest;
  if (parts.length >= 2 && number(parts[0]) !== undefined && number(parts[1]) !== undefined) {
    spec.lon = number(parts[0]);
    spec.lat = number(parts[1]);
    if (spec.lon < -180 || spec.lon > 360 || spec.lat < -90 || spec.lat > 90) {
      throw new UsageError(`--zoom "${text}": the longitude runs from -180 to 180 and the latitude from -90 to 90.`);
    }
    rest = parts.slice(2);
  } else {
    if (parts[0] === '' || number(parts[0]) !== undefined) {
      throw new UsageError(`--zoom takes "lon,lat,km" or the name of a place, then the km across and the pixels a side if you like; got "${text}".`);
    }
    spec.name = parts[0];
    rest = parts.slice(1);
  }
  if (rest.length > 2) throw new UsageError(`--zoom "${text}": too many parts. It is "lon,lat,km,pixels" or "Name,km,pixels".`);
  if (rest[0] !== undefined) {
    spec.sizeKm = number(rest[0]);
    if (spec.sizeKm === undefined || spec.sizeKm <= 0) throw new UsageError(`--zoom "${text}": "${rest[0]}" is not a number of km across.`);
  }
  if (rest[1] !== undefined) {
    spec.size = number(rest[1]);
    if (!ZOOM_SIZES.includes(spec.size)) throw new UsageError(`--zoom "${text}": a region is ${ZOOM_SIZES.join(', ')} pixels a side; got "${rest[1]}".`);
  }
  return spec;
}

/**
 * Finds a place by its name among what the countries stage named: towns
 * first, then sights, the named geography, the countries themselves (their
 * capital) and the deposits. Accents and capitals do not matter.
 * @param {Record<string, any>} manifest  the countries stage's manifest
 * @param {string} name
 * @returns {{ lon: number, lat: number, name: string, what: string } | undefined}
 */
export function findPlace(manifest, name) {
  const want = plain(name);
  const lists = [
    ['capital', (manifest.countries ?? []).map((c) => ({ name: c.capital, lon: c.lon, lat: c.lat }))],
    ['city', manifest.cities ?? []],
    ['sight', manifest.sights ?? []],
    ['place', manifest.features ?? []],
    ['country', (manifest.countries ?? []).map((c) => ({ name: c.name, lon: c.lon, lat: c.lat }))],
    ['deposit', manifest.deposits ?? []],
  ];
  for (const [what, list] of lists) {
    const hit = list.find((p) => p.name && plain(p.name) === want);
    if (hit) return { lon: hit.lon, lat: hit.lat, name: hit.name, what };
  }
  return undefined;
}

/** The folder a region's files go in: the place's name, or where it lies ("12.50N-33.25E-600km"). */
export function zoomFolder(spec, region) {
  if (spec.name) return `${slug(spec.name, 'place')}-${region.sizeKm}km`;
  const side = (v, pos, neg) => `${Math.abs(v).toFixed(2)}${v < 0 ? neg : pos}`;
  return `${side(region.lat, 'N', 'S')}-${side(region.lon, 'E', 'W')}-${region.sizeKm}km`;
}
