// A town's street plan as a drawing: the SVG of it, its key, and which town
// of a region lies under the pointer. Free of the DOM, so it can be tested.

import type { PlanVenue, TownPlan } from './api/client';

/** The districts of a town: what each is called and the colour of its roofs. */
export const DISTRICTS: { id: string; name: string; color: string }[] = [
  { id: 'merchant', name: 'Merchants', color: '#d18a5a' },
  { id: 'homes', name: 'Houses', color: '#c9a67c' },
  { id: 'noble', name: 'Great families', color: '#b3a2cf' },
  { id: 'harbour', name: 'Harbour quarter', color: '#8ea4ae' },
  { id: 'craft', name: 'Mills and workshops', color: '#a3916a' },
  { id: 'poor', name: 'Poor quarter', color: '#a59a8c' },
  { id: 'castle', name: 'Castle', color: '#85858f' },
  { id: 'temple', name: 'Temple', color: '#e2cd7c' },
  { id: 'suburb', name: 'Outside the walls', color: '#d3bf9c' },
  { id: 'quarter', name: 'Quarter of another people', color: '#7fae9a' },
  // How the peoples of the tales build.
  { id: 'grove', name: 'Houses under old trees', color: '#8fb07a' },
  { id: 'delving', name: 'Halls cut into the rock', color: '#9a8f86' },
  { id: 'camp', name: 'Tents and stock pens', color: '#c7b08a' },
  { id: 'garden', name: 'Houses in gardens', color: '#b9c28a' },
  { id: 'warren', name: 'Warren', color: '#8e7f6d' },
];

/** The houses a town is known for: what each kind is called, and the colour of its mark on the plan. */
export const VENUES: { kind: string; name: string; plural: string; color: string }[] = [
  { kind: 'inn', name: 'Inn', plural: 'Inns and taverns', color: '#8a3d1c' },
  { kind: 'shop', name: 'Shop', plural: 'Shops and workshops', color: '#2f5f7d' },
  { kind: 'temple', name: 'Temple', plural: 'Temples and shrines', color: '#7d671c' },
];
const VENUE_COLOR = new Map(VENUES.map((v) => [v.kind, v.color]));

/** A town's named houses in the order of their numbers on the plan, by kind; a kind the town has none of is left out. */
export function planVenues(plan: Pick<TownPlan, 'venues'>): { kind: string; title: string; color: string; venues: { n: number; venue: PlanVenue }[] }[] {
  const all = (plan.venues ?? []).map((venue, k) => ({ n: k + 1, venue }));
  return VENUES.map((v) => ({ kind: v.kind, title: v.plural, color: v.color, venues: all.filter((e) => e.venue.kind === v.kind) })).filter((g) => g.venues.length > 0);
}

/** One house in a line: "The Gilded Anchor, a sailors' tavern, kept by Sena". */
export const venueLine = (v: PlanVenue): string => `${v.name}, ${v.what}${v.keeper ? `, kept by ${v.keeper}` : ''}`;

/**
 * What is in a town, as a page of Markdown for a game master: its inns,
 * shops and temples by their numbers on the plan, and the people worth
 * knowing. '' for a town nothing is known of.
 */
export function planContentsText(plan: TownPlan): string {
  const groups = planVenues(plan);
  const people = plan.notables ?? [];
  if (groups.length === 0 && people.length === 0) return '';
  const lines = [`# ${plan.name}`, '', planHeading(plan), ''];
  if (plan.note) lines.push(plan.note, '');
  for (const g of groups) {
    lines.push(`## ${g.title}`, '');
    for (const { n, venue } of g.venues) lines.push(`${n}. **${venue.name}**: ${venue.what}${venue.keeper ? `, kept by ${venue.keeper}` : ''}. ${venue.note}.`);
    lines.push('');
  }
  if (people.length > 0) {
    lines.push('## People worth knowing', '');
    for (const p of people) lines.push(`- **${p.name}**, ${p.role}${p.at ? ` (${p.at})` : ''}. ${p.note}.`);
    lines.push('');
  }
  return lines.join('\n');
}

const COLOR = new Map(DISTRICTS.map((d) => [d.id, d.color]));
/** The ground of the old town, under its blocks. */
const OLD_GROUND = '#d9cba3';

/** A colour darkened: each channel times k. */
function darker(hex: string, k: number): string {
  const n = parseInt(hex.slice(1), 16);
  const ch = (shift: number) =>
    Math.round(((n >> shift) & 255) * k)
      .toString(16)
      .padStart(2, '0');
  return `#${ch(16)}${ch(8)}${ch(0)}`;
}

/** "1,200" */
const count = (v: number): string => Math.round(v).toLocaleString('en-US');

/** When a town was founded, as the chronicle has it; "" when it does not say. */
export function planFounded(plan: Pick<TownPlan, 'foundedYearsAgo' | 'ancient'>): string {
  const years = plan.foundedYearsAgo ?? 0;
  if (plan.ancient) return years > 0 ? `older than the chronicle, ${count(years)} years` : 'older than the chronicle';
  return years > 0 ? `founded ${count(years)} years ago` : '';
}

const esc = (s: string): string => s.replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' })[c]!);
const num = (v: number): string => String(Math.round(v * 10) / 10);
const path = (pts: [number, number][], close = false): string => (pts.length ? `M${pts.map((p) => `${num(p[0])} ${num(p[1])}`).join('L')}${close ? 'Z' : ''}` : '');

/** The key of a plan: the districts it has, in the order of the table, with how many blocks each. */
export function planKey(plan: TownPlan): { id: string; name: string; color: string; blocks: number }[] {
  const key = DISTRICTS.filter((d) => plan.districts[d.id] > 0).map((d) => ({
    ...d,
    name: d.id === 'quarter' && plan.quarter ? `${plan.quarter} quarter` : d.name,
    blocks: plan.districts[d.id],
  }));
  // The old town is no district: its blocks are counted with theirs, and marked on the ground under them.
  if (plan.oldBlocks) key.push({ id: 'old', name: 'Old town', color: OLD_GROUND, blocks: plan.oldBlocks });
  return key;
}

/** A round length for the scale bar, about a fifth of the plan: 50, 100, 200, 500 m… */
export function planScale(sizeM: number): number {
  const want = sizeM / 5;
  const unit = 10 ** Math.floor(Math.log10(want));
  const step = [1, 2, 5, 10].reduce((best, s) => (Math.abs(s * unit - want) < Math.abs(best * unit - want) ? s : best), 1);
  return step * unit;
}

/** "450 m" or "1.5 km". */
export const metres = (m: number): string => (m >= 1000 ? `${num(m / 1000)} km` : `${Math.round(m)} m`);

/** What a town is, in a few words: "Capital · port · 23,000 people". */
export function planHeading(plan: TownPlan): string {
  const parts: string[] = [];
  if (plan.capital) parts.push('Capital');
  if (plan.port) parts.push(parts.length ? 'port' : 'Port');
  parts.push(`${Math.round(plan.population).toLocaleString('en-US')} people`);
  if (plan.country) parts.push(plan.country);
  if (plan.wealth > 0) parts.push(`wealth ${Math.round(plan.wealth)}`);
  const founded = planFounded(plan);
  if (founded) parts.push(founded);
  return parts.join(' · ');
}

/** The plan as an SVG picture, sizeM units a side: one unit is a metre. */
export function townPlanSVG(plan: TownPlan): string {
  const s = plan.sizeM;
  const u = s / 400; // a line's width that reads at any size of town
  const out: string[] = [];
  out.push(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 ${num(s)} ${num(s)}" role="img" aria-label="${esc(`Street plan of ${plan.name}`)}">`);
  out.push(`<title>${esc(plan.name)}</title>`);
  out.push(`<rect width="${num(s)}" height="${num(s)}" fill="#e8dec2"/>`);
  // The roads that leave the town.
  for (const st of plan.streets) if (st.outside) out.push(`<path d="${path(st.points)}" fill="none" stroke="#c4ae7f" stroke-width="${num(3 * u)}" stroke-linecap="round"/>`);
  // The old town: the ground the town was founded on, a shade darker, inside a dotted line.
  if (plan.oldM && plan.oldBlocks) {
    out.push(
      `<circle cx="${num(plan.market[0])}" cy="${num(plan.market[1])}" r="${num(plan.oldM)}" fill="${OLD_GROUND}" stroke="#8a7648" stroke-width="${num(0.7 * u)}" stroke-dasharray="${num(0.8 * u)} ${num(2.2 * u)}" stroke-linecap="round" data-old-town=""/>`,
    );
  }
  // The blocks, roofs coloured by their district; those of the old town weathered darker.
  for (const b of plan.blocks) {
    const roof = COLOR.get(b.district) ?? '#c9a67c';
    out.push(
      `<path d="${path(b.points, true)}" fill="${b.old ? darker(roof, 0.86) : roof}" stroke="${b.old ? '#3d3024' : '#5c4a36'}" stroke-width="${num((b.old ? 0.7 : 0.45) * u)}" stroke-linejoin="round" data-district="${esc(b.district)}"${b.old ? ' data-old=""' : ''}/>`,
    );
  }
  for (const st of plan.streets) if (!st.outside) out.push(`<path d="${path(st.points)}" fill="none" stroke="#f4ecd4" stroke-width="${num(2.2 * u)}" stroke-linecap="round"/>`);
  out.push(`<circle cx="${num(plan.market[0])}" cy="${num(plan.market[1])}" r="${num(plan.marketM)}" fill="#f4ecd4" stroke="#b79f6e" stroke-width="${num(0.6 * u)}" stroke-dasharray="${num(2 * u)} ${num(1.5 * u)}"/>`);
  // Water over the land: the river, then the sea or the lake it runs into.
  if (plan.river.length > 1) {
    const w = plan.riverM ?? 10;
    out.push(`<path d="${path(plan.river)}" fill="none" stroke="#bfb48c" stroke-width="${num(w + 2.4 * u)}" stroke-linejoin="round"/>`);
    out.push(`<path d="${path(plan.river)}" fill="none" stroke="#8db5c8" stroke-width="${num(w)}" stroke-linejoin="round" data-water="river"/>`);
  }
  for (const b of plan.bridges) {
    out.push(`<path d="${path([b.a, b.b])}" fill="none" stroke="#5c4a36" stroke-width="${num(4.2 * u)}"/>`);
    out.push(`<path d="${path([b.a, b.b])}" fill="none" stroke="#f4ecd4" stroke-width="${num(2.6 * u)}" data-bridge=""/>`);
  }
  if (plan.shore.length > 2) out.push(`<path d="${path(plan.shore, true)}" fill="#8db5c8" stroke="#5f8ea4" stroke-width="${num(0.8 * u)}" data-water="${esc(plan.water ?? 'sea')}"/>`);
  for (const p of plan.piers) out.push(`<path d="${path(p)}" fill="none" stroke="#6f563a" stroke-width="${num(1.8 * u)}" data-pier=""/>`);
  // The walls and their towers.
  const stone = plan.walls === 'stone';
  for (const run of plan.wall) {
    out.push(
      `<path d="${path(run)}" fill="none" stroke="${stone ? '#4a4038' : '#7a5c3a'}" stroke-width="${num((stone ? 2.4 : 1.5) * u)}" stroke-linejoin="round"${stone ? '' : ` stroke-dasharray="${num(1.2 * u)} ${num(1.2 * u)}"`} data-wall="${esc(plan.walls)}"/>`,
    );
  }
  for (const t of plan.towers) out.push(`<circle cx="${num(t[0])}" cy="${num(t[1])}" r="${num(2.6 * u)}" fill="#6a5d50" stroke="#2f2822" stroke-width="${num(0.5 * u)}"/>`);
  // The names.
  const font = 9 * u;
  for (const p of plan.places) {
    const big = p.kind === 'market' || p.kind === 'keep' || p.kind === 'harbour' || p.kind === 'quarter';
    if (p.kind === 'gate') out.push(`<rect x="${num(p.x - 2.2 * u)}" y="${num(p.y - 2.2 * u)}" width="${num(4.4 * u)}" height="${num(4.4 * u)}" fill="#f4ecd4" stroke="#2f2822" stroke-width="${num(0.6 * u)}"/>`);
    out.push(
      `<text x="${num(p.x)}" y="${num(p.y - (p.kind === 'gate' ? 4 * u : p.kind === 'market' ? -0.35 * font : 0))}" text-anchor="middle" font-family="Georgia, 'Times New Roman', serif" font-size="${num(big ? font * 1.15 : font)}"${
        big ? ' font-weight="700"' : ' font-style="italic"'
      } fill="#2b2118" stroke="#f4ecd4" stroke-width="${num(2.2 * u)}" paint-order="stroke" stroke-linejoin="round" data-place="${esc(p.kind)}">${esc(p.name)}</text>`,
    );
  }
  // The houses the town is known for, each under its number.
  (plan.venues ?? []).forEach((v, k) => {
    if (!(v.x > 0 && v.y > 0)) return;
    out.push(
      `<g data-venue="${esc(v.kind)}"><title>${esc(venueLine(v))}</title><circle cx="${num(v.x)}" cy="${num(v.y)}" r="${num(4.6 * u)}" fill="${VENUE_COLOR.get(v.kind) ?? '#444'}" stroke="#f4ecd4" stroke-width="${num(0.8 * u)}"/><text x="${num(v.x)}" y="${num(v.y + 2.3 * u)}" text-anchor="middle" font-family="Georgia, serif" font-size="${num(6.4 * u)}" font-weight="700" fill="#fff">${k + 1}</text></g>`,
    );
  });
  // North, and a scale.
  const bar = planScale(s);
  const x0 = 12 * u;
  const y0 = s - 12 * u;
  out.push(`<path d="M${num(x0)} ${num(y0)}h${num(bar)}M${num(x0)} ${num(y0 - 2 * u)}v${num(4 * u)}M${num(x0 + bar)} ${num(y0 - 2 * u)}v${num(4 * u)}" fill="none" stroke="#2b2118" stroke-width="${num(0.9 * u)}"/>`);
  out.push(`<text x="${num(x0 + bar / 2)}" y="${num(y0 - 4 * u)}" text-anchor="middle" font-family="Georgia, serif" font-size="${num(font)}" fill="#2b2118">${esc(metres(bar))}</text>`);
  const nx = s - 16 * u;
  const ny = 26 * u;
  out.push(`<path d="M${num(nx)} ${num(ny - 14 * u)}L${num(nx + 4 * u)} ${num(ny)}L${num(nx)} ${num(ny - 3 * u)}L${num(nx - 4 * u)} ${num(ny)}Z" fill="#2b2118"/>`);
  out.push(`<text x="${num(nx)}" y="${num(ny + 9 * u)}" text-anchor="middle" font-family="Georgia, serif" font-size="${num(font)}" fill="#2b2118">N</text>`);
  out.push('</svg>');
  return out.join('');
}

/** The town of a region nearest a point of its raster, within reach pixels; -1 for none. Its number is its place in the list. */
export function townNear(towns: { x: number; y: number }[], x: number, y: number, reach: number): number {
  let best = -1;
  let near = reach;
  towns.forEach((t, k) => {
    const d = Math.hypot(t.x - x, t.y - y);
    if (d <= near) {
      best = k;
      near = d;
    }
  });
  return best;
}
