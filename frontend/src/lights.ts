// The lights of the night side. The population layer says where people
// live; from it, the towns and the roads this draws one small texture of
// lamplight, which the shader lays over the dark half of the planet.

import * as THREE from 'three';
import type { CityRow, CountryRow, Road } from './api/client';
import type { Layer } from './textures';

export const LIGHTS_WIDTH = 2048;
export const LIGHTS_HEIGHT = 1024;

/** A fixed pseudo-random number in 0…1 for a pixel. */
export function speckle(x: number, y: number): number {
  let n = (Math.imul(x, 374761393) + Math.imul(y, 668265263)) | 0;
  n = Math.imul(n ^ (n >>> 13), 1274126177);
  return ((n ^ (n >>> 16)) >>> 0) / 4294967295;
}

/**
 * How brightly a spot is lit, 0 to 1, from the people living there. density
 * and peak are people per km², peak being the most crowded land on the
 * planet; noise is a random number in 0…1 for the spot. Thinly peopled land
 * is dark. Past that a share of the spots carries a lamp, a share that grows
 * with the crowd, over a faint haze: the countryside glitters, it does not
 * shine. The towns are drawn on top of this.
 */
export function glow(density: number, peak: number, noise: number): number {
  if (!(density > 0) || !(peak > 0)) return 0;
  const r = Math.min(1, density / peak);
  if (r < 0.15) return 0;
  const s = (r - 0.15) / 0.85;
  const lamp = noise < 0.02 + 0.2 * s * s ? 0.3 + 0.5 * s : 0;
  return Math.min(1, lamp + 0.06 * s * s);
}

/** The radius of a town's glow in texture pixels, from its people. */
export function townRadius(people: number): number {
  return Math.min(9, 1.6 + 1.5 * Math.log10(1 + Math.max(people, 0) / 20000));
}

export interface LightSources {
  /** The population layer: people per km². */
  people: Layer;
  peakDensity: number;
  countries: CountryRow[];
  cities: CityRow[];
  roads: Road[];
  /** How brightly each country's lamps burn, by its id: 1 is the world's mean. A country not listed burns at 1. */
  bright?: Map<number, number>;
  /** The country layer, an id per pixel, which says whose lamps the countryside's are. */
  owner?: Layer;
}

/** Draws the lamplight texture: equirectangular, north at the top, brightness in the red channel. */
export function lightsTexture(src: LightSources): THREE.DataTexture {
  const w = LIGHTS_WIDTH;
  const h = LIGHTS_HEIGHT;
  const canvas = document.createElement('canvas');
  canvas.width = w;
  canvas.height = h;
  const ctx = canvas.getContext('2d', { willReadFrequently: true })!;
  const image = ctx.createImageData(w, h);
  const values = src.people.values;
  const bright = src.bright;
  const owner = bright?.size ? src.owner : undefined;
  const brightOf = (country: number) => bright?.get(country) ?? 1;
  if (values) {
    const sx = src.people.width / w;
    const sy = src.people.height / h;
    const ox = owner ? owner.width / w : 0;
    const oy = owner ? owner.height / h : 0;
    for (let y = 0; y < h; y++) {
      const row = Math.min(src.people.height - 1, Math.floor((y + 0.5) * sy)) * src.people.width;
      const ownerRow = owner ? Math.min(owner.height - 1, Math.floor((y + 0.5) * oy)) * owner.width : 0;
      for (let x = 0; x < w; x++) {
        const density = values[row + Math.min(src.people.width - 1, Math.floor((x + 0.5) * sx))];
        // A richer country burns more lamps and burns them brighter.
        const k = owner?.bytes ? brightOf(owner.bytes[ownerRow + Math.min(owner.width - 1, Math.floor((x + 0.5) * ox))]) : 1;
        // Lamps two pixels across: single pixels would flicker as the planet turns.
        const v = Math.min(255, Math.round(255 * k * glow(density * k, src.peakDensity, speckle(x >> 1, y >> 1))));
        const i = 4 * (y * w + x);
        image.data[i] = image.data[i + 1] = image.data[i + 2] = v;
        image.data[i + 3] = 255;
      }
    }
  } else {
    for (let i = 3; i < image.data.length; i += 4) image.data[i] = 255;
  }
  ctx.putImageData(image, 0, 0);

  // Towns and roads add to what is there.
  ctx.globalCompositeOperation = 'lighter';
  const px = (lon: number) => ((lon + 180) / 360) * w;
  const py = (lat: number) => ((90 - lat) / 180) * h;
  ctx.strokeStyle = 'rgb(255 255 255 / 0.09)';
  ctx.lineWidth = 1;
  ctx.beginPath();
  for (const road of src.roads) {
    for (let i = 1; i < road.points.length; i++) {
      const a = road.points[i - 1];
      const b = road.points[i];
      if (Math.abs(a[0] - b[0]) > 180) continue; // across the map's edge
      ctx.moveTo(px(a[0]), py(a[1]));
      ctx.lineTo(px(b[0]), py(b[1]));
    }
  }
  ctx.stroke();

  const town = (lon: number, lat: number, people: number, boost: number, k: number) => {
    // A town's glow is wider in a rich country and dimmer in a poor one.
    const r = townRadius(people) * boost * (0.6 + 0.4 * k);
    ctx.globalAlpha = Math.min(1, 0.25 + 0.75 * k);
    // Meridians close in toward the poles: a round town is a wide one on this map.
    const widen = 1 / Math.max(Math.cos((lat * Math.PI) / 180), 0.2);
    const y = py(lat);
    // Near the edge the glow is drawn on both sides of it.
    for (const x of [px(lon), px(lon) - w, px(lon) + w]) {
      if (x < -r * widen || x > w + r * widen) continue;
      ctx.save();
      ctx.translate(x, y);
      ctx.scale(widen, 1);
      const fade = ctx.createRadialGradient(0, 0, 0, 0, 0, r);
      fade.addColorStop(0, 'rgb(255 255 255 / 0.95)');
      fade.addColorStop(0.35, 'rgb(255 255 255 / 0.5)');
      fade.addColorStop(1, 'rgb(255 255 255 / 0)');
      ctx.fillStyle = fade;
      ctx.beginPath();
      ctx.arc(0, 0, r, 0, 2 * Math.PI);
      ctx.fill();
      ctx.restore();
    }
  };
  for (const c of src.cities) town(c.lon, c.lat, c.population, 1, brightOf(c.country));
  for (const c of src.countries) town(c.lon, c.lat, c.capitalPopulation, 1.25, brightOf(c.id));
  ctx.globalAlpha = 1;

  const drawn = ctx.getImageData(0, 0, w, h).data;
  const red = new Uint8Array(w * h);
  for (let i = 0; i < red.length; i++) red[i] = drawn[4 * i];
  const texture = new THREE.DataTexture(red, w, h, THREE.RedFormat, THREE.UnsignedByteType);
  texture.magFilter = texture.minFilter = THREE.LinearFilter;
  texture.wrapS = THREE.RepeatWrapping;
  texture.wrapT = THREE.ClampToEdgeWrapping;
  texture.generateMipmaps = false;
  texture.colorSpace = THREE.NoColorSpace;
  texture.unpackAlignment = 1;
  texture.needsUpdate = true;
  return texture;
}
