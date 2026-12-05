import { describe, expect, it } from 'vitest';
import { decimalsFor, splitUnit } from './controls';
import { formatPosition, formatWhole } from './probe';
import { GROUPS, groupsFor, LAYERS, layersFor, summarize } from './stages';
import { tickStep } from './timeline';

describe('setting labels', () => {
  it('moves a bracketed unit out of the label', () => {
    expect(splitUnit('Slab speed, old floor (cm/yr)')).toEqual({ label: 'Slab speed, old floor', unit: 'cm/yr' });
    expect(splitUnit('Axial tilt (°)')).toEqual({ label: 'Axial tilt', unit: '°' });
    expect(splitUnit('Land %')).toEqual({ label: 'Land', unit: '%' });
  });

  it('leaves labels without a unit alone', () => {
    expect(splitUnit('Rift wiggle')).toEqual({ label: 'Rift wiggle', unit: '' });
    expect(splitUnit('Continental crust % lock')).toEqual({ label: 'Continental crust % lock', unit: '' });
  });

  it('shows as many decimals as the step has', () => {
    expect(decimalsFor(1)).toBe(0);
    expect(decimalsFor(0.5)).toBe(1);
    expect(decimalsFor(0.05)).toBe(2);
  });
});

describe('readout formatting', () => {
  it('names the hemisphere instead of signing the angle', () => {
    const rad = Math.PI / 180;
    expect(formatPosition(18.2 * rad, 41.6 * rad)).toBe('41.6° N · 18.2° E');
    expect(formatPosition(-74.25 * rad, -3 * rad)).toBe('3.0° S · 74.3° W');
  });

  it('groups thousands and uses a real minus sign', () => {
    expect(formatWhole(1840.4)).toBe('1,840');
    expect(formatWhole(-12.6)).toBe('−13');
  });
});

describe('timeline ticks', () => {
  it('picks a round step near a quarter of the span', () => {
    expect(tickStep(200)).toBe(50);
    expect(tickStep(24)).toBe(5);
    expect(tickStep(1000)).toBe(250);
    expect(tickStep(0)).toBe(1);
  });
});

describe('stage summaries', () => {
  const params = { landPct: 29, cratonCount: 4, continentalPlates: 6, oceanicPlates: 6, speedMin: 2, speedMax: 8, driftSteps: 100, myrPerStep: 2 };

  it('sums a stage up from its settings', () => {
    expect(summarize('supercontinent', params, false)).toBe('29% land · 4 cratons');
    expect(summarize('plates', params, false)).toBe('6 blocks · 6 ocean plates · slabs 2–8 cm/yr');
    expect(summarize('drift', params, false)).toBe('100 steps · 200 Myr');
    expect(summarize('biomes', params, true)).toBe('Your rules table');
    expect(summarize('habitability', { ...params, coastBonus: 0.25, hazardPenalty: 0.3 }, false)).toBe('Coast +25% · plate hazard −30%');
    expect(summarize('countries', { ...params, countryCount: 40, worldPopulation: 500 }, false)).toBe('40 countries · 500 million people');
    expect(summarize('resources', { ...params, resourceAbundance: 1 }, false)).toBe('Abundance 1×');
    expect(summarize('resources', { ...params, resourceAbundance: 1.5 }, false)).toBe('Abundance 1.5×');
    expect(summarize('history', { ...params, historyCenturies: 20, historyTurmoil: 0.5 }, false)).toBe('20 centuries · turmoil 0.50 · disasters 0.50');
    expect(summarize('history', { ...params, historyCenturies: 20, historyTurmoil: 0.5, disasters: 0 }, false)).toBe('20 centuries · turmoil 0.50 · no disasters');
    expect(summarize('chronicle', params, false)).toBe('Lineages, ruins, holy places · diplomacy · languages');
    expect(summarize('history', { ...params, historyCenturies: 0 }, false)).toBe('No history');
  });

  it('says when land % only holds at the start', () => {
    const held = { ...params, holdSeaLevel: 1, surfaceLevel: 8 };
    expect(summarize('supercontinent', held, false)).toBe('29% land at the start · 4 cratons');
    expect(summarize('surface', held, false)).toBe('Level 8 · sea level held from the start');
    expect(summarize('surface', { ...held, holdSeaLevel: 0 }, false)).toBe('Level 8 · sea level for 29% land');
  });

  it('has a line for every stage', () => {
    for (const group of GROUPS) expect(summarize(group.id, params, false)).not.toBe('');
  });
});

describe('what a server without the resources stage shows', () => {
  const old = ['supercontinent', 'plates', 'drift', 'surface', 'sealevel', 'climate1', 'erosion', 'climate', 'hydrology', 'biomes', 'habitability', 'countries'];
  const now = [...old.slice(0, -1), 'resources', 'countries', 'nature', 'trade', 'history', 'faiths', 'chronicle'];

  it('has the Resources step between habitability and countries, where the server runs it', () => {
    const ids = groupsFor(now).map((g) => g.id);
    expect(ids).toEqual(GROUPS.map((g) => g.id));
    expect(ids.slice(-8)).toEqual(['habitability', 'resources', 'countries', 'nature', 'trade', 'history', 'faiths', 'chronicle']);
  });

  it('leaves the step out on an older server, and keeps every other', () => {
    const ids = groupsFor(old).map((g) => g.id);
    expect(ids).not.toContain('resources');
    // Nor has it the history or the hazards, which came later still.
    expect(ids).not.toContain('history');
    expect(ids).not.toContain('nature');
    expect(ids).not.toContain('trade');
    expect(ids).not.toContain('faiths');
    expect(ids).not.toContain('chronicle');
    expect(ids).toHaveLength(GROUPS.length - 6);
    // A step that covers two stages stays while the server runs one of them.
    expect(groupsFor(['sealevel']).map((g) => g.id)).toEqual(['surface']);
  });

  it('lists the Resources layer after Population, and only where it can be filled', () => {
    const at = LAYERS.findIndex(([id]) => id === 'resources');
    expect(LAYERS[at - 1][0]).toBe('population');
    expect(layersFor(now)).toEqual(LAYERS);
    const later = ['resources', 'wealth', 'hazards', 'ecosystems', 'tides', 'religion', 'diplomacy', 'languages'];
    expect(layersFor(old).map(([id]) => id)).toEqual(LAYERS.map(([id]) => id).filter((id) => !later.includes(id)));
  });
});
