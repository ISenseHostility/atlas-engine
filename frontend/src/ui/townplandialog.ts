// The street plan of a town of a region, in a dialog over the region: the
// drawing, what kind of town it is, the key to its districts, and a button
// to save the drawing.

import type { TownPlan } from '../api/client';
import { planContentsText, planHeading, planKey, planVenues, townPlanSVG } from '../townplan';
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
  const saveText = h('button', 'btn');
  saveText.type = 'button';
  saveText.textContent = 'Save what is in town';
  saveText.title = 'Save the inns, shops, temples and people of the town as a page of Markdown';
  const buttons = h('div', 'plan-buttons');
  buttons.append(save, saveText);
  const foot = h('div', 'plan-foot');
  foot.append(key, buttons);
  // What is in the town: its named houses by their numbers on the plan, and who is worth knowing.
  const contents = h('div', 'plan-contents');
  dialog.append(head, sub, figure, note, contents, foot);
  parent.append(dialog);

  let svg = '';
  let text = '';
  let name = 'town';
  const slug = () => name.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '') || 'town';
  save.addEventListener('click', () => {
    if (!svg) return;
    const url = URL.createObjectURL(new Blob([svg], { type: 'image/svg+xml' }));
    download(url, `${slug()}-plan.svg`);
    window.setTimeout(() => URL.revokeObjectURL(url), 10_000);
  });
  saveText.addEventListener('click', () => {
    if (!text) return;
    const url = URL.createObjectURL(new Blob([text], { type: 'text/markdown' }));
    download(url, `${slug()}.md`);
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
      text = planContentsText(plan);
      saveText.hidden = !text;
      const parts: HTMLElement[] = [];
      for (const g of planVenues(plan)) {
        const list = h('ol', 'plan-venues');
        for (const { n, venue } of g.venues) {
          const li = h('li', '');
          li.value = n;
          li.style.setProperty('--venue', g.color);
          li.append(h('b', '', venue.name), h('span', '', ` ${venue.what}${venue.keeper ? `, kept by ${venue.keeper}` : ''}. `), h('small', '', `${venue.note}.`));
          list.append(li);
        }
        const part = h('section', '');
        part.append(h('h3', '', g.title), list);
        parts.push(part);
      }
      if (plan.notables?.length) {
        const list = h('ul', 'plan-people');
        for (const p of plan.notables) {
          const li = h('li', '');
          li.append(h('b', '', p.name), h('span', '', `, ${p.role}${p.at ? ` (${p.at})` : ''}. `), h('small', '', `${p.note}.`));
          list.append(li);
        }
        const part = h('section', '');
        part.append(h('h3', '', 'People worth knowing'), list);
        parts.push(part);
      }
      contents.replaceChildren(...parts);
      contents.hidden = parts.length === 0;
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
