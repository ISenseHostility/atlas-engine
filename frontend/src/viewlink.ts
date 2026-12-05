// What a shared link says of the view beside the recipe: the layer, the
// clock's day and hour, the month, the era of the history, the card that is
// open and the spot that is pinned. It travels in the recipe's "view"
// setting, which no stage reads, as a few short words joined by "_":
//
//   Ltides_D12_T750_C3_P12.5x-33.25
//
// L the layer, D the clock's day (the first is 1), T the time of day at
// longitude 0 in thousandths (750 is six in the evening), M the month (the
// first is 1), E the era of the history (the oldest is 0), C the country
// whose card is open, S the state of the past whose card is, and P the pin's
// longitude and latitude in degrees. Free of rendering.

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
}

/** The longest a view is written; what is longer is not a view of ours. */
export const VIEW_MAX = 120;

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
    }
  }
  // A card of the past needs its era, and a card is of today or of the past, not both.
  if (out.polity !== undefined && out.era === undefined) delete out.polity;
  if (out.era !== undefined) delete out.country;
  return out;
}

const degrees = (v: number): string => String(Math.round(v * 100) / 100 || 0);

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
  if (parts.length === 0) return '';
  const last = parts.pop()!;
  return parts.length ? `${parts.join(', ')} and ${last}` : last;
}
