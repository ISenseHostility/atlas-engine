import { monthCaption, MONTHS, monthSeason, monthStop, stopMonth } from '../months';
import { h, segmented, select, toggle, type Control } from './controls';
import { LAYERS, type ViewState } from './stages';

/** The strip over the planet: which view, which layer, which season or month, what is drawn on top. */
export class Toolbar {
  private controls: Control[] = [];
  private monthBox = h('label', 'toolbar-field month');

  /** layers: the entries of the layer menu, when the server cannot fill all of LAYERS. */
  constructor(root: HTMLElement, view: ViewState, onChange: (key: keyof ViewState) => void, layers: [string, string][] = LAYERS) {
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
    toggles[toggles.length - 1].element.title = 'A night side with the lights of the towns. Turn the planet to move the edge of the day.';
    overlays.append(...toggles.map((t) => t.element));

    root.replaceChildren(viewPicker.element, layerBox, seasonPicker.element, monthBox, overlays);
    this.controls = [viewPicker, layerPicker, seasonPicker, monthPicker, ...toggles];
    this.refresh();
  }

  /** Shows the month scrubber while the world on screen has a climate for each month. */
  setMonths(available: boolean): void {
    if (this.monthBox.hidden === available) this.monthBox.hidden = !available;
  }

  refresh(): void {
    for (const c of this.controls) c.refresh();
  }
}
