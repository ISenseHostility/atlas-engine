// The beasts and plants of a world: the key of the realms layer, what lives
// at a place as the readout says it, and a country's kinds for its card.
// The server makes the bestiary; this file only says it. Free of rendering,
// so it can be tested.

import type { Realm, Species } from './api/client';
import { OKABE_ITO } from './palettes';

/** The colours the land realms take in turn: far apart from each other, and none a sea's blue. */
export const REALM_COLORS = ['#c9703d', '#6f9e4c', '#b9a23a', '#8a5fa8', '#c2556b', '#3f9d8f', '#a87f52', '#7d8cc4', '#d08fb0', '#5d7a3a', '#b0562f', '#8f8f6a'];
const SAFE_COLORS = [OKABE_ITO.orange, OKABE_ITO.green, OKABE_ITO.yellow, OKABE_ITO.purple, OKABE_ITO.vermillion, OKABE_ITO.sky, '#b5b5b5', '#5a5a5a'];

/** A realm's colour on the map: by its place among the land realms. The seas have none. */
export function realmColor(realm: Realm, safe = false): string | null {
  if (realm.sea) return null;
  const from = safe ? SAFE_COLORS : REALM_COLORS;
  return from[(realm.id - 1) % from.length];
}

const kinds = (n: number): string => `${n} ${n === 1 ? 'kind' : 'kinds'}`;

/** The key of the realms layer: a land realm an entry, with how many kinds live in it. */
export function realmLegend(realms: Realm[], safe = false): { id: number; name: string; color: string; note: string }[] {
  return realms
    .filter((r) => !r.sea)
    .map((r) => ({ id: r.id, name: r.name.replace(/^./, (c) => c.toUpperCase()), color: realmColor(r, safe)!, note: kinds(r.species) }));
}

/** "veshkar (grey antelope)": a kind as a list names it. */
export const called = (s: Pick<Species, 'name' | 'common'>): string => `${s.name} (${s.common})`;

const DANGER = ['', '', 'dangerous', 'deadly'];

/** All there is to say of a kind in a line, for a tooltip: what it is, what its name says, what people have of it. */
export function speciesTitle(s: Species): string {
  const name = s.name.replace(/^./, (c) => c.toUpperCase());
  const says = s.meaning ? `“${s.meaning}” in ${s.people || 'the tongue of the land'}` : s.people ? `a ${s.people} name` : '';
  return [`${name}: ${s.common}`, says, s.use, DANGER[s.danger] ?? ''].filter(Boolean).join(' · ');
}

/** Some kinds in a line: the first few by name, and how many more there are. */
export function kindsText(list: Species[], most = 3): string {
  if (!list.length) return '';
  const shown = list.slice(0, most).map(called).join(', ');
  return list.length > most ? `${shown} and ${list.length - most} more` : shown;
}

/** The readout's rows for what lives at a place: the beasts, then the plants, then the monsters. */
export function wildlifeRows(list: Species[], most = 3): [string, string][] {
  const rows: [string, string][] = [];
  const beasts = list.filter((s) => !s.plant && !s.monster);
  const plants = list.filter((s) => s.plant);
  const monsters = list.filter((s) => s.monster);
  // The dangerous first: they are what a traveller asks after.
  beasts.sort((a, b) => b.danger - a.danger);
  monsters.sort((a, b) => b.danger - a.danger);
  if (beasts.length) rows.push(['Beasts', kindsText(beasts, most)]);
  if (plants.length) rows.push(['Plants', kindsText(plants, most)]);
  if (monsters.length) rows.push(['Monsters', kindsText(monsters, most)]);
  return rows;
}

/** How many of each a world has, for the key of the realms: "189 beasts, 103 plants and 121 monsters". */
export function bestiaryCount(list: Species[]): string {
  const monsters = list.filter((s) => s.monster).length;
  const plants = list.filter((s) => s.plant).length;
  const beasts = list.length - plants - monsters;
  return monsters ? `${beasts} beasts, ${plants} plants and ${monsters} monsters` : `${beasts} beasts and ${plants} plants`;
}

/** A country's kinds for its card: the widest ranging beasts, plants and monsters, each with what a tooltip says of it. */
export function cardKinds(list: Species[], beasts = 6, plants = 4, monsters = 4): { heading: string; items: { text: string; title: string; danger: boolean }[] }[] {
  const item = (s: Species) => ({ text: called(s), title: speciesTitle(s), danger: s.danger >= 2 });
  const out = [
    { heading: 'Beasts', items: list.filter((s) => !s.plant && !s.monster).slice(0, beasts).map(item) },
    { heading: 'Plants', items: list.filter((s) => s.plant).slice(0, plants).map(item) },
    { heading: 'Monsters', items: list.filter((s) => s.monster).slice(0, monsters).map(item) },
  ];
  return out.filter((group) => group.items.length > 0);
}
