// What the Diplomacy layer says: how the countries of today stand to each
// other. The colours of the layer, its key, the readout's line and the rows
// of a country's card. Free of rendering, so it can be tested.

import type { CountryRow, DiplomacyData, Dispute, Relation, RelationKind } from './api/client';
import { hslToRGB, toHex, type RGB } from './countries';

/** How a country is coloured seen from the one whose card is open. */
export const RELATION_COLOR: Record<RelationKind | 'self' | 'none' | 'dispute', RGB> = {
  self: [64, 120, 214],
  ally: [44, 150, 92],
  friend: [140, 196, 132],
  neutral: [176, 172, 160],
  tense: [226, 152, 70],
  rival: [200, 62, 54],
  none: [122, 122, 126],
  dispute: [240, 214, 60],
};

export const RELATION_NAME: Record<RelationKind, string> = { ally: 'Ally', friend: 'On good terms', neutral: 'Neutral', tense: 'Tense', rival: 'Rival' };

/** The colour of a bloc: each its own hue, spaced by the golden angle. */
export const blocColor = (id: number): RGB => hslToRGB((id * 0.61803398875 + 0.33) % 1, 0.55, 0.5);

/** How two countries stand to each other, or undefined when they have no dealings. */
export function relationOf(d: DiplomacyData, a: number, b: number): Relation | undefined {
  const lo = Math.min(a, b);
  const hi = Math.max(a, b);
  return d.relations.find((r) => r.a === lo && r.b === hi);
}

/** The dispute a value of the layer stands for: those follow the country ids. */
export const disputeOf = (d: DiplomacyData, id: number): Dispute | undefined => d.disputes.find((q) => q.id === id && q.id > 0);

/**
 * The colour of every value of the layer. With no country picked each bloc
 * has its colour and the countries outside them are grey; with one picked
 * the others are coloured by how they stand to it. Disputed land is yellow.
 */
export function diplomacyPalette(d: DiplomacyData, selected: number | null): Map<number, RGB> {
  const palette = new Map<number, RGB>();
  for (const c of d.countries) {
    if (selected === null) palette.set(c.id, c.bloc ? blocColor(c.bloc) : RELATION_COLOR.neutral);
    else if (c.id === selected) palette.set(c.id, RELATION_COLOR.self);
    else palette.set(c.id, RELATION_COLOR[relationOf(d, selected, c.id)?.kind ?? 'none']);
  }
  for (const q of d.disputes) {
    if (q.id <= 0) continue;
    // With a country picked, only its own quarrels stand out.
    const own = selected === null || q.holder === selected || q.claimant === selected;
    palette.set(q.id, own ? RELATION_COLOR.dispute : (palette.get(q.holder) ?? RELATION_COLOR.none));
  }
  return palette;
}

export interface KeyItem {
  name: string;
  color: string;
  note?: string;
}

/** The key of the layer: the blocs and their members, or the kinds of relation of the country picked. */
export function diplomacyLegend(d: DiplomacyData, countries: CountryRow[], selected: number | null): { title: string; items: KeyItem[] } {
  const name = (id: number) => countries.find((c) => c.id === id)?.name ?? '';
  const disputed: KeyItem = { name: 'Disputed land', color: toHex(RELATION_COLOR.dispute), note: `${d.disputes.length}` };
  if (selected === null) {
    const out = d.countries.filter((c) => !c.bloc).length;
    return {
      title: 'Diplomacy · the blocs of allies · click a country to see its friends and foes',
      items: [
        ...d.blocs.map((b) => ({ name: `The ${b.name}`, color: toHex(blocColor(b.id)), note: b.members.map(name).slice(0, 4).join(', ') + (b.members.length > 4 ? ` and ${b.members.length - 4} more` : '') })),
        { name: 'In no bloc', color: toHex(RELATION_COLOR.neutral), note: `${out}` },
        ...(d.disputes.length ? [disputed] : []),
      ],
    };
  }
  const count = (kind: RelationKind) => d.relations.filter((r) => (r.a === selected || r.b === selected) && r.kind === kind).length;
  const kinds: RelationKind[] = ['ally', 'friend', 'neutral', 'tense', 'rival'];
  const own = d.disputes.filter((q) => q.holder === selected || q.claimant === selected).length;
  return {
    title: `Diplomacy · seen from ${name(selected)}`,
    items: [
      { name: name(selected), color: toHex(RELATION_COLOR.self) },
      ...kinds.map((k) => ({ name: RELATION_NAME[k], color: toHex(RELATION_COLOR[k]), note: `${count(k)}` })),
      { name: 'No dealings', color: toHex(RELATION_COLOR.none) },
      ...(own ? [{ ...disputed, note: `${own}` }] : []),
    ],
  };
}

/** The readout's line for a value of the layer; null on water and on land no country holds. */
export function diplomacyReadout(d: DiplomacyData, id: number, countries: CountryRow[], selected: number | null): string | null {
  const name = (c: number) => countries.find((r) => r.id === c)?.name ?? '';
  const q = disputeOf(d, id);
  if (q) return `Disputed: ${q.deposit || q.name} · held by ${name(q.holder)}, claimed by ${name(q.claimant)}`;
  const c = d.countries[id - 1];
  if (!c) return null;
  if (selected !== null && selected !== id) {
    const r = relationOf(d, selected, id);
    if (!r) return `${name(id)} · no dealings with ${name(selected)}`;
    return `${name(id)} · ${RELATION_NAME[r.kind].toLowerCase()} to ${name(selected)} (${signed(r.score)}): ${r.why[0]}`;
  }
  const bloc = c.bloc ? d.blocs[c.bloc - 1] : undefined;
  const rivals = c.rivals.length ? ` · ${c.rivals.length === 1 ? 'rival' : 'rivals'}: ${c.rivals.slice(0, 3).map(name).join(', ')}` : '';
  return `${name(id)} · ${bloc ? `the ${bloc.name}` : 'in no bloc'}${rivals}`;
}

export const signed = (score: number): string => (score > 0 ? `+${score}` : score < 0 ? `−${-score}` : '0');

/** One other country on a card: how it stands to the card's, and why. */
export interface Stance {
  id: number;
  name: string;
  kind: RelationKind;
  score: number;
  why: string;
}

/** What a country's card says of its diplomacy: a few sentences, and its allies, rivals and the rest, the closest first. Null when the server tells none. */
export function diplomacyOf(d: DiplomacyData | undefined, id: number, countries: CountryRow[]): { text: string; stances: Stance[]; disputes: Dispute[] } | null {
  const c = d?.countries[id - 1];
  if (!d || !c) return null;
  const name = (x: number) => countries.find((r) => r.id === x)?.name ?? '';
  const stances = d.relations
    .filter((r) => (r.a === id || r.b === id) && r.kind !== 'neutral')
    .map((r): Stance => {
      const other = r.a === id ? r.b : r.a;
      return { id: other, name: name(other), kind: r.kind, score: r.score, why: r.why.join(' · ') };
    })
    .sort((x, y) => y.score - x.score);
  return { text: c.text, stances, disputes: d.disputes.filter((q) => q.holder === id || q.claimant === id) };
}
