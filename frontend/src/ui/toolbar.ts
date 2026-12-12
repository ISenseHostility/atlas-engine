import { CLOCK_STEPS, clockText } from '../daytime';
import { moonText, phaseIconSVG, type MoonNow } from '../moons';
import { eclipseText, type Eclipse } from '../eclipses';
import { monthCaption, MONTHS, monthSeason, monthStop, stopMonth } from '../months';
import { ICONS } from './icons';
import { h, segmented, select, toggle, type Control } from './controls';
import { LAYERS, type ViewState } from './stages';

/** The strip over the planet: which view, which layer, which season or month, what is drawn on top. */
export class Toolbar {
  private controls: Control[] = [];
  private monthBox = h('label', 'toolbar-field month');
  private clockBox = h('div', 'toolbar-field clock');
  private clockControl: Control = { element: this.clockBox, refresh: () => {} };

  /** layers: the entries of the layer menu, when the server cannot fill all of LAYERS. */
  constructor(
    root: HTMLElement,
    view: ViewState,
    onChange: (key: keyof ViewState) => void,
    layers: [string, string][] = LAYERS,
    /** The clock: the length of the planet's day in hours, and the hour the picture shows at longitude 0 while the star follows the view. */
    day: {
      hours: () => number;
      shown: () => number;
      moons?: () => MoonNow[];
      /** The eclipse under way at the clock's time and the next to come, with how many moons there are. */
      eclipse?: () => { now: Eclipse | null; next: Eclipse | null; moons: number };
      /** Turns the view to where an eclipse is seen, once the clock is set to it. */
      showEclipse?: (e: Eclipse) => void;
    } = { hours: () => 24, shown: () => 0.5 },
  ) {
    const bind = <K extends keyof ViewState>(key: K) => ({
      get: () => view[key],
      set: (value: ViewState[K]) => {
        view[key] = value;
        onChange(key);
      },
    });

    const which = bind('view');
    const viewPicker = segmented<ViewState['view']>(
      'View',
      [
        ['globe', 'Globe'],
        ['map', 'Map'],
      ],
      which.get,
      which.set,
    );

    const layer = bind('layer');
    const layerBox = h('label', 'toolbar-field');
    const layerPicker = select<string>('Layer', layers, layer.get, layer.set);
    layerBox.append(h('span', '', 'Layer'), layerPicker.element);

    const season = bind('season');
    const seasonPicker = segmented<ViewState['season']>(
      'Season',
      [
        ['annual', 'Year'],
        ['A', 'North summer'],
        ['B', 'North winter'],
      ],
      season.get,
      // A season is a whole half-year: it lets go of the month.
      (value) => {
        view.month = null;
        season.set(value);
      },
    );

    // The month scrubber: thirteen stops, the whole year and then its twelve months. Hidden until setMonths(true).
    const { monthBox } = this;
    monthBox.hidden = true;
    monthBox.title = 'Show one month. Month 1 starts at the northern spring equinox; months 2 to 7 are the north’s summer.';
    const monthRange = h('input');
    monthRange.type = 'range';
    monthRange.min = '0';
    monthRange.max = String(MONTHS);
    monthRange.step = '1';
    monthRange.setAttribute('aria-label', 'Month');
    const monthText = h('span', 'month-caption');
    monthBox.append(monthRange, monthText);
    monthRange.addEventListener('input', () => {
      const month = stopMonth(Number(monthRange.value));
      if (month === view.month) return;
      view.month = month;
      // Wind and everything else that knows two seasons follows the month's half-year.
      view.season = month === null ? 'annual' : monthSeason(month);
      onChange('month');
    });
    const monthPicker: Control = {
      element: monthBox,
      refresh: () => {
        const stop = monthStop(view.month);
        const caption = monthCaption(view.month);
        monthRange.value = String(stop);
        monthRange.style.setProperty('--p', String(stop / MONTHS));
        monthRange.setAttribute('aria-valuetext', caption);
        if (monthText.textContent !== caption) monthText.textContent = caption;
      },
    };

    // The clock of the night side: the hour at longitude 0, a button that lets the day run, and one that hands the star back to the view.
    const { clockBox } = this;
    clockBox.hidden = true;
    clockBox.setAttribute('role', 'group');
    clockBox.setAttribute('aria-label', 'Time of day');
    clockBox.title = 'The time of day at longitude 0. Play turns the planet under its star; the days count on, the moons go through their phases and the tides follow them.';
    const clockPlay = h('button', 'clock-play');
    clockPlay.type = 'button';
    const clockRange = h('input');
    clockRange.type = 'range';
    clockRange.min = '0';
    clockRange.max = String(CLOCK_STEPS);
    clockRange.step = '1';
    clockRange.setAttribute('aria-label', 'Time of day at longitude 0');
    const clockCaption = h('span', 'clock-caption');
    const clockFree = h('button', 'clock-free');
    clockFree.type = 'button';
    clockFree.innerHTML = ICONS.close;
    clockFree.title = 'Let the star follow the view again';
    clockFree.setAttribute('aria-label', 'Let the star follow the view again');
    // The day the clock is on: it moves the moons through their phases, and the tides with them.
    const dayButton = (text: string, about: string, step: number) => {
      const b = h('button', 'clock-day-step', text);
      b.type = 'button';
      b.title = about;
      b.setAttribute('aria-label', about);
      b.addEventListener('click', () => {
        view.clockDay = Math.max(0, Math.round(view.clockDay) + step);
        onChange('clockDay');
      });
      return b;
    };
    const dayBack = dayButton('−', 'A day back', -1);
    const dayOn = dayButton('+', 'A day on', 1);
    const dayCaption = h('span', 'clock-day');
    dayCaption.title = 'The day the clock is on. The moons go through their phases day by day, the tides follow them, and each day has its own weather.';
    const moonFaces = h('span', 'clock-moons');
    // The next eclipse: a press sets the clock to its middle and turns the view to where it is seen.
    const eclipseButton = h('button', 'clock-eclipse');
    eclipseButton.type = 'button';
    eclipseButton.innerHTML = ICONS.eclipse;
    eclipseButton.hidden = true;
    let eclipseAhead: Eclipse | null = null;
    let eclipseShown = '';
    eclipseButton.addEventListener('click', () => {
      const e = eclipseAhead;
      if (!e) return;
      view.clockDay = Math.max(0, Math.floor(e.time));
      view.clock = e.time - Math.floor(e.time);
      view.clockPlaying = false;
      onChange('clockDay');
      onChange('clock');
      day.showEclipse?.(e);
    });
    clockBox.append(clockPlay, clockRange, clockCaption, dayBack, dayCaption, dayOn, moonFaces, eclipseButton, clockFree);
    let moonsShown = '';
    clockPlay.addEventListener('click', () => {
      // Started with no hour set, the clock takes up the hour the picture shows.
      if (!view.clockPlaying && view.clock === null) view.clock = day.shown();
      view.clockPlaying = !view.clockPlaying;
      onChange('clockPlaying');
    });
    clockRange.addEventListener('input', () => {
      view.clock = (Number(clockRange.value) % CLOCK_STEPS) / CLOCK_STEPS;
      onChange('clock');
    });
    clockFree.addEventListener('click', () => {
      view.clock = null;
      view.clockPlaying = false;
      onChange('clock');
    });
    let clockIcon = '';
    this.clockControl = {
      element: clockBox,
      refresh: () => {
        // The clock is out with the night side, and its day alone with the Weather layer, which shows that day.
        const out = view.night || view.layer === 'weather';
        if (clockBox.hidden === out) clockBox.hidden = !out;
        if (!out) return;
        for (const part of [clockPlay, clockRange, clockCaption]) if (part.hidden === view.night) part.hidden = !view.night;
        const icon = view.clockPlaying ? 'pause' : 'play';
        if (clockIcon !== icon) {
          clockIcon = icon;
          clockPlay.innerHTML = ICONS[icon];
          clockPlay.title = view.clockPlaying ? 'Stop the clock' : 'Let the day run';
          clockPlay.setAttribute('aria-label', clockPlay.title);
        }
        const time = view.clock ?? day.shown();
        const stop = Math.round(time * CLOCK_STEPS) % CLOCK_STEPS;
        const caption = view.clock === null ? 'Star follows the view' : `${clockText(view.clock, day.hours())} at 0°`;
        if (document.activeElement !== clockRange || view.clockPlaying) clockRange.value = String(stop);
        clockRange.style.setProperty('--p', String(stop / CLOCK_STEPS));
        clockRange.setAttribute('aria-valuetext', caption);
        if (clockCaption.textContent !== caption) clockCaption.textContent = caption;
        const dayText = `Day ${Math.round(view.clockDay) + 1}`;
        if (dayCaption.textContent !== dayText) dayCaption.textContent = dayText;
        dayBack.disabled = view.clockDay <= 0;
        // The moons' faces, drawn anew only when a phase has moved on.
        const moons = day.moons?.() ?? [];
        const faces = moons.map((m) => Math.round(m.phase * 200)).join('/');
        if (moonsShown !== faces) {
          moonsShown = faces;
          moonFaces.innerHTML = moons.map((m) => phaseIconSVG(m.phase, 16, moonText(m))).join('');
          moonFaces.title = moons.map(moonText).join(' · ');
          moonFaces.hidden = moons.length === 0;
        }
        // The eclipse under way, and the next: told anew only when either changes.
        const sky = view.night ? day.eclipse?.() : undefined;
        eclipseAhead = sky?.next ?? null;
        const said = sky ? `${sky.now?.time ?? ''}/${sky.next?.time ?? ''}/${sky.next?.k ?? ''}` : '';
        if (eclipseShown !== said) {
          eclipseShown = said;
          const next = sky?.next ?? null;
          eclipseButton.hidden = !next;
          eclipseButton.classList.toggle('on', !!sky?.now);
          if (sky && next) {
            const when = `day ${Math.floor(next.time) + 1} at ${clockText(next.time - Math.floor(next.time), day.hours())} at 0°`;
            const about = `${sky.now ? `Under way: ${eclipseText(sky.now, sky.moons).toLowerCase()}. ` : ''}Next: ${eclipseText(next, sky.moons).toLowerCase()} on ${when}. Press to set the clock to it.`;
            eclipseButton.title = about;
            eclipseButton.setAttribute('aria-label', about);
          }
        }
        const free = view.clock === null || !view.night;
        if (clockFree.hidden !== free) clockFree.hidden = free;
      },
    };

    const overlays = h('div', 'seg');
    overlays.setAttribute('role', 'group');
    overlays.setAttribute('aria-label', 'Drawn on top');
    const rivers = bind('rivers');
    const borders = bind('borders');
    const roads = bind('roads');
    const lanes = bind('lanes');
    const trade = bind('trade');
    const names = bind('names');
    const sights = bind('sights');
    const deposits = bind('deposits');
    const flow = bind('flow');
    const currents = bind('currents');
    const grid = bind('graticule');
    const night = bind('night');
    const clouds = bind('clouds');
    const cloudy = toggle('Clouds', clouds.get, clouds.set);
    cloudy.element.title = 'Clouds where the rain falls, drifting with the wind, with their shadows on the ground. They follow the month picked.';
    const seaRoutes = toggle('Sea routes', lanes.get, lanes.set);
    seaRoutes.element.title = 'The sea lanes between the ports.';
    const traded = toggle('Trade', trade.get, trade.set);
    traded.element.title = 'The trade routes: each leg in the colour of the good it carries most of, wider for more.';
    const dug = toggle('Resources', deposits.get, deposits.set);
    dug.element.title = 'Pin the deposits: the named mines, coalfields and saltworks.';
    const toggles = [
      toggle('Rivers', rivers.get, rivers.set),
      toggle('Borders', borders.get, borders.set),
      toggle('Roads', roads.get, roads.set),
      seaRoutes,
      traded,
      toggle('Names', names.get, names.set),
      toggle('Sights', sights.get, sights.set),
      dug,
      toggle('Wind', flow.get, flow.set),
      toggle('Currents', currents.get, currents.set),
      toggle('Grid', grid.get, grid.set),
      cloudy,
      toggle('Night', night.get, night.set),
    ];
    toggles[toggles.length - 1].element.title = 'A night side with the lights of the towns, brighter where the people are better off. Turn the planet to move the edge of the day, or set the clock.';
    overlays.append(...toggles.map((t) => t.element));

    root.replaceChildren(viewPicker.element, layerBox, seasonPicker.element, monthBox, overlays, clockBox);
    this.controls = [viewPicker, layerPicker, seasonPicker, monthPicker, ...toggles, this.clockControl];
    this.refresh();
  }

  /** Moves the clock's hand and its caption: called with every frame while the clock runs. */
  refreshClock(): void {
    this.clockControl.refresh();
  }

  /** Shows the month scrubber while the world on screen has a climate for each month. */
  setMonths(available: boolean): void {
    if (this.monthBox.hidden === available) this.monthBox.hidden = !available;
  }

  refresh(): void {
    for (const c of this.controls) c.refresh();
  }
}
