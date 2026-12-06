// The street plan of a town of a region, in a dialog over the region: the
// drawing, what kind of town it is, the key to its districts, and a button
// to save the drawing.

import type { TownPlan } from '../api/client';
import { planHeading, planKey, townPlanSVG } from '../townplan';
import { h } from './controls';
import { lengthText } from '../units';

export interface TownPlanDialog {
  /** Shows a plan. */
  open(plan: TownPlan): void;
  close(): void;
}

export function createTownPlanDialog(parent: HTMLElement, download: (url: string, name?: string) => void): TownPlanDialog {
  const dialog = h('dialog', 'plan-dialog');
  dialog.setAttribute('aria-labelledby', 'plan-heading');
  const head = h('div', 'atlas-head');
  const heading = h('h2', '');
  heading.id = 'plan-heading';
  const close = h('button', 'btn icon', '✕');
  close.type = 'button';
  close.setAttribute('aria-label', 'Close');
  close.addEventListener('click', () => dialog.close());
  head.append(heading, close);
  const sub = h('p', 'plan-sub');
  const figure = h('div', 'plan-figure');
  const note = h('p', 'plan-note');
  const key = h('ul', 'plan-key');
  const save = h('button', 'btn');
  save.type = 'button';
  save.textContent = 'Save as SVG';
  save.title = 'Save the plan as a drawing that stays sharp at any size';
  const foot = h('div', 'plan-foot');
  foot.append(key, save);
  dialog.append(head, sub, figure, note, foot);
  parent.append(dialog);

  let svg = '';
  let name = 'town';
  save.addEventListener('click', () => {
    if (!svg) return;
    const url = URL.createObjectURL(new Blob([svg], { type: 'image/svg+xml' }));
    download(url, `${name.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '') || 'town'}-plan.svg`);
    window.setTimeout(() => URL.revokeObjectURL(url), 10_000);
  });
  // Escape closes the plan, not the region under it.
  dialog.addEventListener('keydown', (e) => {
    if (e.key !== 'Escape') return;
    e.preventDefault();
    e.stopPropagation();
    dialog.close();
  });
  // A click on the dark around the dialog closes it.
  dialog.addEventListener('click', (e) => {
    if (e.target === dialog) dialog.close();
  });

  return {
    open(plan) {
      svg = townPlanSVG(plan);
      name = plan.name;
      heading.textContent = plan.name;
      sub.textContent = `${planHeading(plan)} · the plan is ${lengthText(plan.sizeM / 1000)} across`;
      // The drawing is built from numbers and escaped names only.
      figure.innerHTML = svg;
      note.textContent = plan.note;
      key.replaceChildren(
        ...planKey(plan).map((d) => {
          const li = h('li', '');
          const sw = h('i', '');
          sw.style.background = d.color;
          li.append(sw, h('span', '', d.name), h('small', '', String(d.blocks)));
          return li;
        }),
      );
      if (!dialog.open) dialog.showModal();
    },
    close() {
      if (dialog.open) dialog.close();
    },
  };
}
