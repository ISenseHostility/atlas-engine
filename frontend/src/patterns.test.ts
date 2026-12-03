import { describe, expect, it } from 'vitest';
import { cvdBiome, cvdKoppen, CVD_LIMITS, RAMPS } from './palettes';
import glsl from './shaders/shading.glsl?raw';
import { biomePattern, cyclePattern, GLYPH, GLYPHS, glyphSVG, inkFor, koppenPattern } from './patterns';

const BUILT_IN_BIOMES = [
  'Lake', 'Perennial sea ice', 'Seasonal sea ice', 'Continental shelf', 'Ocean', 'Ice sheet', 'Alpine', 'Tundra', 'Hot desert', 'Cold desert',
  'Steppe', 'Wetland', 'Tropical rainforest', 'Tropical seasonal forest', 'Savanna', 'Boreal forest', 'Mediterranean shrubland',
  'Temperate rainforest', 'Temperate forest', 'Temperate grassland',
];

describe('patterns', () => {
  it('fit sixteen glyphs in the 4 × 4 atlas, each with path data', () => {
    expect(GLYPHS.length).toBeLessThanOrEqual(16);
    for (const g of GLYPHS) expect(g.d).toMatch(/^M/);
  });

  it('give every land biome of the built-in table a glyph that means something, and water none', () => {
    for (const name of BUILT_IN_BIOMES) {
      const g = biomePattern(name);
      if (/lake|shelf|^ocean/i.test(name)) expect(g).toBe(-1);
      else expect(g, name).not.toBe(GLYPH.hatch);
    }
    expect(biomePattern('Boreal forest')).toBe(GLYPH.pine);
    expect(biomePattern('Hot desert')).toBe(GLYPH.dots);
    expect(biomePattern('Wetland')).toBe(GLYPH.waves);
    expect(biomePattern('Something new')).toBe(GLYPH.hatch);
  });

  it('read Köppen groups', () => {
    expect(koppenPattern('Af')).toBe(GLYPH.palm);
    expect(koppenPattern('BWh')).toBe(GLYPH.dots);
    expect(koppenPattern('Csa')).toBe(GLYPH.shrub);
    expect(koppenPattern('Dfc')).toBe(GLYPH.pine);
    expect(koppenPattern('EF')).toBe(GLYPH.snow);
  });

  it('cycle plain hatchings for classes without meaning', () => {
    expect(cyclePattern(0)).toBe(-1);
    expect(cyclePattern(1)).not.toBe(cyclePattern(2));
    expect(cyclePattern(1)).toBe(cyclePattern(7));
  });

  it('draw a glyph as SVG, inked to read on its swatch', () => {
    expect(glyphSVG(GLYPH.tree, '#fff')).toContain('stroke="#fff"');
    expect(glyphSVG(GLYPH.pine, '#000')).toContain('fill="#000"');
    expect(inkFor('#ffffff')).toBe('#141414');
    expect(inkFor('#0b2a5b')).toBe('#f2f2f2');
  });
});

describe('the colour-blind safe palette', () => {
  it('keeps the four limiting factors and the land biomes apart', () => {
    expect(new Set(Object.values(CVD_LIMITS)).size).toBe(4);
    const land = BUILT_IN_BIOMES.filter((n) => !/lake|shelf|^ocean/i.test(n));
    const colours = land.map((n) => cvdBiome(n, '#123456'));
    expect(new Set(colours).size).toBe(land.length);
  });

  it('puts the Köppen groups on separate hues, lighter for the later letters', () => {
    expect(cvdKoppen('Af', '#000')).not.toBe(cvdKoppen('Aw', '#000'));
    expect(cvdKoppen('BWh', '#000')).not.toBe(cvdKoppen('Cfb', '#000'));
    expect(cvdKoppen('X', '#abcdef')).toBe('#abcdef');
  });

  it('matches the ramps the shader draws', () => {
    const hex = (r: number, g: number, b: number) => `#${[r, g, b].map((c) => Math.round(c * 255).toString(16).padStart(2, '0')).join('')}`;
    for (const name of ['temperature', 'precipitation'] as const) {
      const fn = glsl.slice(glsl.indexOf(`vec3 ${name}Color`));
      const cvd = fn.slice(fn.indexOf('uCvd'), fn.indexOf('}'));
      const stops = [...cvd.matchAll(/vec3\(([\d.]+), ([\d.]+), ([\d.]+)\)/g)].map((m) => hex(Number(m[1]), Number(m[2]), Number(m[3])));
      expect(stops.length).toBe(5);
      stops.forEach((s, i) => {
        const want = parseInt(RAMPS[name].cvd[i].slice(1), 16);
        const got = parseInt(s.slice(1), 16);
        for (const shift of [16, 8, 0]) expect(Math.abs(((want >> shift) & 255) - ((got >> shift) & 255)), `${name} stop ${i}`).toBeLessThanOrEqual(1);
      });
    }
  });
});

describe('the hazards readout', () => {
  it('names the worst dangers first, and none under a low risk', async () => {
    const { hazardReadout, riskWord } = await import('./nature');
    expect(hazardReadout({ volcano: 0.5, flood: 0.9, earthquake: 0.1 })).toBe('severe floods, moderate volcanoes');
    expect(hazardReadout({})).toBe('none');
    expect(riskWord(0.7)).toBe('high');
  });
});
