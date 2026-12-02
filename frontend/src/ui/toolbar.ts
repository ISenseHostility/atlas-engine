import { h, segmented, select, toggle, type Control } from './controls';
import { LAYERS, type ViewState } from './stages';

/** The strip over the planet: which view, which layer, which season, what is drawn on top. */
export class Toolbar {
  private controls: Control[] = [];

  constructor(root: HTMLElement, view: ViewState, onChange: (key: keyof ViewState) => void) {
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
    const layerPicker = select<string>('Layer', LAYERS, layer.get, layer.set);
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
      season.set,
    );

    const overlays = h('div', 'seg');
    overlays.setAttribute('role', 'group');
    overlays.setAttribute('aria-label', 'Drawn on top');
    const rivers = bind('rivers');
    const borders = bind('borders');
    const roads = bind('roads');
    const names = bind('names');
    const sights = bind('sights');
    const flow = bind('flow');
    const currents = bind('currents');
    const grid = bind('graticule');
    const toggles = [
      toggle('Rivers', rivers.get, rivers.set),
      toggle('Borders', borders.get, borders.set),
      toggle('Roads', roads.get, roads.set),
      toggle('Names', names.get, names.set),
      toggle('Sights', sights.get, sights.set),
      toggle('Wind', flow.get, flow.set),
      toggle('Currents', currents.get, currents.set),
      toggle('Grid', grid.get, grid.set),
    ];
    overlays.append(...toggles.map((t) => t.element));

    root.replaceChildren(viewPicker.element, layerBox, seasonPicker.element, overlays);
    this.controls = [viewPicker, layerPicker, seasonPicker, ...toggles];
    this.refresh();
  }

  refresh(): void {
    for (const c of this.controls) c.refresh();
  }
}
