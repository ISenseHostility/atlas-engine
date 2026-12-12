import type { Dispute, LoreSection } from '../api/client';
import { formatDensity, formatPeople, listNames, toHex, type CountryFacts, type Spot } from '../countries';
import { RELATION_COLOR, RELATION_NAME, signed, type Stance } from '../diplomacy';
import { stateLine, type StateFacts } from '../erastate';
import { foldLine, sectionSize } from '../lore';
import { meaningText } from '../peoples';
import { sharesText } from '../resources';
import { h } from './controls';
import { ICONS } from './icons';
import { areaText, distanceText, heightText } from '../units';

export interface CardActions {
  /** Show a place of the country: fly there and mark it. */
  goTo(spot: Spot, town: boolean): void;
  /** Open the chart of the night sky over a town. */
  sky(town: string): void;
  /** Open a neighbour's card. */
  openCountry(id: number): void;
  /** Open the card of another state of the era on the timeline, by its polity. */
  openState(polity: number): void;
  close(): void;
  /** Open the Edit tool on the country's name or on its capital's. */
  rename(what: 'country' | 'capital', id: number): void;
}

/** Which of a country's names can be changed by hand. */
export interface CardEdits {
  country: boolean;
  capital: boolean;
}

/** A small pencil beside a name: it opens the Edit tool on that name. */
function pencil(name: string, onClick: () => void): HTMLButtonElement {
  const b = h('button', 'card-edit');
  b.type = 'button';
  b.innerHTML = ICONS.pencil;
  b.title = `Rename ${name}`;
  b.setAttribute('aria-label', `Rename ${name}`);
  b.addEventListener('click', onClick);
  return b;
}

/** A button that reads as a name in running text. */
function link(text: string, title: string, onClick: () => void): HTMLButtonElement {
  const b = h('button', 'card-link', text);
  b.type = 'button';
  b.title = title;
  b.addEventListener('click', onClick);
  return b;
}

/** A town's name as a link that remembers where the town is, so its past can be looked up. */
function townLink(town: Spot, onClick: () => void): HTMLButtonElement {
  const b = link(town.name, `Show ${town.name}`, onClick);
  b.dataset.town = '1';
  b.dataset.lon = String(town.lon);
  b.dataset.lat = String(town.lat);
  return b;
}

/** How many of a country's ports the card names before it counts the rest. */
const TOP_PORTS = 6;

/** The card of the country that was clicked: its people, language, towns, neighbours, highest point, longest river, resources and ports. */
export class Card {
  private shown: number | null = null;
  private shownState: number | null = null;

  constructor(private root: HTMLElement, private actions: CardActions) {
    root.hidden = true;
  }

  /** The id of the country on the card, or null when it is closed or tells of a state of the past. */
  get country(): number | null {
    return this.shown;
  }

  /** The polity of the state of the past on the card, or null. */
  get polity(): number | null {
    return this.shownState;
  }

  /** The card of a state in an era of the past: its seat and ruler then, its towns then, what the history tells of it in that era, and who it stood with and against. */
  showState(f: StateFacts): void {
    this.shown = null;
    this.shownState = f.polity;
    const head = h('header', 'card-head');
    const swatch = h('i', 'card-swatch');
    swatch.style.background = f.color;
    const close = h('button', 'card-close');
    close.type = 'button';
    close.innerHTML = ICONS.close;
    close.setAttribute('aria-label', `Close the card of ${f.name}`);
    close.title = 'Close';
    close.addEventListener('click', () => this.actions.close());
    head.append(swatch, h('h2', '', f.name), close);

    const when = h('p', 'card-note card-era', stateLine(f));
    const seat = h('p', 'card-capital');
    seat.append('Seat ', townLink(f.seat, () => this.actions.goTo(f.seat, true)));
    if (f.seat.people > 0) seat.append(` · ${formatPeople(f.seat.people)} people then`);

    const facts = h('dl', 'card-facts');
    const row = (name: string, value: string, note = '') => {
      const dd = h('dd', '', value);
      if (note) dd.append(h('small', '', note));
      facts.append(h('dt', '', name), dd);
    };
    if (f.ruler) row('Ruler', f.ruler, 'who ruled it then');
    row('Area', areaText(f.areaKm2), `${f.heldPct >= 10 ? f.heldPct.toFixed(0) : f.heldPct.toFixed(1)}% of the land states held · ${f.provinces} ${f.provinces === 1 ? 'province' : 'provinces'}`);
    if (f.language) row('Language', f.language);
    row('Held land', f.span, f.today);

    const parts: HTMLElement[] = [head, when, seat, facts];
    if (f.towns.length) {
      const list = h('ul', 'card-cities');
      for (const town of f.towns) {
        const item = h('li');
        item.append(townLink(town, () => this.actions.goTo(town, true)), h('span', '', `${formatPeople(town.people)}${town.lost ? ' · gone today' : ''}`));
        list.append(item);
      }
      const more = f.townCount - 1 - f.towns.length;
      parts.push(h('h3', 'eyebrow', more > 0 ? `Its towns then · ${more} more` : 'Its towns then'), list);
    }
    if (f.events.length) {
      const list = h('ol', 'card-events');
      for (const ev of f.events) {
        const item = h('li');
        item.append(link(ev.text, 'Show where', () => this.actions.goTo({ name: '', lon: ev.lon, lat: ev.lat }, false)));
        list.append(item);
      }
      parts.push(h('h3', 'eyebrow', 'In this era'), list);
    }
    if (f.stances.length) {
      const block = h('section', 'card-diplomacy');
      const list = h('ul', 'card-stances');
      for (const s of f.stances) {
        const item = h('li');
        const dot = h('i', 'card-dot');
        dot.style.background = toHex(RELATION_COLOR[s.kind]);
        item.append(dot, link(s.name, `Open the card of ${s.name}`, () => this.actions.openState(s.polity)), h('span', '', RELATION_NAME[s.kind]), h('small', '', s.why));
        list.append(item);
      }
      block.append(h('h3', 'eyebrow', 'Friends and foes then'), list);
      parts.push(block);
    } else {
      parts.push(h('p', 'card-note', 'The history tells of no dealings with other states in this era.'));
    }
    this.root.replaceChildren(...parts);
    this.root.setAttribute('aria-label', `${f.name}, a state of the past`);
    this.root.hidden = false;
    this.root.scrollTop = 0;
  }

  /** edits says which names get a pencil; none when the server takes no hand edits. */
  show(f: CountryFacts, edits: CardEdits = { country: false, capital: false }, flag = ''): void {
    this.shown = f.id;
    this.shownState = null;
    const head = h('header', 'card-head');
    // Its flag where the server draws one, else a swatch of its map colour.
    const swatch = h('i', 'card-swatch');
    swatch.style.background = f.color;
    let mark: HTMLElement = swatch;
    if (flag) {
      const img = h('img', 'card-flag');
      img.src = flag;
      img.alt = `Flag of ${f.name}`;
      img.width = 36;
      img.height = 24;
      img.addEventListener('error', () => img.replaceWith(swatch), { once: true });
      mark = img;
    }
    const title = h('h2', '', f.name);
    const close = h('button', 'card-close');
    close.type = 'button';
    close.innerHTML = ICONS.close;
    close.setAttribute('aria-label', `Close the card of ${f.name}`);
    close.title = 'Close';
    close.addEventListener('click', () => this.actions.close());
    head.append(mark, title);
    if (edits.country) head.append(pencil(f.name, () => this.actions.rename('country', f.id)));
    head.append(close);

    const capital = h('p', 'card-capital');
    capital.append('Capital ', townLink(f.capital, () => this.actions.goTo(f.capital, true)));
    if (edits.capital) capital.append(' ', pencil(f.capital.name, () => this.actions.rename('capital', f.id)));
    if (f.capital.meaning) capital.append(` ${meaningText(f.capital.meaning)}`);
    if (f.capital.people > 0) capital.append(` · ${formatPeople(f.capital.people)} people`);
    capital.append(' · ', link('night sky', `A chart of the stars over ${f.capital.name}, named as its people name them`, () => this.actions.sky(f.capital.name)));

    const facts = h('dl', 'card-facts');
    const row = (name: string, ...value: (string | Node)[]) => {
      const dd = h('dd');
      dd.append(...value);
      facts.append(h('dt', '', name), dd);
    };
    const small = (text: string) => h('small', '', text);

    if (f.people > 0) {
      row('People', formatPeople(f.people), small(`${f.worldPct >= 10 ? f.worldPct.toFixed(0) : f.worldPct.toFixed(1)}% of the world · ${formatDensity(f.density)}`));
    }
    row('Area', areaText(f.areaKm2), small(`${f.landlocked ? 'Landlocked' : 'On the sea'} · habitability ${f.habitability.toFixed(2)}`));
    if (f.language) {
      const shared = f.language.sharedWith.length ? `Shared with ${listNames(f.language.sharedWith, 'other countries')}` : 'Spoken nowhere else';
      const notes = [small(`${formatPeople(f.language.speakers)} speakers · ${shared}`)];
      if (f.language.origin) notes.push(small(f.language.origin));
      if (f.language.words.length) {
        // A few of its words, folded away: the names on the map are made of them.
        const words = h('details', 'card-words');
        words.append(h('summary', '', 'Some of its words'), h('p', '', f.language.words.join(' · ')));
        notes.push(words);
      }
      row('Language', f.language.name, ...notes);
    }
    if (f.peak) {
      const peak = f.peak;
      row('Highest point', link(peak.name, `Show ${peak.name}`, () => this.actions.goTo(peak, false)), small(`${peak.meaning ? `${meaningText(peak.meaning)} · ` : ''}${heightText(peak.height)}${peak.range ? ` · in the ${peak.range}` : ''}`));
    }
    if (f.river) {
      const river = f.river;
      const whole = river.totalKm > river.km * 1.02 ? ` of its ${distanceText(river.totalKm)}` : '';
      row('Longest river', link(river.name, `Show the ${river.name}`, () => this.actions.goTo(river, false)), small(`${distanceText(river.km)} here${whole}`));
    } else {
      row('Longest river', small('No named river'));
    }
    // The next three are only there when the server said something about them.
    if (f.resources) {
      if (f.resources.length) row('Resources', sharesText(f.resources));
      else row('Resources', small('Under 1% of the world’s'));
    }
    if (f.deposits) {
      if (f.deposits.length) {
        row(
          'Deposits',
          ...f.deposits.flatMap((d) => [link(d.name, `Show ${d.name}`, () => this.actions.goTo(d, false)), small(d.disputedWith ? `${d.what} · disputed with ${d.disputedWith}` : d.what)]),
        );
      } else {
        row('Deposits', small('None'));
      }
    }
    if (f.ports) {
      if (f.ports.length) {
        const named = f.ports.slice(0, TOP_PORTS);
        const more = f.ports.length - named.length;
        row(
          'Ports',
          ...named.flatMap((p, k) => {
            // A name and the comma after it stay on one line.
            const item = h('span', 'card-item');
            item.append(link(p.name, `Show ${p.name}`, () => this.actions.goTo(p, true)), k < named.length - 1 ? ',' : '');
            return k < named.length - 1 ? [item, ' '] : [item];
          }),
          ...(more > 0 ? [small(`and ${more} more`)] : []),
        );
      } else {
        row('Ports', small(f.landlocked ? 'None, it is landlocked' : 'None'));
      }
    }

    const parts: HTMLElement[] = [head, capital, facts];
    const section = (titleText: string, list: HTMLElement) => parts.push(h('h3', 'eyebrow', titleText), list);

    if (f.cities.length) {
      const list = h('ul', 'card-cities');
      for (const city of f.cities) {
        const item = h('li');
        item.append(townLink(city, () => this.actions.goTo(city, true)), h('span', '', formatPeople(city.people)));
        list.append(item);
      }
      const more = f.cityCount - f.cities.length;
      section(more > 0 ? `Largest cities · ${more} more` : f.cityCount === 1 ? 'Its city' : 'Cities', list);
    }

    if (f.neighbours.length) {
      const list = h('div', 'card-chips');
      for (const n of f.neighbours) {
        const chip = h('button', '', n.name);
        chip.type = 'button';
        chip.title = `Open the card of ${n.name}`;
        chip.addEventListener('click', () => this.actions.openCountry(n.id));
        list.append(chip);
      }
      section(f.neighbours.length === 1 ? 'Its neighbour' : `${f.neighbours.length} neighbours`, list);
    } else {
      parts.push(h('p', 'card-note', f.landlocked ? 'No country borders it.' : 'An island state: no land borders.'));
    }

    this.root.replaceChildren(...parts);
    this.root.setAttribute('aria-label', `${f.name}, a country`);
    this.root.hidden = false;
    this.root.scrollTop = 0;
  }

  /** The climate chart of the capital, under the facts. */
  /** Adds rows to the card's facts, as the trade and the faiths add theirs once they are known. */
  addFacts(rows: [string, string, string][]): void {
    const facts = this.root.querySelector('.card-facts');
    if (!facts) return;
    for (const [name, value, note] of rows) {
      const dd = h('dd');
      dd.append(value);
      if (note) dd.append(h('small', '', note));
      facts.append(h('dt', '', name), dd);
    }
  }

  /** The country's own history under its facts: how it came to be, who else held its land, and the events that name it. */
  setHistory(text: string, lines: { text: string; lon: number; lat: number }[], rulers: string[]): void {
    this.root.querySelector('.card-history')?.remove();
    const block = h('section', 'card-history');
    block.append(h('h3', 'eyebrow', 'History'), h('p', '', text));
    if (rulers.length) block.append(h('p', 'card-note', `Its land has also been held by ${listNames(rulers, 'other states')}.`));
    if (lines.length) {
      const fold = h('details', 'card-words');
      const list = h('ol', 'card-events');
      for (const line of lines) {
        const item = h('li');
        item.append(link(line.text, 'Show where', () => this.actions.goTo({ name: line.text.split(' · ')[0], lon: line.lon, lat: line.lat }, false)));
        list.append(item);
      }
      fold.append(h('summary', '', `${lines.length} ${lines.length === 1 ? 'event names it' : 'events name it'}`), list);
      block.append(fold);
    }
    const facts = this.root.querySelector('.card-facts');
    if (facts) facts.after(block);
    else this.root.append(block);
  }

  /**
   * Who rules the country, and folded away the list of all who did. The list
   * is fetched when the fold is first opened: load gives it house by house.
   */
  setRuler(ruler: string, note: string, load: () => Promise<{ house: string; lines: string[] }[]>): void {
    for (const old of this.root.querySelectorAll('.card-ruler')) old.remove();
    const facts = this.root.querySelector('.card-facts');
    if (!facts) return;
    const dd = h('dd', 'card-ruler');
    dd.append(ruler, h('small', '', note));
    const fold = h('details', 'card-words');
    const body = h('div', 'card-reigns');
    fold.append(h('summary', '', 'All its rulers'), body);
    let asked = false;
    fold.addEventListener('toggle', () => {
      if (!fold.open || asked) return;
      asked = true;
      body.textContent = 'Reading the reign list…';
      load().then(
        (houses) => {
          body.replaceChildren();
          for (const house of houses) {
            if (house.house) body.append(h('h4', '', house.house));
            const list = h('ol', 'card-events');
            for (const line of house.lines) list.append(h('li', '', line));
            body.append(list);
          }
        },
        () => {
          asked = false;
          body.textContent = 'The reign list could not be read.';
        },
      );
    });
    dd.append(fold);
    const dt = h('dt', 'card-ruler', 'Ruler');
    facts.prepend(dt, dd);
  }

  /** Where the country stands: a few sentences, the countries it is close to or at odds with, and the land it quarrels over. */
  setDiplomacy(d: { text: string; stances: Stance[]; disputes: Dispute[] }): void {
    this.root.querySelector('.card-diplomacy')?.remove();
    const block = h('section', 'card-diplomacy');
    block.append(h('h3', 'eyebrow', 'Diplomacy'), h('p', '', d.text));
    if (d.stances.length) {
      const list = h('ul', 'card-stances');
      for (const s of d.stances) {
        const item = h('li');
        const dot = h('i', 'card-dot');
        dot.style.background = toHex(RELATION_COLOR[s.kind]);
        const chip = link(s.name, `Open the card of ${s.name}`, () => this.actions.openCountry(s.id));
        item.append(dot, chip, h('span', '', `${RELATION_NAME[s.kind]} · ${signed(s.score)}`), h('small', '', s.why));
        list.append(item);
      }
      block.append(list);
    }
    for (const q of d.disputes) {
      const line = h('p', 'card-note');
      line.append('Disputed: ', link(q.deposit || q.name, 'Show where', () => this.actions.goTo({ name: q.deposit || q.name, lon: q.lon, lat: q.lat }, false)), ` · ${q.reason}`);
      block.append(line);
    }
    const after = this.root.querySelector('.card-history') ?? this.root.querySelector('.card-facts');
    if (after) after.after(block);
    else this.root.append(block);
  }

  /**
   * The tides at the country's harbours: how the water runs through the
   * clock's day, and when it stands high and low. An empty list takes the
   * section away.
   */
  setTides(heading: string, ports: { name: string; lon: number; lat: number; range: string; table: string; now: string; curve: string }[]): void {
    const old = this.root.querySelector('.card-tides');
    if (!ports.length) {
      old?.remove();
      return;
    }
    const block = h('section', 'card-tides');
    block.append(h('h3', 'eyebrow', heading));
    for (const p of ports) {
      const item = h('div', 'card-tide');
      const head = h('p', 'card-tide-port');
      head.append(link(p.name, 'Show where', () => this.actions.goTo({ name: p.name, lon: p.lon, lat: p.lat }, false)), ` · ${p.range}`);
      const curve = h('div', 'card-tide-curve');
      curve.innerHTML = p.curve;
      item.append(head, curve, h('p', 'card-note', p.now ? `${p.table} · now ${p.now}` : p.table));
      block.append(item);
    }
    if (old) {
      old.replaceWith(block);
      return;
    }
    const after = this.root.querySelector('.card-diplomacy') ?? this.root.querySelector('.card-history') ?? this.root.querySelector('.card-facts');
    if (after) after.after(block);
    else this.root.append(block);
  }

  /** Gives each town named on the card its past as a tooltip, where past knows one. */
  describeTowns(past: (name: string, lon: number, lat: number) => string | undefined): void {
    for (const node of this.root.querySelectorAll<HTMLButtonElement>('button[data-town]')) {
      const text = past(node.textContent ?? '', Number(node.dataset.lon), Number(node.dataset.lat));
      if (text) node.title = text;
    }
  }

  /**
   * The country's name as its people write it, with the name of their
   * script, and a switch that letters the flag in it too. svg is the name
   * drawn; it is built from numbers and the server's paths only.
   */
  setWriting(svg: string, line: string, note: string, lettered: boolean, onLettered: (on: boolean) => void): void {
    this.root.querySelector('.card-writing')?.remove();
    if (!svg) return;
    const block = h('section', 'card-writing');
    const pic = h('div', 'card-script');
    pic.innerHTML = svg;
    pic.title = note;
    const label = h('label', 'card-check');
    const input = h('input');
    input.type = 'checkbox';
    input.checked = lettered;
    input.addEventListener('change', () => onLettered(input.checked));
    label.append(input, h('span', '', 'Write it on the flag'));
    label.title = 'Letters the flags of this world with the name of each country, in its own script.';
    block.append(h('h3', 'eyebrow', 'Writing'), pic, h('p', 'card-note', line), label);
    const after = this.root.querySelector('.card-facts');
    if (after) after.after(block);
    else this.root.append(block);
  }

  /** Shows another picture of the flag on the card. */
  setFlag(url: string): void {
    const img = this.root.querySelector<HTMLImageElement>('img.card-flag');
    if (img) img.src = url;
  }

  /** The beasts and plants of the country: a line of names for each group, each name with what there is to say of it. */
  setWildlife(groups: { heading: string; items: { text: string; title: string; danger: boolean }[] }[]): void {
    this.root.querySelector('.card-wildlife')?.remove();
    if (!groups.length) return;
    const block = h('section', 'card-wildlife');
    block.append(h('h3', 'eyebrow', 'Beasts and plants'));
    for (const group of groups) {
      const line = h('p', 'card-note');
      line.append(`${group.heading}: `);
      group.items.forEach((item, i) => {
        const name = h('span', item.danger ? 'card-kind card-kind-danger' : 'card-kind', item.text);
        name.title = item.title;
        line.append(name, i < group.items.length - 1 ? ', ' : '');
      });
      block.append(line);
    }
    const after = this.root.querySelector('.card-climate') ?? this.root.querySelector('.card-facts');
    if (after) after.after(block);
    else this.root.append(block);
  }

  /** What the lore says of the country: a block to a subject, its facts and its lines, the long ones folded away. */
  setLore(sections: LoreSection[], more?: (key: string) => void): void {
    this.root.querySelectorAll('.card-lore').forEach((n) => n.remove());
    const blocks: HTMLElement[] = [];
    for (const s of sections) {
      if (!sectionSize(s)) continue;
      const block = h('section', 'card-lore');
      const title = h('h3', 'eyebrow', s.title);
      if (more) {
        const open = h('button', 'card-lore-more', 'Codex');
        open.type = 'button';
        open.title = `Open the Codex at ${s.title}`;
        open.addEventListener('click', () => more(s.key));
        title.append(' ', open);
      }
      block.append(title);
      if (s.facts?.length) {
        const facts = h('dl', 'card-lore-facts');
        for (const [name, value] of s.facts) facts.append(h('dt', '', name), h('dd', '', value));
        block.append(facts);
      }
      for (const line of s.lines ?? []) {
        const { head, rest } = foldLine(line);
        if (!rest) {
          block.append(h('p', 'card-note', head));
          continue;
        }
        const fold = h('details', 'card-lore-fold');
        fold.append(h('summary', '', head), h('p', 'card-note', rest));
        block.append(fold);
      }
      blocks.push(block);
    }
    this.root.append(...blocks);
  }

  setClimate(svg: string, caption: string, capital: string): void {
    this.root.querySelector('.card-climate')?.remove();
    const figure = h('figure', 'card-climate');
    const pic = h('div', 'card-climate-svg');
    pic.innerHTML = svg;
    figure.append(h('h3', 'eyebrow', `Climate at ${capital}`), pic, h('figcaption', '', caption));
    const facts = this.root.querySelector('.card-facts');
    if (facts) facts.after(figure);
    else this.root.append(figure);
  }

  hide(): void {
    this.shown = null;
    this.shownState = null;
    this.root.hidden = true;
  }
}
