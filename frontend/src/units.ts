// Metric or imperial: how the page writes heights, distances, areas,
// temperatures and rain. The world is worked out in metric and the numbers
// that come from the server stay so; this file turns them into text in the
// units the reader picked. The settings of the generator, and the pages it
// draws for print, stay metric.

export type UnitSystem = 'metric' | 'imperial';

/** The key the choice is kept under in the browser's storage. */
export const UNITS_KEY = 'atlas-engine:units';

let system: UnitSystem = 'metric';

/** Sets the units everything is written in from here on. */
export function setUnits(next: UnitSystem): void {
  system = next === 'imperial' ? 'imperial' : 'metric';
}

export const unitSystem = (): UnitSystem => system;
const imperial = (): boolean => system === 'imperial';

export const FEET_PER_METRE = 3.28084;
export const MILES_PER_KM = 0.621371;
export const SQ_MILES_PER_KM2 = 0.386102;
export const INCHES_PER_MM = 1 / 25.4;

const whole = (v: number): string => (Math.round(v) || 0).toLocaleString('en-US');
/** A number that may be small: whole from 10 up, a decimal below it, two below 1 when asked. */
const fine = (v: number, small = 1): string => (v >= 10 ? whole(v) : v.toFixed(v >= 1 ? 1 : small));
const minus = (text: string): string => text.replace('-', '−');

/** A height, a depth or a thickness given in metres: "1,234 m" or "4,049 ft". */
export function heightText(m: number): string {
  return imperial() ? `${whole(m * FEET_PER_METRE)} ft` : `${whole(m)} m`;
}

/** A few metres, to a tenth: a tide's range. "2.4 m" or "7.9 ft"; whole from ten up when round is set. */
export function metresText(m: number, round = false): string {
  const v = imperial() ? m * FEET_PER_METRE : m;
  return `${round && v >= 10 ? v.toFixed(0) : v.toFixed(1)} ${imperial() ? 'ft' : 'm'}`;
}

/** The unit distances are written in. */
export const distanceUnit = (): string => (imperial() ? 'mi' : 'km');
/** A number of km as a number of the unit distances are written in. */
export const distanceIn = (km: number): number => (imperial() ? km * MILES_PER_KM : km);

/** A distance given in km: "8.5 km", "1,240 km", or the same in miles. */
export function distanceText(km: number): string {
  const v = distanceIn(km);
  return `${v < 10 ? v.toFixed(1).replace(/\.0$/, '') : whole(v)} ${distanceUnit()}`;
}

/** A length that may be short, given in km: metres or feet below one km or a fifth of a mile. */
export function lengthText(km: number): string {
  if (imperial()) return km * MILES_PER_KM < 0.2 ? `${whole(km * 1000 * FEET_PER_METRE)} ft` : distanceText(km);
  return km < 1 ? `${whole(km * 1000)} m` : distanceText(km);
}

/** An area given in km²: "1,234 km²" or "476 sq mi". */
export function areaText(km2: number): string {
  return imperial() ? `${whole(km2 * SQ_MILES_PER_KM2)} sq mi` : `${whole(km2)} km²`;
}

/** A number of km² as a number of the unit areas are written in. */
export const areaIn = (km2: number): number => (imperial() ? km2 * SQ_MILES_PER_KM2 : km2);

/** The unit an area is counted per: "km²" or "sq mi". */
export const areaUnit = (): string => (imperial() ? 'sq mi' : 'km²');

/** People to the km², as people to the unit of area: "12 per km²" or "31 per sq mi". */
export function densityText(perKm2: number): string {
  const v = imperial() ? perKm2 / SQ_MILES_PER_KM2 : perKm2;
  return `${fine(v, 2)} per ${areaUnit()}`;
}

/** A density as a bare number in the unit of area, for a key that names the unit once. */
export function densityIn(perKm2: number): number {
  return imperial() ? perKm2 / SQ_MILES_PER_KM2 : perKm2;
}

/** A temperature given in °C, to so many decimals: "−3 °C" or "27 °F". */
export function tempText(c: number, digits = 0): string {
  const v = imperial() ? (c * 9) / 5 + 32 : c;
  const text = v.toFixed(digits);
  return `${minus(Number(text) === 0 ? text.replace('-', '') : text)} ${imperial() ? '°F' : '°C'}`;
}

/** A difference of temperature given in °C: "9 °C" or "16 °F". */
export function tempSpanText(c: number): string {
  return `${whole(imperial() ? (c * 9) / 5 : c)} ${imperial() ? '°F' : '°C'}`;
}

/** Rain given in mm: "1,000 mm" or "39 in". */
export function rainText(mm: number): string {
  if (!imperial()) return `${whole(mm)} mm`;
  const v = mm * INCHES_PER_MM;
  return `${v >= 10 || v === 0 ? whole(v) : v.toFixed(1)} in`;
}

/** The unit rain is written in. */
export const rainUnit = (): string => (imperial() ? 'in' : 'mm');

/** The flow of a river given in m³/s: "12 m³/s" or "424 cu ft/s". */
export function flowText(m3s: number): string {
  const v = imperial() ? m3s * 35.3147 : m3s;
  return `${fine(v)} ${imperial() ? 'cu ft/s' : 'm³/s'}`;
}

/** A speed given in m/s: "20 m/s" or "45 mph". */
export function speedText(ms: number): string {
  return imperial() ? `${whole(ms * 2.23694)} mph` : `${whole(ms)} m/s`;
}

/**
 * A bar for a map's scale: a round length about `target` screen pixels long
 * in the units picked, with its length in km and its label.
 */
export function roundScale(kmPerPixel: number, target = 110): { km: number; px: number; text: string } {
  const round = (want: number): number => {
    const pow = Math.pow(10, Math.floor(Math.log10(want)));
    const lead = want / pow;
    return (lead >= 5 ? 5 : lead >= 2 ? 2 : 1) * pow;
  };
  const wantKm = kmPerPixel * target;
  if (!(wantKm > 0) || !Number.isFinite(wantKm)) return { km: 0, px: 0, text: '' };
  if (!imperial()) {
    const step = round(wantKm);
    return { km: step, px: step / kmPerPixel, text: step < 1 ? `${whole(step * 1000)} m` : `${whole(step)} km` };
  }
  const wantMi = wantKm * MILES_PER_KM;
  if (wantMi >= 1) {
    const step = round(wantMi);
    return { km: step / MILES_PER_KM, px: step / MILES_PER_KM / kmPerPixel, text: `${whole(step)} mi` };
  }
  const feet = round(wantKm * 1000 * FEET_PER_METRE);
  const km = feet / FEET_PER_METRE / 1000;
  return { km, px: km / kmPerPixel, text: `${whole(feet)} ft` };
}
