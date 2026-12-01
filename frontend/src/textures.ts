import * as THREE from 'three';
import type { LayerInfo } from './api/client';
import { decodePNG } from './api/png';

/** A decoded layer: a GPU texture plus the values for CPU-side sampling. */
export interface Layer {
  texture: THREE.DataTexture;
  width: number;
  height: number;
  /** Real values (metres, °C, mm …) for 16-bit layers. */
  values?: Float32Array;
  /** Raw bytes for 8-bit layers: 1 channel for categories, 4 for vectors and normals. */
  bytes?: Uint8Array;
}

// Decoded layers are kept for quick switching, up to this much memory. An
// 8192 × 4096 layer is over 130 MB, so the limit is in bytes, not in layers.
const MAX_BYTES = 1400 * 1024 * 1024;
const layerBytes = (l: Layer) => (l.values?.byteLength ?? 0) + (l.bytes?.byteLength ?? 0);

/** Loads layer PNGs into data textures, keeping the most recent ones. */
export class TextureStore {
  private cache = new Map<string, Promise<Layer>>();
  private sizes = new Map<string, number>();

  /** floatLinear: whether the GPU can filter 32-bit float textures. */
  constructor(private floatLinear: boolean) {}

  load(url: string, info: Pick<LayerInfo, 'min' | 'max' | 'log' | 'categorical'>): Promise<Layer> {
    const hit = this.cache.get(url);
    if (hit) {
      this.cache.delete(url);
      this.cache.set(url, hit); // most recently used last
      return hit;
    }
    const pending = this.fetchLayer(url, info);
    this.cache.set(url, pending);
    pending.then(
      (layer) => {
        if (!this.cache.has(url)) return;
        this.sizes.set(url, layerBytes(layer));
        this.trim(url);
      },
      () => this.cache.delete(url),
    );
    return pending;
  }

  /** Drops the least recently used layers until the store fits its budget. */
  private trim(keep: string): void {
    let total = 0;
    for (const size of this.sizes.values()) total += size;
    for (const [url, layer] of this.cache) {
      // The newest few layers are the ones on screen: never drop those.
      if (total <= MAX_BYTES || this.cache.size <= 6 || url === keep) break;
      total -= this.sizes.get(url) ?? 0;
      this.cache.delete(url);
      this.sizes.delete(url);
      layer.then((l) => l.texture.dispose()).catch(() => undefined);
    }
  }

  private async fetchLayer(url: string, info: Pick<LayerInfo, 'min' | 'max' | 'log' | 'categorical'>): Promise<Layer> {
    const resp = await fetch(url);
    if (!resp.ok) throw new Error(`Could not load ${url} (${resp.status}).`);
    const png = await decodePNG(await resp.arrayBuffer());
    const { width, height } = png;
    let texture: THREE.DataTexture;
    const layer: Partial<Layer> = { width, height };

    if (png.depth === 16) {
      const values = new Float32Array(width * height);
      const span = info.max - info.min;
      for (let i = 0; i < values.length; i++) {
        const v = info.min + (png.data[i] / 65535) * span;
        values[i] = info.log ? Math.pow(10, v) - 1 : v;
      }
      layer.values = values;
      if (this.floatLinear) {
        texture = new THREE.DataTexture(values, width, height, THREE.RedFormat, THREE.FloatType);
      } else {
        const half = new Uint16Array(values.length);
        for (let i = 0; i < half.length; i++) half[i] = THREE.DataUtils.toHalfFloat(values[i]);
        texture = new THREE.DataTexture(half, width, height, THREE.RedFormat, THREE.HalfFloatType);
      }
      texture.magFilter = texture.minFilter = THREE.LinearFilter;
    } else if (png.channels === 1) {
      const bytes = png.data as Uint8Array;
      layer.bytes = bytes;
      texture = new THREE.DataTexture(bytes, width, height, THREE.RedFormat, THREE.UnsignedByteType);
      texture.magFilter = texture.minFilter = THREE.NearestFilter; // category ids must never blend
    } else {
      const rgba = new Uint8Array(width * height * 4);
      const c = png.channels;
      for (let i = 0; i < width * height; i++) {
        rgba[4 * i] = png.data[c * i];
        rgba[4 * i + 1] = png.data[c * i + 1];
        rgba[4 * i + 2] = png.data[c * i + 2];
        rgba[4 * i + 3] = 255;
      }
      layer.bytes = rgba;
      texture = new THREE.DataTexture(rgba, width, height, THREE.RGBAFormat, THREE.UnsignedByteType);
      texture.magFilter = texture.minFilter = THREE.LinearFilter;
    }
    // Longitude wraps, so filtering crosses the antimeridian without a seam.
    // No mipmaps: every sample is at LOD 0, so the atan2 wrap cannot pick a
    // blurry level either.
    texture.wrapS = THREE.RepeatWrapping;
    texture.wrapT = THREE.ClampToEdgeWrapping;
    texture.generateMipmaps = false;
    texture.colorSpace = THREE.NoColorSpace;
    texture.unpackAlignment = 1;
    texture.needsUpdate = true;
    layer.texture = texture;
    return layer as Layer;
  }
}

/** Bilinear sample of a scalar layer at lon/lat in radians. */
export function sampleScalar(layer: Layer, lon: number, lat: number): number {
  if (!layer.values) return 0;
  const { width, height, values } = layer;
  const x = (lon / (2 * Math.PI) + 0.5) * width - 0.5;
  const y = Math.min(height - 1, Math.max(0, (0.5 - lat / Math.PI) * height - 0.5));
  const x0 = Math.floor(x);
  const y0 = Math.min(height - 2, Math.floor(y));
  const fx = x - x0;
  const fy = y - y0;
  const xa = ((x0 % width) + width) % width;
  const xb = (xa + 1) % width;
  const top = values[y0 * width + xa] * (1 - fx) + values[y0 * width + xb] * fx;
  const bottom = values[(y0 + 1) * width + xa] * (1 - fx) + values[(y0 + 1) * width + xb] * fx;
  return top * (1 - fy) + bottom * fy;
}

/** Nearest sample of a vector layer: east, north in [-1, 1]. */
export function sampleVector(layer: Layer, lon: number, lat: number): [number, number] {
  if (!layer.bytes) return [0, 0];
  const { width, height, bytes } = layer;
  const x = ((Math.floor((lon / (2 * Math.PI) + 0.5) * width) % width) + width) % width;
  const y = Math.min(height - 1, Math.max(0, Math.floor((0.5 - lat / Math.PI) * height)));
  const i = 4 * (y * width + x);
  return [bytes[i] / 127.5 - 1, bytes[i + 1] / 127.5 - 1];
}

/** Nearest sample of a category layer: the id at lon/lat, or -1 without data. */
export function sampleCategory(layer: Layer, lon: number, lat: number): number {
  if (!layer.bytes) return -1;
  const { width, height, bytes } = layer;
  const x = ((Math.floor((lon / (2 * Math.PI) + 0.5) * width) % width) + width) % width;
  const y = Math.min(height - 1, Math.max(0, Math.floor((0.5 - lat / Math.PI) * height)));
  return bytes[y * width + x];
}
