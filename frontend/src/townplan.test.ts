import { describe, expect, it } from 'vitest';
import type { TownPlan } from './api/client';
import { metres, planFounded, planHeading, planKey, planScale, townNear, townPlanSVG } from './townplan';

const PLAN: TownPlan = {
  name: 'Arv & Sons',
  country: 'Ostra',
  capital: true,
  port: true,
  population: 23400,
  wealth: 131,
  sizeM: 1200,
  walls: 'stone',
  wall: [
    [
      [300, 300],
      [900, 300],
      [900, 800],
    ],
  ],
  towers: [
    [300, 300],
    [900, 300],
  ],
  water: 'sea',
  shore: [
    [0, 900],
    [1200, 900],
    [1200, 1400],
    [0, 1400],
  ],
  piers: [
    [
      [600, 900],
      [600, 960],
    ],
  ],
  river: [
    [100, 0],
    [400, 600],
    [420, 900],
  ],
  riverM: 24,
  bridges: [{ a: [380, 560], b: [420, 580] }],
  market: [600, 600],
  marketM: 40,
  streets: [
    {
      points: [
        [600, 600],
        [600, 300],
      ],
    },
    {
      points: [
        [600, 300],
        [600, 0],
      ],
      outside: true,
    },
  ],
  blocks: [
    {
      district: 'merchant',
      points: [
        [500, 500],
        [550, 500],
        [550, 550],
      ],
    },
    {
      district: 'harbour',
      points: [
        [500, 800],
        [550, 800],
        [550, 850],
      ],
    },
    {
      district: 'homes',
      points: [
        [700, 500],
        [750, 500],
        [750, 550],
      ],
    },
    {
      district: 'homes',
      points: [
        [700, 600],
        [750, 600],
        [750, 650],
      ],
    },
  ],
  places: [
    { kind: 'market', name: 'Great Market', x: 600, y: 600 },
    { kind: 'gate', name: 'North Gate', x: 600, y: 300 },
    { kind: 'keep', name: 'The Palace', x: 800, y: 400 },
  ],
  districts: { merchant: 1, harbour: 1, homes: 2 },
  note: 'Arv is a walled port town and capital on the sea.',
};

describe('town plans', () => {
  it('draws a plan as an SVG a metre to the unit', () => {
    const svg = townPlanSVG(PLAN);
    expect(svg.startsWith('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 1200 1200"')).toBe(true);
    expect(svg.endsWith('</svg>')).toBe(true);
    // Every block, the water, the wall, a bridge, a pier and the names.
    expect(svg.match(/data-district=/g)).toHaveLength(4);
    expect(svg).toContain('data-water="river"');
    expect(svg).toContain('data-water="sea"');
    expect(svg).toContain('data-wall="stone"');
    expect(svg).toContain('data-bridge=""');
    expect(svg).toContain('data-pier=""');
    expect(svg).toContain('>North Gate</text>');
    expect(svg).toContain('>200 m</text>');
    // Names are text, never markup.
    expect(svg).toContain('<title>Arv &amp; Sons</title>');
    expect(svg).not.toContain('Arv & Sons');
  });

  it('draws a palisade dashed and an open town without a wall', () => {
    expect(townPlanSVG({ ...PLAN, walls: 'palisade' })).toMatch(/stroke-dasharray="[^"]+" data-wall="palisade"/);
    const open = townPlanSVG({ ...PLAN, walls: '', wall: [], towers: [], shore: [], piers: [], river: [], bridges: [], water: undefined });
    expect(open).not.toContain('data-wall');
    expect(open).not.toContain('data-water');
  });

  it('keys the districts a plan has', () => {
    expect(planKey(PLAN).map((d) => [d.name, d.blocks])).toEqual([
      ['Merchants', 1],
      ['Houses', 2],
      ['Harbour quarter', 1],
    ]);
  });

  it('heads a plan and measures it', () => {
    expect(planHeading(PLAN)).toBe('Capital · port · 23,400 people · Ostra · wealth 131');
    expect(planHeading({ ...PLAN, capital: false, wealth: 0, country: undefined })).toBe('Port · 23,400 people');
    expect([planScale(400), planScale(1200), planScale(4900)]).toEqual([100, 200, 1000]);
    expect([metres(450), metres(1500)]).toEqual(['450 m', '1.5 km']);
  });

  it('finds the town under the pointer', () => {
    const towns = [
      { x: 10, y: 10 },
      { x: 14, y: 10 },
      { x: 200, y: 200 },
    ];
    expect(townNear(towns, 13, 10, 5)).toBe(1);
    expect(townNear(towns, 11, 10, 5)).toBe(0);
    expect(townNear(towns, 100, 100, 5)).toBe(-1);
  });

  it('marks the old town and the quarter of another people', () => {
    const storied: TownPlan = {
      ...PLAN,
      blocks: [{ ...PLAN.blocks[0], old: true }, PLAN.blocks[1], { ...PLAN.blocks[2], district: 'quarter' }, PLAN.blocks[3]],
      districts: { merchant: 1, harbour: 1, homes: 1, quarter: 1 },
      foundedYearsAgo: 1250,
      oldM: 180,
      oldBlocks: 1,
      quarter: 'Velan',
    };
    const svg = townPlanSVG(storied);
    expect(svg.match(/data-old=""/g)).toHaveLength(1);
    expect(svg).toContain('data-old-town=""');
    expect(svg).toContain('r="180"');
    // The old town lies under the blocks.
    expect(svg.indexOf('data-old-town')).toBeLessThan(svg.indexOf('data-district'));
    expect(planKey(storied).map((d) => [d.name, d.blocks])).toEqual([
      ['Merchants', 1],
      ['Houses', 1],
      ['Harbour quarter', 1],
      ['Velan quarter', 1],
      ['Old town', 1],
    ]);
    expect(planHeading(storied)).toBe('Capital · port · 23,400 people · Ostra · wealth 131 · founded 1,250 years ago');
    expect(planFounded({ foundedYearsAgo: 2000, ancient: true })).toBe('older than the chronicle, 2,000 years');
    expect(planFounded({})).toBe('');
    // A plan from a world without a history draws none of it.
    expect(townPlanSVG(PLAN)).not.toContain('data-old');
  });
});
