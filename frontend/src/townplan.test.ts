import { describe, expect, it } from 'vitest';
import type { TownPlan } from './api/client';
import { DISTRICTS, metres, planContentsText, planFounded, planHeading, planKey, planScale, planVenues, townNear, townPlanSVG, venueLine } from './townplan';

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

describe('what is in a town', () => {
  const full: TownPlan = {
    ...PLAN,
    race: 'elf',
    venues: [
      { kind: 'inn', name: 'The Gilded Anchor', what: "a sailors' tavern", note: 'The cellar floods at spring tide', keeper: 'Sena', district: 'harbour', x: 610, y: 880 },
      { kind: 'temple', name: 'The Old Shrine', what: 'a shrine older than the town', note: 'No one knows what it was raised to', x: 500, y: 500 },
      { kind: 'shop', name: 'Arv & Daughters', what: 'a chandlery', note: 'Rope <and> tar', keeper: 'Arv', x: 0, y: 0 },
      { kind: 'inn', name: 'The Last Lamp', what: 'an inn by the gate', note: 'Carters sleep in the yard', x: 320, y: 310 },
    ],
    notables: [{ name: 'Queen Ysa', role: 'ruler of Ostra', note: 'She has not left the keep this year', at: 'the keep' }, { name: 'Odo', role: 'harbour master', note: 'He owes everyone money' }],
  };

  it('groups the houses by kind under the numbers they have on the plan', () => {
    const groups = planVenues(full);
    expect(groups.map((g) => g.title)).toEqual(['Inns and taverns', 'Shops and workshops', 'Temples and shrines']);
    expect(groups[0].venues.map((v) => v.n)).toEqual([1, 4]);
    expect(groups[1].venues[0].n).toBe(3);
    expect(planVenues(PLAN)).toEqual([]);
    expect(venueLine(full.venues![0])).toBe("The Gilded Anchor, a sailors' tavern, kept by Sena");
  });

  it('marks each on the plan where it stands, and leaves out one with no place', () => {
    const svg = townPlanSVG(full);
    expect(svg.match(/data-venue="/g)).toHaveLength(3);
    expect(svg).toContain('data-venue="inn"');
    expect(svg).toContain('>4</text>');
    expect(svg).not.toContain('>3</text>');
    expect(svg).toContain('The Gilded Anchor, a sailors&#39; tavern, kept by Sena');
    expect(townPlanSVG(PLAN)).not.toContain('data-venue');
  });

  it('writes them down as a page for a game master', () => {
    const text = planContentsText(full);
    expect(text.startsWith('# Arv & Sons' + String.fromCharCode(10))).toBe(true);
    expect(text).toContain("1. **The Gilded Anchor**: a sailors' tavern, kept by Sena. The cellar floods at spring tide.");
    expect(text).toContain('3. **Arv & Daughters**: a chandlery, kept by Arv. Rope <and> tar.');
    expect(text).toContain('## People worth knowing');
    expect(text).toContain('- **Queen Ysa**, ruler of Ostra (the keep). She has not left the keep this year.');
    expect(text).toContain('- **Odo**, harbour master. He owes everyone money.');
    expect(planContentsText(PLAN)).toBe('');
  });

  it('has a colour for the districts of every people', () => {
    for (const id of ['grove', 'delving', 'camp', 'garden', 'warren']) expect(DISTRICTS.some((d) => d.id === id)).toBe(true);
    expect(planKey({ ...PLAN, districts: { grove: 3 } }).map((d) => d.name)).toContain('Houses under old trees');
  });
});
