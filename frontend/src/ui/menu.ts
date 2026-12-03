// A button that opens a list of choices under it: the Save and Presets menus.

export interface Menu {
  close(): void;
}

/**
 * Wires a button to its menu: a click opens or closes it, the arrow keys move
 * through its buttons, and Escape or a press anywhere else closes it. The
 * buttons are looked up when the menu opens, so they may be filled in later.
 */
export function attachMenu(button: HTMLButtonElement, menu: HTMLElement, onOpen: () => void = () => undefined): Menu {
  const items = () => [...menu.querySelectorAll<HTMLButtonElement>('button')];
  const show = (open: boolean) => {
    menu.hidden = !open;
    button.setAttribute('aria-expanded', String(open));
  };
  button.addEventListener('click', () => {
    const open = menu.hidden;
    if (open) onOpen();
    show(open);
    if (open) (items().find((b) => b.getAttribute('aria-checked') === 'true') ?? items()[0])?.focus();
  });
  menu.addEventListener('keydown', (e) => {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
    e.preventDefault();
    const list = items();
    const at = list.indexOf(document.activeElement as HTMLButtonElement);
    list[(at + (e.key === 'ArrowDown' ? 1 : -1) + list.length) % list.length]?.focus();
  });
  document.addEventListener('pointerdown', (e) => {
    if (!menu.hidden && !button.parentElement?.contains(e.target as Node)) show(false);
  });
  document.addEventListener('keydown', (e) => {
    if (e.key === 'Escape' && !menu.hidden) {
      e.preventDefault(); // tells later listeners that this Escape is spent
      show(false);
      button.focus();
    }
  });
  return { close: () => show(false) };
}
