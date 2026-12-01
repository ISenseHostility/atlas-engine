/** The key for the current layer: a colour ramp with labels under it, or swatches. */
export class Legend {
  /** onHover gets the id of the swatch under the pointer, or null when there is none. */
  constructor(private root: HTMLElement, private onHover: (id: number | null) => void = () => undefined) {
    root.addEventListener('pointerover', (e) => {
      const entry = (e.target as HTMLElement).closest<HTMLElement>('li[data-id]');
      this.onHover(entry ? Number(entry.dataset.id) : null);
    });
    root.addEventListener('pointerleave', () => this.onHover(null));
  }

  hide(): void {
    this.onHover(null);
    this.root.hidden = true;
  }

  /** stops are CSS colours, low to high; labels are spread evenly under the ramp. */
  ramp(title: string, stops: string[], labels: string[]): void {
    this.onHover(null);
    this.root.hidden = false;
    this.root.replaceChildren();
    const heading = document.createElement('p');
    heading.textContent = title;
    const bar = document.createElement('div');
    bar.className = 'ramp';
    bar.style.background = `linear-gradient(to right, ${stops.join(', ')})`;
    const ends = document.createElement('div');
    ends.className = 'ends';
    for (const text of labels) {
      const label = document.createElement('span');
      label.textContent = text;
      ends.append(label);
    }
    this.root.append(heading, bar, ends);
  }

  /** A heading with a few plain lines under it, for a layer with too many kinds to list. */
  summary(title: string, lines: string[]): void {
    this.onHover(null);
    this.root.hidden = false;
    this.root.replaceChildren();
    const heading = document.createElement('p');
    heading.textContent = title;
    const list = document.createElement('ul');
    for (const text of lines) {
      const li = document.createElement('li');
      const line = document.createElement('span');
      line.textContent = text;
      li.append(line);
      list.append(li);
    }
    this.root.append(heading, list);
  }

  /** An item with an id can be pointed at: onHover then reports that id. */
  swatches(title: string, items: { id?: number; name: string; color: string; note?: string }[]): void {
    this.onHover(null);
    this.root.hidden = false;
    this.root.replaceChildren();
    const heading = document.createElement('p');
    heading.textContent = title;
    const list = document.createElement('ul');
    for (const item of items) {
      const li = document.createElement('li');
      if (item.id !== undefined) li.dataset.id = String(item.id);
      const dot = document.createElement('i');
      dot.style.background = item.color;
      const name = document.createElement('span');
      name.textContent = item.name;
      li.append(dot, name);
      if (item.note) {
        const note = document.createElement('em');
        note.textContent = item.note;
        li.append(note);
      }
      list.append(li);
    }
    this.root.append(heading, list);
  }
}
