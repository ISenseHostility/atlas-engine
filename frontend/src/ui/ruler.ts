import type { JourneyProfile, Route } from '../api/client';
import { profileSVG, seasonRows, seasonSVG } from '../journey';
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
}

/** What the measure tool has to say: 'loading' while the server looks for the way, 'failed' when it could not be asked. */
export type RoadAnswer = Route | 'loading' | 'failed';

/** The measure tool's panel: which towns, how far as the crow flies, how far by road and by sea. */
export class Ruler {
  constructor(private root: HTMLElement, private actions: RulerActions) {
    root.hidden = true;
  }

  /** ends: the towns picked so far, none to two. names: the towns the way passes, in order. radiusKm: the planet's radius. */
  show(ends: Town[], road: RoadAnswer | null, names: string[] = [], radiusKm = RADIUS_KM, journey: JourneyProfile | null = null): void {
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
      else for (const line of routeRows(road, straight, names)) row(...line);
      if (journey && road && typeof road === 'object') for (const line of seasonRows(journey)) row(...line);
      parts.push(facts);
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
