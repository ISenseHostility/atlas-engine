// REST + WebSocket client for the Go server. The browser never computes
// simulation data: it asks for textures by stage key and shades them.

export interface ParamSpec {
  key: string;
  label: string;
  stage: string;
  kind: 'text' | 'int' | 'number';
  min: number;
  max: number;
  step: number;
  default: string | number;
  advanced?: boolean;
  hint?: string;
}

export type Params = Record<string, string | number | unknown>;

export interface Schema {
  params: ParamSpec[];
  defaults: Params;
  stages: string[];
  final: string;
  engine: string;
  arch: string;
}

export interface Plan {
  params: Params;
  order: string[];
  keys: Record<string, string>;
  cached: Record<string, boolean>;
}

export interface LayerInfo {
  name: string;
  format: 'gray16' | 'gray8' | 'rgb8';
  min: number;
  max: number;
  unit?: string;
  categorical?: boolean;
  log?: boolean;
  level: number;
}

export interface PlateRow {
  id: number;
  continental: boolean;
  alive: boolean;
  cells: number;
  lon: number;
  lat: number;
  velEast: number;
  velNorth: number;
  speedCmYr: number;
}

export interface BiomeDef {
  id: number;
  name: string;
  color: string;
}

export interface CountryRow {
  id: number;
  name: string;
  /** The capital's name. */
  capital: string;
  /** Where the country's name stands: deep inside it, degrees. */
  labelLon: number;
  labelLat: number;
  /** The capital's position, degrees. */
  lon: number;
  lat: number;
  areaKm2: number;
  /** Area-weighted mean habitability, 0 to 1. */
  habitability: number;
  /** Colour index; land neighbours never share one. */
  color: number;
  /** People in the country, and in its capital. */
  population: number;
  capitalPopulation: number;
  /** The id of the culture whose language the country speaks, 0 for none. */
  culture: number;
}

/** A people with a language of its own; several countries may share one. */
export interface CultureRow {
  id: number;
  name: string;
  areaKm2: number;
  speakers: number;
}

export type SightKind = 'peak' | 'volcano' | 'trench' | 'waterfall' | 'canyon' | 'strait' | 'pass' | 'delta' | 'lake';

/** A notable natural place, pinned on the map. */
export interface SightRow {
  kind: SightKind;
  name: string;
  lon: number;
  lat: number;
  /** One line: its figure and what makes it notable. */
  note: string;
  /** The greatest of its kind: shown from far out. */
  major: boolean;
}

/** A settlement other than a capital. */
export interface CityRow {
  name: string;
  lon: number;
  lat: number;
  /** The id of the country it lies in, 0 for none. */
  country: number;
  /** People in the city itself. */
  population: number;
}

export type PlaceKind = 'ocean' | 'sea' | 'lake' | 'river' | 'range' | 'desert' | 'island' | 'continent';

/** A named piece of geography. */
export interface FeatureRow {
  kind: PlaceKind;
  name: string;
  lon: number;
  lat: number;
  /** Area in km², or for a river its length in km. */
  size: number;
}

/** One Köppen climate class. */
export interface KoppenClass {
  id: number;
  code: string;
  name: string;
  color: string;
}

/** One stretch of road: lon°, lat° per vertex. */
export interface Road {
  points: [number, number][];
}

export interface Manifest {
  stage: string;
  key: string;
  level: number;
  layers: LayerInfo[];
  seaLevel?: number;
  normalExaggeration: number;
  plates?: PlateRow[];
  frames?: { count: number; width: number; myr: number[]; seaLevel: number[]; layers: string[] };
  stats?: Record<string, unknown>;
  biomes?: BiomeDef[];
  countries?: CountryRow[];
  cities?: CityRow[];
  features?: FeatureRow[];
  cultures?: CultureRow[];
  sights?: SightRow[];
  koppen?: KoppenClass[];
}

export interface JobEvent {
  type: 'queued' | 'started' | 'cached' | 'progress' | 'frame' | 'done' | 'error' | 'cancelled' | 'finished';
  stage?: string;
  key?: string;
  frac: number;
  msg?: string;
  n: number;
  myr: number;
  error?: string;
}

export interface River {
  order: number;
  points: [number, number, number][];
}

export interface ImportResult {
  kind: 'full' | 'recipe';
  params: Params;
  plan: Plan;
  warning?: string;
}

async function unwrap<T>(resp: Response): Promise<T> {
  if (!resp.ok) {
    let message = `The server answered ${resp.status}.`;
    try {
      const body = await resp.json();
      if (body?.error) message = body.error;
    } catch {
      // not JSON: keep the status message
    }
    throw new Error(message);
  }
  return resp.json() as Promise<T>;
}

function post<T>(path: string, body: unknown): Promise<T> {
  return fetch(path, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
  }).then((r) => unwrap<T>(r));
}

export const api = {
  schema: () => fetch('/api/schema').then((r) => unwrap<Schema>(r)),
  plan: (params: Params) => post<Plan>('/api/plan', params),
  startJob: (params: Params, through: string) =>
    post<{ jobId: string; keys: Record<string, string>; params: Params }>('/api/jobs', { ...params, through }),
  cancel: (jobId: string) => fetch(`/api/jobs/${jobId}`, { method: 'DELETE' }),
  manifest: (key: string) => fetch(`/api/stages/${key}/manifest`).then((r) => unwrap<Manifest>(r)),
  rivers: (key: string) => fetch(`/api/stages/${key}/rivers`).then((r) => unwrap<{ rivers: River[] }>(r)),
  roads: (key: string) => fetch(`/api/stages/${key}/roads`).then((r) => unwrap<{ roads: Road[] }>(r)),
  heightmapURL: (key: string, size: number) => `/api/export/heightmap?key=${key}&size=${size}`,
  vectorURL: (key: string, format: 'svg' | 'geojson') => `/api/export/vector?key=${key}&format=${format}`,
  layerURL: (key: string, layer: string, size: number) => `/api/stages/${key}/layers/${layer}?size=${size}`,
  frameURL: (key: string, n: number, layer: string) => `/api/stages/${key}/frames/${n}?layer=${layer}`,
  exportURL: (key: string, kind: 'full' | 'recipe', frames: boolean) =>
    `/api/export?key=${key}&kind=${kind}${frames ? '&frames=1' : ''}`,
  defaultBiomeTable: () => fetch('/api/biomes/default').then((r) => r.text()),
  habitabilitySettings: () => fetch('/api/habitability/default').then((r) => r.text()),

  importFile(file: File): Promise<ImportResult> {
    const form = new FormData();
    form.append('file', file);
    return fetch('/api/import', { method: 'POST', body: form }).then((r) => unwrap<ImportResult>(r));
  },

  /** Follows a job's progress stream. Returns a function that stops listening. */
  events(jobId: string, onEvent: (e: JobEvent) => void, onClose: () => void): () => void {
    const scheme = location.protocol === 'https:' ? 'wss' : 'ws';
    const ws = new WebSocket(`${scheme}://${location.host}/api/jobs/${jobId}/events`);
    ws.onmessage = (m) => onEvent(JSON.parse(m.data as string) as JobEvent);
    ws.onclose = onClose;
    return () => {
      ws.onclose = null;
      ws.close();
    };
  },
};
