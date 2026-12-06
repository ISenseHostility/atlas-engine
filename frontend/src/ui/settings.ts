import type { ParamSpec, Schema } from '../api/client';
import type { ParamValues } from '../state';
import { h, segmented, select, slider, splitUnit, type Control } from './controls';
import { ICONS } from './icons';
import { GROUPS, STATUS_TEXT, type Status, type ViewState } from './stages';
import { unitSystem, type UnitSystem } from '../units';

export interface SettingsHandlers {
  paramsChanged(final: boolean, key: string): void;
  viewChanged(key: keyof ViewState): void;
  /** The reader picked other units for the readouts. */
  unitsChanged(units: UnitSystem): void;
  loadBiomeTable(): void;
  resetBiomeTable(): void;
  downloadBiomeTable(): void;
  downloadHabitabilitySettings(): void;
  /** Folds the panel away, where the layout lets it fold. */
  hidePanel(): void;
}

type Tab = 'stage' | 'display';

/** The right column: the picked stage's settings, and how the planet is drawn. */
export class Settings {
  private tab: Tab = 'stage';
  private stageId = GROUPS[0].id;
  private status: Status = 'torun';
  private controls: Control[] = [];
  private body = h('div', 'settings-body');
  private foot = h('div', 'settings-foot');
  private tabs: Record<Tab, HTMLButtonElement>;
  private chip: HTMLElement | null = null;
  private advancedOpen = false;

  constructor(
    root: HTMLElement,
    private schema: Schema,
    private params: ParamValues,
    private defaults: ParamValues,
    private view: ViewState,
    private viewDefaults: ViewState,
    private handlers: SettingsHandlers,
  ) {
    const bar = h('div', 'tabs');
    bar.setAttribute('role', 'tablist');
    const make = (tab: Tab, text: string) => {
      const b = h('button', '', text);
      b.type = 'button';
      b.id = `tab-${tab}`;
      b.setAttribute('role', 'tab');
      b.addEventListener('click', () => this.show(tab));
      bar.append(b);
      return b;
    };
    this.tabs = { stage: make('stage', 'Stage settings'), display: make('display', 'Display') };
    // Only shown where the panel can fold away: on small screens.
    const close = h('button', 'tabs-close');
    close.type = 'button';
    close.innerHTML = ICONS.close;
    close.setAttribute('aria-label', 'Hide settings');
    close.title = 'Hide settings';
    close.addEventListener('click', () => this.handlers.hidePanel());
    bar.append(close);
    this.body.setAttribute('role', 'tabpanel');
    root.replaceChildren(bar, this.body, this.foot);
    this.render();
  }

  showStage(id: string): void {
    this.stageId = id;
    this.tab = 'stage';
    this.render();
  }

  setStatus(status: Status): void {
    this.status = status;
    if (this.chip) {
      this.chip.dataset.status = status;
      this.chip.textContent = STATUS_TEXT[status];
    }
  }

  /** Re-reads every bound value, after settings were replaced from outside. */
  refresh(): void {
    for (const c of this.controls) c.refresh();
  }

  private show(tab: Tab): void {
    this.tab = tab;
    this.render();
  }

  private render(): void {
    for (const [tab, button] of Object.entries(this.tabs)) button.setAttribute('aria-selected', String(tab === this.tab));
    this.body.setAttribute('aria-labelledby', `tab-${this.tab}`);
    this.controls = [];
    this.chip = null;
    if (this.tab === 'stage') this.renderStage();
    else this.renderDisplay();
    this.body.scrollTop = 0;
  }

  private renderStage(): void {
    const index = GROUPS.findIndex((g) => g.id === this.stageId);
    const group = GROUPS[index];
    const head = h('header', 'settings-head');
    const title = h('div', 'title-row');
    this.chip = h('span', 'chip');
    title.append(h('h2', '', group.title), this.chip);
    head.append(h('p', 'eyebrow', `Stage ${index + 1} of ${GROUPS.length}`), title, h('p', 'about', group.about));
    this.setStatus(this.status);

    // A hidden setting, such as the hand edits, is part of the recipe but has no control here.
    const specs = this.schema.params.filter((s) => s.stage === group.id && s.key !== 'seed' && !s.hidden);
    const fields = h('div', 'fields');
    for (const spec of specs.filter((s) => !s.advanced)) fields.append(this.param(spec));
    this.body.replaceChildren(head, fields);

    const advanced = specs.filter((s) => s.advanced);
    if (advanced.length) {
      const more = h('details', 'advanced');
      more.open = this.advancedOpen;
      more.addEventListener('toggle', () => (this.advancedOpen = more.open));
      const inner = h('div', 'fields');
      for (const spec of advanced) inner.append(this.param(spec));
      more.append(h('summary', '', 'Advanced'), inner);
      this.body.append(more);
    }

    if (group.id === 'biomes') {
      const box = h('div', 'actions');
      box.append(h('p', 'about', 'Rules run top to bottom and the first match wins. Download the built-in table, edit it, and load it back.'));
      const action = (text: string, run: () => void) => {
        const b = h('button', 'btn', text);
        b.type = 'button';
        b.addEventListener('click', run);
        box.append(b);
      };
      action('Load a rules table…', this.handlers.loadBiomeTable);
      action('Download the built-in table', this.handlers.downloadBiomeTable);
      this.body.append(box);
    }

    if (group.id === 'habitability') {
      const box = h('div', 'actions');
      box.append(
        h(
          'p',
          'about',
          'Temperature, water, food and terrain each score 0 to 1 and multiply together, so one dealbreaker sinks a place. The curve behind each factor, and what each biome is worth for food, live in a file on the server: download it, edit it, and start the server with -habitability <file>.',
        ),
      );
      const b = h('button', 'btn', 'Download the curves file');
      b.type = 'button';
      b.addEventListener('click', this.handlers.downloadHabitabilitySettings);
      box.append(b);
      this.body.append(box);
    }

    const reset = h('button', 'btn', 'Reset stage');
    reset.type = 'button';
    reset.addEventListener('click', () => {
      for (const spec of specs) {
        if (this.params[spec.key] === this.defaults[spec.key]) continue;
        this.params[spec.key] = this.defaults[spec.key];
        this.handlers.paramsChanged(true, spec.key);
      }
      if (group.id === 'biomes') this.handlers.resetBiomeTable();
      this.refresh();
    });
    this.foot.replaceChildren(reset, h('p', '', 'Changes rerun this stage and everything after it'));
  }

  private param(spec: ParamSpec): HTMLElement {
    if (spec.kind === 'bool') return this.switchParam(spec);
    const { label, unit } = splitUnit(spec.label);
    const control = slider({
      label,
      unit,
      hint: spec.hint,
      min: spec.min,
      max: spec.max,
      step: spec.step,
      get: () => Number(this.params[spec.key]),
      set: (value, final) => {
        this.params[spec.key] = value;
        this.handlers.paramsChanged(final, spec.key);
      },
    });
    this.controls.push(control);
    return control.element;
  }

  /** A setting that is on or off: 1 or 0 in the recipe. */
  private switchParam(spec: ParamSpec): HTMLElement {
    const control = segmented<'off' | 'on'>(
      spec.label,
      [
        ['off', 'Off'],
        ['on', 'On'],
      ],
      () => (Number(this.params[spec.key]) ? 'on' : 'off'),
      (value) => {
        const next = value === 'on' ? 1 : 0;
        if (Number(this.params[spec.key]) === next) return;
        this.params[spec.key] = next;
        this.handlers.paramsChanged(true, spec.key);
      },
    );
    this.controls.push(control);
    const field = h('div', 'field');
    const head = h('div', 'field-head');
    head.append(h('span', '', spec.label));
    field.append(head, control.element);
    if (spec.hint) field.append(h('p', 'hint', spec.hint));
    return field;
  }

  private renderDisplay(): void {
    const { view, handlers } = this;
    const head = h('header', 'settings-head');
    const title = h('div', 'title-row');
    title.append(h('h2', '', 'Display'));
    head.append(title, h('p', 'about', 'How the planet is drawn. Nothing here reruns a stage.'));

    const fields = h('div', 'fields');
    const range = (key: 'exaggeration' | 'hillshade' | 'sunlight', label: string, min: number, max: number, step: number, unit = '') => {
      const control = slider({
        label,
        unit,
        min,
        max,
        step,
        get: () => view[key],
        set: (value) => {
          view[key] = value;
          handlers.viewChanged(key);
        },
      });
      this.controls.push(control);
      fields.append(control.element);
    };
    const choice = <K extends 'projection' | 'flowStyle' | 'textureSize' | 'palette'>(key: K, label: string, options: [ViewState[K], string][], hint = '') => {
      const control = select<ViewState[K]>(
        label,
        options,
        () => view[key],
        (value) => {
          view[key] = value;
          handlers.viewChanged(key);
        },
      );
      this.controls.push(control);
      const field = h('div', 'field');
      const head = h('div', 'field-head');
      head.append(h('span', '', label));
      field.append(head, control.element);
      if (hint) field.append(h('p', 'hint', hint));
      fields.append(field);
    };

    range('exaggeration', 'Relief', 0, 80, 1, '×');
    range('hillshade', 'Hillshade', 0, 1.5, 0.05);
    range('sunlight', 'Sunlight', 0, 1, 0.05);
    choice(
      'projection',
      'Map projection',
      [
        ['equirect', 'Equirectangular'],
        ['mollweide', 'Mollweide'],
        ['robinson', 'Robinson'],
      ],
      'Used by the flat map.',
    );
    choice('flowStyle', 'Wind and currents', [
      ['particles', 'Moving particles'],
      ['arrows', 'Arrows'],
    ]);
    choice(
      'palette',
      'Colours',
      [
        ['standard', 'Standard'],
        ['cvd', 'Colour-blind safe'],
      ],
      'Recolours the climate ramps and the category layers so they read with any colour vision.',
    );
    {
      const control = segmented<'off' | 'on'>(
        'Patterns',
        [
          ['off', 'Off'],
          ['on', 'On'],
        ],
        () => (view.patterns ? 'on' : 'off'),
        (value) => {
          view.patterns = value === 'on';
          handlers.viewChanged('patterns');
        },
      );
      this.controls.push(control);
      const field = h('div', 'field');
      const head = h('div', 'field-head');
      head.append(h('span', '', 'Patterns'));
      field.append(head, control.element, h('p', 'hint', 'Trees on forest, tufts on grassland, dots on desert: category layers can be told apart by shape too.'));
      fields.append(field);
    }
    {
      const control = segmented<UnitSystem>(
        'Units',
        [
          ['metric', 'Metric'],
          ['imperial', 'Miles, feet, °F'],
        ],
        () => unitSystem(),
        (value) => handlers.unitsChanged(value),
      );
      this.controls.push(control);
      const field = h('div', 'field');
      const head = h('div', 'field-head');
      head.append(h('span', '', 'Units'));
      field.append(head, control.element, h('p', 'hint', 'How the readouts, cards, map keys and distances are written. Kept in this browser. The generator’s settings and the files you save stay metric.'));
      fields.append(field);
    }
    choice(
      'textureSize',
      'Texture size',
      [
        [2048, '2048 × 1024'],
        [4096, '4096 × 2048 (high quality)'],
        [8192, '8192 × 4096 (very high quality)'],
      ],
      'Larger textures are sharper up close and take longer to load.',
    );
    this.body.replaceChildren(head, fields);

    const reset = h('button', 'btn', 'Reset display');
    reset.type = 'button';
    reset.addEventListener('click', () => {
      for (const key of ['exaggeration', 'hillshade', 'sunlight', 'projection', 'flowStyle', 'textureSize', 'palette', 'patterns'] as const) {
        if (view[key] === this.viewDefaults[key]) continue;
        (view as unknown as Record<string, unknown>)[key] = this.viewDefaults[key];
        handlers.viewChanged(key);
      }
      this.refresh();
    });
    this.foot.replaceChildren(reset, h('p', '', 'Display changes show at once'));
  }
}
