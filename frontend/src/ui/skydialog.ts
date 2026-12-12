// The night sky over a town, in a dialog: a chart of the stars as they
// stand there at an hour of a day, joined up and named as a people of the
// world does, and what that people calls the rest of its sky. The server
// draws the chart; this dialog asks for it and saves it.

import type { Calendar, CultureRow, Sky } from '../api/client';
import { SKY_HOUR_STEPS, skyDayText, skyFileName, skyHourText, skyLoreLines, skyTownNamed, type SkyTown } from '../sky';
import { h } from './controls';

/** What the dialog is opened with. */
export interface SkyAsk {
  towns: SkyTown[];
  cultures: CultureRow[];
  calendar: Calendar | undefined;
  /** The town to begin with; the first of the list when missing. */
  town?: string;
  /** The day to begin with, and the one "tonight" goes back to: days from a spring equinox of the north. */
  day: number;
  /** The address of a chart, and the stars and their names once the server has said them. */
  chartURL(town: SkyTown, day: number, time: number, culture: number, width?: number): string;
  sky(): Promise<Sky | null>;
}

export interface SkyDialog {
  open(ask: SkyAsk): void;
  close(): void;
}

export function createSkyDialog(parent: HTMLElement, download: (url: string, name?: string) => void): SkyDialog {
  const dialog = h('dialog', 'sky-dialog');
  dialog.setAttribute('aria-labelledby', 'sky-heading');
  const head = h('div', 'atlas-head');
  const heading = h('h2', '', 'The night sky');
  heading.id = 'sky-heading';
  const close = h('button', 'btn icon', '✕');
  close.type = 'button';
  close.setAttribute('aria-label', 'Close');
  close.addEventListener('click', () => dialog.close());
  head.append(heading, close);

  const field = (label: string, control: HTMLElement, says?: HTMLElement) => {
    const wrap = h('label', 'sky-field');
    const top = h('span', 'sky-label', label);
    if (says) top.append(' ', says);
    wrap.append(top, control);
    return wrap;
  };
  const townInput = h('input');
  townInput.type = 'text';
  townInput.autocomplete = 'off';
  townInput.spellcheck = false;
  townInput.setAttribute('list', 'sky-towns');
  const townList = h('datalist');
  townList.id = 'sky-towns';
  const cultureSel = h('select');
  const dayInput = h('input');
  dayInput.type = 'range';
  dayInput.min = '0';
  dayInput.step = '1';
  const daySays = h('small', '');
  const hourInput = h('input');
  hourInput.type = 'range';
  hourInput.min = '0';
  hourInput.max = String(SKY_HOUR_STEPS - 1);
  hourInput.step = '1';
  const hourSays = h('small', '');
  const controls = h('div', 'sky-controls');
  controls.append(field('Town', townInput), field('Named as by', cultureSel), field('When', dayInput, daySays), field('Hour there', hourInput, hourSays), townList);

  const figure = h('div', 'sky-figure');
  const chart = h('img');
  chart.alt = '';
  chart.decoding = 'async';
  figure.append(chart);
  const lore = h('dl', 'sky-lore');
  const hint = h('p', 'hint', 'North is up and east to the left, as the sky looks lying on your back. The dotted line is the road the star takes through the year.');
  const save = h('button', 'btn');
  save.type = 'button';
  save.textContent = 'Save as SVG';
  save.title = 'Save the chart as a drawing that stays sharp at any size';
  const now = h('button', 'btn');
  now.type = 'button';
  now.textContent = 'Tonight on the clock';
  now.title = 'The day the clock of the planet is on, at midnight in the town';
  const foot = h('div', 'plan-foot');
  const buttons = h('div', 'plan-buttons');
  buttons.append(now, save);
  foot.append(hint, buttons);
  dialog.append(head, controls, figure, lore, foot);
  parent.append(dialog);

  let ask: SkyAsk | null = null;
  let town: SkyTown | null = null;
  let stars: Sky | null = null;
  /** The year the day slider runs through: the day of the chart is in it. */
  let yearStart = 0;
  let timer = 0;

  const yearDays = () => (ask?.calendar && ask.calendar.yearDays > 0 ? ask.calendar.yearDays : 360);
  const day = () => yearStart + Number(dayInput.value);
  const time = () => Number(hourInput.value) / SKY_HOUR_STEPS;
  const culture = () => Number(cultureSel.value) || 0;

  const paintLore = () => {
    const mine = stars?.lore.find((l) => l.culture === culture());
    const rows: HTMLElement[] = [];
    for (const line of skyLoreLines(mine)) rows.push(h('dt', '', line.head), h('dd', '', line.text));
    lore.replaceChildren(...rows);
    lore.hidden = rows.length === 0;
  };

  const paint = () => {
    if (!ask || !town) return;
    daySays.textContent = skyDayText(ask.calendar, day());
    hourSays.textContent = skyHourText(time(), ask.calendar);
    heading.textContent = `The night sky over ${town.name}`;
    chart.alt = `The stars over ${town.name}`;
    // The sliders move faster than a chart is drawn: the last one asked for is the one shown.
    window.clearTimeout(timer);
    const url = ask.chartURL(town, day(), time(), culture());
    timer = window.setTimeout(() => {
      chart.src = url;
    }, 60);
    paintLore();
  };

  const pickTown = (name: string, withCulture = true): boolean => {
    if (!ask) return false;
    const found = skyTownNamed(ask.towns, name);
    if (!found) return false;
    town = found;
    townInput.value = found.name;
    // A town is shown first as its own people name the sky.
    if (withCulture && found.culture > 0 && [...cultureSel.options].some((o) => Number(o.value) === found.culture)) cultureSel.value = String(found.culture);
    return true;
  };

  townInput.addEventListener('change', () => {
    if (pickTown(townInput.value)) paint();
    else if (town) townInput.value = town.name;
  });
  townInput.addEventListener('focus', () => townInput.select());
  cultureSel.addEventListener('change', paint);
  dayInput.addEventListener('input', paint);
  hourInput.addEventListener('input', paint);
  now.addEventListener('click', () => {
    if (!ask) return;
    const today = Math.max(0, Math.floor(ask.day));
    yearStart = Math.floor(today / yearDays()) * yearDays();
    dayInput.value = String(today - yearStart);
    hourInput.value = '0';
    paint();
  });
  save.addEventListener('click', () => {
    if (!ask || !town) return;
    download(ask.chartURL(town, day(), time(), culture(), 1600), skyFileName(town.name, day()));
  });
  dialog.addEventListener('keydown', (e) => {
    if (e.key !== 'Escape') return;
    e.preventDefault();
    e.stopPropagation();
    dialog.close();
  });
  dialog.addEventListener('click', (e) => {
    if (e.target === dialog) dialog.close();
  });

  return {
    open(next) {
      ask = next;
      stars = null;
      townList.replaceChildren(
        ...next.towns.slice(0, 400).map((t) => {
          const o = h('option');
          o.value = t.name;
          return o;
        }),
      );
      const none = h('option', '', 'No one: the stars alone');
      none.value = '0';
      cultureSel.replaceChildren(
        ...next.cultures.map((c) => {
          const o = h('option', '', `The ${c.name}`);
          o.value = String(c.id);
          return o;
        }),
        none,
      );
      const today = Math.max(0, Math.floor(next.day));
      yearStart = Math.floor(today / yearDays()) * yearDays();
      dayInput.max = String(Math.max(1, Math.ceil(yearDays()) - 1));
      dayInput.value = String(today - yearStart);
      // Midnight in the town: the middle of its night.
      hourInput.value = '0';
      if (!pickTown(next.town ?? '') && next.towns.length) pickTown(next.towns[0].name);
      if (!town) return;
      paint();
      void next.sky().then((got) => {
        if (ask !== next) return;
        stars = got;
        paintLore();
      });
      if (!dialog.open) dialog.showModal();
    },
    close() {
      if (dialog.open) dialog.close();
    },
  };
}
