import * as THREE from 'three';
import shadingChunk from './shaders/shading.glsl?raw';
import projectionsChunk from './shaders/projections.glsl?raw';
import globeVert from './shaders/globe.vert?raw';
import globeFrag from './shaders/globe.frag?raw';
import mapFrag from './shaders/map.frag?raw';

/** Shader modes; must match uMode in shading.glsl. */
export const Mode = { terrain: 0, biome: 1, temperature: 2, precipitation: 3, category: 4, flow: 5, sequential: 6, habitability: 7, population: 8, ice: 9, wealth: 10, shore: 11 } as const;

function solid(r: number, g: number, b: number, a = 255): THREE.DataTexture {
  const t = new THREE.DataTexture(new Uint8Array([r, g, b, a]), 1, 1, THREE.RGBAFormat, THREE.UnsignedByteType);
  t.needsUpdate = true;
  return t;
}

function flatElevation(): THREE.DataTexture {
  const t = new THREE.DataTexture(new Uint16Array([THREE.DataUtils.toHalfFloat(-4000)]), 1, 1, THREE.RedFormat, THREE.HalfFloatType);
  t.needsUpdate = true;
  return t;
}

export type Uniforms = Record<string, THREE.IUniform>;

/** The colour behind the planet; the same value as --bg in style.css. */
export const BACKGROUND = '#090e15';

/** One uniform set shared by the globe and the map: one data source feeds both views. */
export function createUniforms(): Uniforms {
  const blank = solid(0, 0, 0, 0);
  return {
    uElev: { value: flatElevation() },
    uNormal: { value: blank },
    uData: { value: blank },
    uCat: { value: blank },
    uVec: { value: blank },
    uMask: { value: blank },
    uPalette: { value: blank },
    uMode: { value: Mode.terrain },
    uHasNormal: { value: 0 },
    uHasMask: { value: 0 },
    uLandOnly: { value: 0 },
    uSeaLevel: { value: 0 },
    uRange: { value: new THREE.Vector2(0, 1) },
    uDataScale: { value: 1 },
    // The planet's radius in metres: it sets how tall the relief stands and how steep it shades.
    uRadius: { value: 6371000 },
    // 1 = the terrain layer draws a month's snow and sea ice from the temperature in uData.
    uSnow: { value: 0 },
    uShade: { value: 0.8 },
    uElevTexel: { value: 1 / 2048 },
    uNormalExag: { value: 14 },
    uGraticule: { value: 0 },
    uHighlight: { value: -1 },
    uBorder: { value: blank },
    uBorders: { value: 0 },
    uSelected: { value: -1 },
    uLights: { value: blank },
    uNight: { value: 0 },
    uSun: { value: new THREE.Vector3(1, 0, 0) },
    uEclipse: { value: new THREE.Vector3() },
    uEclipseSize: { value: new THREE.Vector2() },
    uCvd: { value: 0 },
    uPatternAtlas: { value: blank },
    uPatternMap: { value: blank },
    uPatterns: { value: 0 },
    uPatternScale: { value: 0.5 },
    uClouds: { value: 0 },
    uCloudRain: { value: blank },
    uCloudRainScale: { value: 1 },
    uCloudWind: { value: blank },
    uCloudHasWind: { value: 0 },
    uCloudTime: { value: 0 },
    // globe only
    uExaggeration: { value: 30 },
    uSunAmount: { value: 0.35 },
    uCameraPos: { value: new THREE.Vector3() },
    // map only
    uViewCenter: { value: new THREE.Vector2() },
    uViewHalf: { value: new THREE.Vector2(Math.PI, Math.PI / 2) },
    uLon0: { value: 0 },
    uProjection: { value: 0 },
    // Raw display values: these shaders write colours straight to the screen.
    uBackground: { value: new THREE.Vector3(...hexToRGB(BACKGROUND).map((c) => c / 255)) },
  };
}

export function globeMaterial(uniforms: Uniforms): THREE.ShaderMaterial {
  return new THREE.ShaderMaterial({
    uniforms,
    vertexShader: globeVert,
    fragmentShader: `${shadingChunk}\n${globeFrag}`,
  });
}

export function mapMaterial(uniforms: Uniforms): THREE.ShaderMaterial {
  return new THREE.ShaderMaterial({
    uniforms,
    vertexShader: 'varying vec2 vNdc;\nvoid main() { vNdc = position.xy; gl_Position = vec4(position.xy, 0.0, 1.0); }',
    fragmentShader: `${shadingChunk}\n${projectionsChunk}\n${mapFrag}`,
    depthTest: false,
    depthWrite: false,
  });
}

/** Builds the 256×1 palette texture. Alpha 0 marks ids drawn as open water. */
export function paletteTexture(colors: Map<number, [number, number, number, number]>): THREE.DataTexture {
  const data = new Uint8Array(256 * 4);
  for (const [id, c] of colors) {
    if (id < 0 || id > 255) continue;
    data.set(c, id * 4);
  }
  const t = new THREE.DataTexture(data, 256, 1, THREE.RGBAFormat, THREE.UnsignedByteType);
  t.magFilter = t.minFilter = THREE.NearestFilter;
  t.needsUpdate = true;
  return t;
}

export function hexToRGB(hex: string): [number, number, number] {
  const n = parseInt(hex.replace('#', ''), 16);
  return [(n >> 16) & 255, (n >> 8) & 255, n & 255];
}

/** Builds the 256×1 glyph map: glyph index + 1 per category id, 0 for none. */
export function patternMapTexture(glyphs: Map<number, number>): THREE.DataTexture {
  const data = new Uint8Array(256 * 4);
  for (const [id, glyph] of glyphs) {
    if (id < 0 || id > 255 || glyph < 0) continue;
    data[id * 4] = glyph + 1;
    data[id * 4 + 3] = 255;
  }
  const t = new THREE.DataTexture(data, 256, 1, THREE.RGBAFormat, THREE.UnsignedByteType);
  t.magFilter = t.minFilter = THREE.NearestFilter;
  t.needsUpdate = true;
  return t;
}

/** Well-separated colours for plate ids. */
export function plateColor(id: number): [number, number, number] {
  const c = new THREE.Color().setHSL((id * 0.61803398875) % 1, 0.55, 0.58);
  return [Math.round(c.r * 255), Math.round(c.g * 255), Math.round(c.b * 255)];
}
