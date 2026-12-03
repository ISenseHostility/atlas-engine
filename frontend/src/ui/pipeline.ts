import { h } from './controls';
import { ICONS } from './icons';
import { GROUPS, groupOf, STATUS_TEXT, type Status } from './stages';

interface Row {
  title: string;
  button: HTMLButtonElement;
  dot: HTMLElement;
  summary: HTMLElement;
  chip: HTMLElement;
}

/**
 * The pipeline's steps in order, each with its state: a column on the left of
 * a wide window, a rail of numbered discs on a narrow one.
 */
export class Pipeline {
  private rows = new Map<string, Row>();
  private stageStatus = new Map<string, Status>();
  private note: HTMLElement;

  constructor(root: HTMLElement, onSelect: (id: string) => void) {
    const head = h('div', 'pipeline-head');
    head.append(h('h2', 'eyebrow', 'Pipeline'), h('p', '', 'Pick a stage to edit its settings.'));
    const list = h('ol', 'stages');
    GROUPS.forEach((group, i) => {
      const item = h('li');
      const button = h('button', 'stage-row');
      button.type = 'button';
      const dot = h('span', 'dot', String(i + 1));
      const text = h('span', 'stage-text');
      const summary = h('small');
      text.append(h('b', '', group.title), summary);
      const chip = h('span', 'chip');
      button.append(dot, text, chip);
      button.addEventListener('click', () => onSelect(group.id));
      item.append(button);
      list.append(item);
      this.rows.set(group.id, { title: group.title, button, dot, summary, chip });
      this.paint(group.id);
    });
    this.note = h('p', 'pipeline-note');
    root.replaceChildren(head, list, this.note);
  }

  /** A step shows the worst state among the server stages it covers. */
  groupStatus(id: string): Status {
    const group = GROUPS.find((g) => g.id === id);
    const all = (group?.stages ?? []).map((s) => this.stageStatus.get(s) ?? 'torun');
    const rank: Status[] = ['failed', 'running', 'changed', 'torun', 'ready'];
    return rank.find((r) => all.includes(r)) ?? 'torun';
  }

  /** One server stage's own state. */
  status(stage: string): Status {
    return this.stageStatus.get(stage) ?? 'torun';
  }

  setStatus(stage: string, status: Status): void {
    this.stageStatus.set(stage, status);
    const group = groupOf(stage);
    if (group) this.paint(group.id);
  }

  private paint(id: string): void {
    const row = this.rows.get(id);
    if (!row) return;
    const status = this.groupStatus(id);
    const index = GROUPS.findIndex((g) => g.id === id) + 1;
    row.button.dataset.status = status;
    row.chip.dataset.status = status;
    row.chip.textContent = STATUS_TEXT[status];
    // Where the rail leaves the chip out, the disc and the tooltip still say how the step stands.
    row.button.title = `${row.title} · ${STATUS_TEXT[status]}`;
    if (status === 'ready') row.dot.innerHTML = ICONS.check;
    else row.dot.textContent = status === 'failed' ? '!' : String(index);
  }

  setSummary(id: string, text: string): void {
    const row = this.rows.get(id);
    if (!row || row.summary.textContent === text) return;
    row.summary.textContent = text;
    row.summary.title = text;
  }

  select(id: string): void {
    for (const [key, row] of this.rows) {
      if (key === id) row.button.setAttribute('aria-current', 'step');
      else row.button.removeAttribute('aria-current');
    }
    // On the rail the steps scroll; keep the picked one in sight.
    this.rows.get(id)?.button.scrollIntoView({ block: 'nearest', inline: 'nearest' });
  }

  setNote(text: string): void {
    if (this.note.textContent !== text) this.note.textContent = text;
  }
}
