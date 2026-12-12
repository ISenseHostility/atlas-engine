// The night sky from the command line: --sky "Town" or "Town,day,hour", the
// chart the web app draws of the stars over a town, named as its people
// name them.

import { UsageError } from './args.js';
import { plain, slug } from './util.js';

/**
 * @typedef {{ name: string, day: number, hour: number }} SkySpec
 */

/**
 * Reads "Town[,day[,hour]]": the day counted from the spring equinox of the
 * north, and the hour there by the star, 0 to 24. Without them it is
 * midnight on the equinox.
 * @param {string} text
 * @returns {SkySpec}
 */
export function parseSky(text) {
  const parts = text.split(',').map((p) => p.trim());
  const number = (p) => (p !== '' && Number.isFinite(Number(p)) ? Number(p) : undefined);
  if (parts[0] === '' || number(parts[0]) !== undefined) {
    throw new UsageError(`--sky takes the name of a town, then the day of the year and the hour there if you like ("Monora,120,22"); got "${text}".`);
  }
  if (parts.length > 3) throw new UsageError(`--sky "${text}": too many parts. It is "Town,day,hour".`);
  const spec = { name: parts[0], day: 0, hour: 0 };
  if (parts[1] !== undefined) {
    const day = number(parts[1]);
    if (day === undefined || day < 0) throw new UsageError(`--sky "${text}": "${parts[1]}" is not a day, counted from 0 at the spring equinox of the north.`);
    spec.day = day;
  }
  if (parts[2] !== undefined) {
    const hour = number(parts[2]);
    if (hour === undefined || hour < 0 || hour > 24) throw new UsageError(`--sky "${text}": the hour runs from 0 to 24, midnight being 0; got "${parts[2]}".`);
    spec.hour = hour;
  }
  return spec;
}

/**
 * Finds a town by its name: where it lies, and the people whose sky it is,
 * those of the country it stands in. Capitals first, then the other towns.
 * @param {Record<string, any>} manifest  the countries stage's manifest
 * @param {string} name
 * @returns {{ name: string, lat: number, culture: number } | undefined}
 */
export function skyTown(manifest, name) {
  const want = plain(name);
  const countries = manifest.countries ?? [];
  const capital = countries.find((c) => c.capital && plain(c.capital) === want);
  if (capital) return { name: capital.capital, lat: capital.lat, culture: capital.culture ?? 0 };
  const city = (manifest.cities ?? []).find((c) => c.name && plain(c.name) === want);
  if (!city) return undefined;
  return { name: city.name, lat: city.lat, culture: countries.find((c) => c.id === city.country)?.culture ?? 0 };
}

/** The file a chart is written as: "sky/monora.svg", or with its day and hour, "sky/monora-day120-22h.svg". */
export function skyFile(spec) {
  const when = spec.day === 0 && spec.hour === 0 ? '' : `-day${String(spec.day).replace('.', '_')}-${String(spec.hour).replace('.', '_')}h`;
  return `sky/${slug(spec.name, 'town')}${when}.svg`;
}
