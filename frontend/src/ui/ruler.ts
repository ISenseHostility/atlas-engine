import type { JourneyLog, JourneyProfile, Route } from '../api/client';
import { borderRows, nowRows, profileSVG, seasonRows, seasonSVG, uneasyBorders, type JourneyNow } from '../journey';
import { logLines, logRows } from '../weather';
import { crowKm, formatKm, RADIUS_KM, routeRows, type Town } from '../measure';
import { h } from './controls';
import { ICONS } from './icons';

export interface RulerActions {
  /** Forget the towns picked and start again. */
  restart(): void;
  /** Put the tool away. */
  close(): void;
  /** Show a town that was picked. */
  goTo(town: Town): void;
  /** Look for the way again, keeping out of these countries (by id); none for the direct way. */
  avoid(countries: number[]): void;
}

/** What the ruler knows of the moment a journey begins, and of the countries it may go round. */
export interface RulerNow {
  journey: JourneyNow;
  /** The countries the way keeps out of, by id. */
  avoid: number[];
  countryName(id: number): string;
  /** The journey followed day by day through the weather from the clock's moment; null until the server has it, or where it cannot. */
  log?: JourneyLog | null;
}

/** What the measure tool has to say: 'loading' while the server looks for the way, 'failed' when it could not be asked. */
export type RoadAnswer = Route | 'loading' | 'failed';

/** The measure tool's panel: which towns, how far as the crow flies, how far by road and by sea. */
export class Ruler {
  /** Whether the day-by-day list is unfolded: kept while the panel is drawn again. */
  private logOpen = false;

  constructor(private root: HTMLElement, private actions: RulerActions) {
    root.hidden = true;
  }

  /** ends: the towns picked so far, none to two. names: the towns the way passes, in order. radiusKm: the planet's radius. */
  show(ends: Town[], road: RoadAnswer | null, names: string[] = [], radiusKm = RADIUS_KM, journey: JourneyProfile | null = null, now: RulerNow | null = null): void {
    const head = h('header', 'card-head');
    const title = h('h2', '', 'Measure');
    const close = h('button', 'card-close');
    close.type = 'button';
    close.innerHTML = ICONS.close;
    close.setAttribute('aria-label', 'Put the measure tool away');
    close.title = 'Close';
    close.addEventListener('click', () => this.actions.close());
    head.append(title, close);
    const parts: HTMLElement[] = [head];

    const town = (t: Town) => {
      const b = h('button', 'card-link', t.name);
      b.type = 'button';
      b.title = `Show ${t.name}`;
      b.addEventListener('click', () => this.actions.goTo(t));
      return b;
    };
    const where = (t: Town) => (t.capital ? `capital of ${t.country}` : t.country ? `in ${t.country}` : 'in no country');

    if (ends.length === 0) {
      parts.push(h('p', 'card-note', 'Pick a town on the planet, then a second one. Every town is ringed while this tool is out.'));
    } else if (ends.length === 1) {
      const from = h('p', 'card-capital');
      from.append('From ', town(ends[0]), ` · ${where(ends[0])}`);
      parts.push(from, h('p', 'card-note', 'Now pick the town to measure to.'));
    } else {
      const [a, b] = ends;
      const pair = h('p', 'ruler-pair');
      pair.append(town(a), h('span', '', '→'), town(b));
      parts.push(pair);
      const facts = h('dl', 'card-facts');
      const row = (name: string, value: string, note = '') => {
        const dd = h('dd', '', value);
        if (note) dd.append(h('small', '', note));
        facts.append(h('dt', '', name), dd);
      };
      const straight = crowKm(a, b, radiusKm);
      row('As the crow flies', formatKm(straight));
      if (road === 'loading' || road === null) row('By road', '…');
      else if (road === 'failed') row('By road', 'unknown', 'The server did not answer.');
      else if (!road.found && now?.avoid.length) row('Going round', 'no way', `Nothing links these towns without crossing ${now.avoid.map(now.countryName).filter(Boolean).join(' or ') || 'that country'}.`);
      else for (const line of routeRows(road, straight, names)) row(...line);
      if (journey && road && typeof road === 'object') for (const line of seasonRows(journey)) row(...line);
      // The journey begun at the clock's day and hour: the tides at each quay, the nights, the borders.
      const log = journey && now?.log?.entries.length ? now.log : null;
      if (journey && now && road && typeof road === 'object') {
        // With the weather of each day known, the days are counted through it; else from the month's means.
        if (log) for (const line of [...logRows(log, now.journey.dayHours), ...borderRows(journey, now.countryName)]) row(...line);
        else for (const line of nowRows(journey, now.journey, now.countryName)) row(...line);
      }
      parts.push(facts);
      if (log && road && typeof road === 'object') {
        const fold = h('details', 'ruler-log') as HTMLDetailsElement;
        fold.open = this.logOpen;
        fold.addEventListener('toggle', () => (this.logOpen = fold.open));
        const { lines, skipped, head } = logLines(log);
        fold.append(h('summary', '', `Day by day · ${log.entries.length} ${log.entries.length === 1 ? 'day' : 'days'}`));
        const list = h('ol');
        lines.forEach((line, i) => {
          if (skipped && i === head) list.append(h('li', 'ruler-log-gap', `… ${skipped} days more …`));
          const li = h('li');
          const dot = h('i');
          dot.style.background = line.sky;
          li.append(dot, line.text);
          list.append(li);
        });
        fold.append(list);
        parts.push(fold);
      }
      if (now && road && typeof road === 'object') {
        // A way round an uneasy neighbour, and the way back to the direct road.
        const round = h('p', 'card-chips ruler-round');
        for (const b of journey ? uneasyBorders(journey) : []) {
          if (now.avoid.includes(b.to)) continue;
          const go = h('button', '', `Go round ${b.toName}`);
          go.type = 'button';
          go.title = `Look for a way that keeps out of ${b.toName}`;
          go.addEventListener('click', () => this.actions.avoid([...now.avoid, b.to]));
          round.append(go);
        }
        if (now.avoid.length) {
          const direct = h('button', '', 'Take the direct way');
          direct.type = 'button';
          direct.title = 'Forget the countries to keep out of';
          direct.addEventListener('click', () => this.actions.avoid([]));
          round.append(direct);
        }
        if (round.childElementCount) parts.push(round);
      }
      if (journey && road && typeof road === 'object') {
        // The heights along the way, and under them the days the journey takes in each month.
        const figure = h('figure', 'ruler-profile');
        const heights = h('div');
        heights.innerHTML = profileSVG(journey);
        figure.append(h('h3', 'eyebrow', 'Heights along the way'), heights);
        const bars = seasonSVG(journey);
        if (bars) {
          const year = h('div');
          year.innerHTML = bars;
          figure.append(h('h3', 'eyebrow', 'Days by month'), year, h('figcaption', '', 'Month 1 follows the northern spring equinox. Green is a clear road; other colours are snow, mud, heat, ice or storms.'));
        }
        parts.push(figure);
      }
      const again = h('button', 'btn', 'Measure another');
      again.type = 'button';
      again.addEventListener('click', () => this.actions.restart());
      parts.push(again);
    }
    this.root.replaceChildren(...parts);
    this.root.hidden = false;
  }

  hide(): void {
    this.root.hidden = true;
  }
}
