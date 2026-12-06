// What a shared link says of the view beside the recipe: the layer, the
// clock's day and hour, the month, the era of the history, the card that is
// open, the spot that is pinned, whether the world is shown as a globe or
// flat, which overlays are on and where the camera stands. It travels in the
// recipe's "view" setting, which no stage reads, as a few short words joined
// by "_":
//
//   Ltides_D12_T750_C3_P12.5x-33.25_Fm_Obnrs_V12.5x-33.2x240
//
// L the layer, D the clock's day (the first is 1), T the time of day at
// longitude 0 in thousandths (750 is six in the evening), M the month (the
// first is 1), E the era of the history (the oldest is 0), C the country
// whose card is open, S the state of the past whose card is, and P the pin's
// longitude and latitude in degrees. F is the flat map and its projection
// (e, m or r; a globe without it), O the overlays that are on, a letter each
// (see OVERLAYS; without it they are as a page opens with), and V the
// camera: the longitude and latitude in the middle of the view and how near
// it is, in hundredths (see LinkedView.camera). Free of rendering.

/** The projections of the flat map, by the letter a link names them with. */
export const PROJECTIONS = { e: 'equirect', m: 'mollweide', r: 'robinson' } as const;
export type FlatProjection = (typeof PROJECTIONS)[keyof typeof PROJECTIONS];

/** The switches a link carries, by their letter, in the order they are written. */
export const OVERLAYS = {
  b: 'borders',
  c: 'clouds',
  d: 'roads',
  g: 'graticule',
  k: 'night',
  l: 'lanes',
  m: 'deposits',
  n: 'names',
  r: 'rivers',
  s: 'sights',
  t: 'trade',
  u: 'currents',
  w: 'flow',
} as const;
export type OverlayKey = (typeof OVERLAYS)[keyof typeof OVERLAYS];
export type OverlaySwitches = Record<OverlayKey, boolean>;

/** The letters of the switches that are on. */
export function overlayLetters(on: OverlaySwitches): string {
  return (Object.keys(OVERLAYS) as (keyof typeof OVERLAYS)[]).filter((letter) => on[OVERLAYS[letter]]).join('');
}

/** The switches as a link's letters set them: on for each letter there, off for the rest. */
export function overlaySwitches(letters: string): OverlaySwitches {
  const out = {} as OverlaySwitches;
  for (const letter of Object.keys(OVERLAYS) as (keyof typeof OVERLAYS)[]) out[OVERLAYS[letter]] = letters.includes(letter);
  return out;
}

export interface LinkedView {
  layer?: string;
  /** The clock's day, counted from 0. */
  day?: number;
  /** The time of day at longitude 0, 0 at midnight and 0.5 at noon. With it the night side is on. */
  clock?: number;
  /** The month drawn, from 0. */
  month?: number;
  /** The era of the history the timeline stands on, from 0 at the oldest. */
  era?: number;
  /** The id of the country whose card is open. */
  country?: number;
  /** The polity whose card is open in an era of the past. */
  polity?: number;
  /** The pinned spot: longitude and latitude in degrees. */
  pin?: [number, number];
  /** The flat map, in this projection; a globe when left out. */
  flat?: FlatProjection;
  /** The letters of the overlays that are on; as a page opens when left out. */
  overlays?: string;
  /**
   * Where the camera stands: the longitude and latitude in the middle of the
   * view, in degrees, and how near it is, in hundredths. On the globe that is
   * the camera's distance against the one the whole planet fits at (100 is
   * the whole planet, 50 half as far); on the flat map it is the zoom (100
   * is the whole world, 400 four times as large).
   */
  camera?: [number, number, number];
}

/** The longest a view is written; what is longer is not a view of ours. */
export const VIEW_MAX = 200;

const whole = (text: string, min: number, max: number): number | undefined => {
  if (!/^\d{1,6}$/.test(text)) return undefined;
  const n = Number(text);
  return n >= min && n <= max ? n : undefined;
};

/** Reads a view. What is not understood is left out, so a link from a newer page still opens. */
export function parseView(text: unknown): LinkedView {
  const out: LinkedView = {};
  if (typeof text !== 'string' || text.length > VIEW_MAX) return out;
  for (const word of text.split('_')) {
    const rest = word.slice(1);
    switch (word[0]) {
      case 'L':
        if (/^[a-z][a-zA-Z]{1,23}$/.test(rest)) out.layer = rest;
        break;
      case 'D': {
        const n = whole(rest, 1, 100000);
        if (n !== undefined) out.day = n - 1;
        break;
      }
      case 'T': {
        const n = whole(rest, 0, 999);
        if (n !== undefined) out.clock = n / 1000;
        break;
      }
      case 'M': {
        const n = whole(rest, 1, 12);
        if (n !== undefined) out.month = n - 1;
        break;
      }
      case 'E': {
        const n = whole(rest, 0, 9999);
        if (n !== undefined) out.era = n;
        break;
      }
      case 'C': {
        const n = whole(rest, 1, 254);
        if (n !== undefined) out.country = n;
        break;
      }
      case 'S': {
        const n = whole(rest, 1, 99999);
        if (n !== undefined) out.polity = n;
        break;
      }
      case 'P': {
        const m = /^(-?\d{1,3}(?:\.\d{1,2})?)x(-?\d{1,2}(?:\.\d{1,2})?)$/.exec(rest);
        if (m && Math.abs(Number(m[1])) <= 180 && Math.abs(Number(m[2])) <= 90) out.pin = [Number(m[1]), Number(m[2])];
        break;
      }
      case 'F':
        if (rest in PROJECTIONS) out.flat = PROJECTIONS[rest as keyof typeof PROJECTIONS];
        break;
      case 'O':
        // Each letter once, in order, and none that is not a switch: what viewText writes.
        if (rest === overlayLetters(overlaySwitches(rest))) out.overlays = rest;
        break;
      case 'V': {
        const m = /^(-?\d{1,3}(?:\.\d)?)x(-?\d{1,2}(?:\.\d)?)x(\d{1,4})$/.exec(rest);
        if (m && Math.abs(Number(m[1])) <= 180 && Math.abs(Number(m[2])) <= 90 && Number(m[3]) >= 1 && Number(m[3]) <= 2400) out.camera = [Number(m[1]), Number(m[2]), Number(m[3])];
        break;
      }
    }
  }
  // A card of the past needs its era, and a card is of today or of the past, not both.
  if (out.polity !== undefined && out.era === undefined) delete out.polity;
  if (out.era !== undefined) delete out.country;
  return out;
}

const degrees = (v: number): string => String(Math.round(v * 100) / 100 || 0);
const tenths = (v: number): string => String(Math.round(v * 10) / 10 || 0);

/** Writes a view; '' for one that says nothing. Reading it back gives the same view. */
export function viewText(v: LinkedView): string {
  const words: string[] = [];
  if (v.layer) words.push(`L${v.layer}`);
  if (v.clock !== undefined) {
    words.push(`D${Math.max(0, Math.round(v.day ?? 0)) + 1}`);
    words.push(`T${Math.min(999, Math.max(0, Math.round((((v.clock % 1) + 1) % 1) * 1000)))}`);
  } else if (v.day) {
    words.push(`D${Math.round(v.day) + 1}`);
  }
  if (v.month !== undefined) words.push(`M${v.month + 1}`);
  if (v.era !== undefined) {
    words.push(`E${v.era}`);
    if (v.polity !== undefined) words.push(`S${v.polity}`);
  } else if (v.country !== undefined) {
    words.push(`C${v.country}`);
  }
  if (v.pin) words.push(`P${degrees(v.pin[0])}x${degrees(v.pin[1])}`);
  if (v.flat) words.push(`F${v.flat[0]}`);
  if (v.overlays !== undefined) words.push(`O${v.overlays}`);
  if (v.camera) words.push(`V${tenths(v.camera[0])}x${tenths(v.camera[1])}x${Math.round(v.camera[2])}`);
  const text = words.join('_');
  return text.length > VIEW_MAX ? '' : text;
}

/** What the page shows, as far as a link carries it. */
export interface ViewNow {
  layer: string;
  /** The layer a page starts on: it is not written. */
  defaultLayer: string;
  night: boolean;
  /** The clock, or null while the star follows the view. */
  clock: number | null;
  clockDay: number;
  month: number | null;
  /** The era of the history shown, or null at the present. */
  era: number | null;
  country: number | null;
  polity: number | null;
  /** The pin, in degrees. */
  pin: [number, number] | null;
  /** The projection of the flat map, or null for the globe. */
  flat?: FlatProjection | null;
  /** The switches as they stand, and as a page opens with them. */
  overlays?: OverlaySwitches;
  defaultOverlays?: OverlaySwitches;
  /** The camera as LinkedView.camera has it, or null where a page opens with it. */
  camera?: [number, number, number] | null;
}

/** The view to write for what the page shows: only what differs from a page just opened. */
export function linkedViewOf(now: ViewNow): LinkedView {
  const v: LinkedView = {};
  if (now.layer !== now.defaultLayer) v.layer = now.layer;
  if (now.night && now.clock !== null) {
    v.clock = now.clock;
    v.day = now.clockDay;
  }
  if (now.month !== null) v.month = now.month;
  if (now.era !== null) {
    v.era = now.era;
    if (now.polity !== null) v.polity = now.polity;
  } else if (now.country !== null) {
    v.country = now.country;
  }
  if (now.pin) v.pin = now.pin;
  if (now.flat) v.flat = now.flat;
  if (now.overlays && now.defaultOverlays) {
    const letters = overlayLetters(now.overlays);
    if (letters !== overlayLetters(now.defaultOverlays)) v.overlays = letters;
  }
  if (now.camera) v.camera = [Math.round(now.camera[0] * 10) / 10 || 0, Math.round(now.camera[1] * 10) / 10 || 0, Math.round(now.camera[2])];
  return v;
}

/** What a link's view asks for, in words, for the status line; '' when it asks for nothing. */
export function describeView(v: LinkedView, layerName: (id: string) => string | undefined, dayHours = 24): string {
  const parts: string[] = [];
  const layer = v.layer ? layerName(v.layer) : undefined;
  if (layer) parts.push(`the ${layer} layer`);
  if (v.clock !== undefined) {
    const minutes = Math.round(v.clock * dayHours * 60);
    parts.push(`day ${(v.day ?? 0) + 1} at ${Math.floor(minutes / 60)}:${String(minutes % 60).padStart(2, '0')}`);
  }
  if (v.era !== undefined) parts.push('an era of the history');
  if (v.country !== undefined || v.polity !== undefined) parts.push('an open card');
  if (v.pin) parts.push('a pinned spot');
  if (v.flat) parts.push('the flat map');
  if (v.overlays !== undefined) parts.push('its overlays');
  if (v.camera) parts.push('where the view stood');
  if (parts.length === 0) return '';
  const last = parts.pop()!;
  return parts.length ? `${parts.join(', ')} and ${last}` : last;
}
