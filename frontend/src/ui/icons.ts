// Inline icons, drawn on a 24-unit grid with a 2-unit stroke. Markup marks a
// spot with data-icon="name"; fillIcons() drops the drawing in. The drawings
// are constants in this file, never text from the server or the user.

const stroke = (body: string) =>
  `<svg viewBox="0 0 24 24" width="16" height="16" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">${body}</svg>`;
const solid = (body: string) => `<svg viewBox="0 0 24 24" width="16" height="16" fill="currentColor" aria-hidden="true">${body}</svg>`;
const pip = (x: number, y: number) => `<circle cx="${x}" cy="${y}" r="0.6" fill="currentColor"/>`;

export const ICONS: Record<string, string> = {
  planet: stroke('<circle cx="12" cy="12" r="9"/><path d="M3.6 9.5c3.2 1.6 6 1.2 8.400 -0.200s5.300 -1.800 8.400 -0.300"/><path d="M3.600 14.800c3.200 -1.500 6 -1.200 8.400 0.200s5.300 1.700 8.400 0.200"/>'),
  dice: stroke(`<rect x="3.5" y="3.5" width="17" height="17" rx="3.5"/>${pip(8.5, 8.5)}${pip(15.5, 8.5)}${pip(8.5, 15.5)}${pip(15.5, 15.5)}`),
  link: stroke('<path d="M10 13.5a4.5 4.5 0 0 0 6.400 0l3 -3a4.500 4.500 0 0 0 -6.400 -6.400l-1.200 1.200"/><path d="M14 10.500a4.500 4.500 0 0 0 -6.400 0l-3 3a4.500 4.500 0 0 0 6.400 6.400l1.200 -1.200"/>'),
  upload: stroke('<path d="M12 15V4"/><path d="M7.5 8.5L12 4l4.500 4.500"/><path d="M4.500 15v3.500a1.500 1.500 0 0 0 1.500 1.500h12a1.500 1.500 0 0 0 1.500 -1.500V15"/>'),
  download: stroke('<path d="M12 4v11"/><path d="M7.5 10.5L12 15l4.500 -4.500"/><path d="M4.500 15v3.500a1.500 1.500 0 0 0 1.500 1.500h12a1.500 1.500 0 0 0 1.500 -1.500V15"/>'),
  chevron: stroke('<path d="M6.5 9.5L12 15l5.500 -5.500"/>'),
  play: solid('<path d="M8 5.2v13.600a0.800 0.800 0 0 0 1.200 0.700l11 -6.800a0.800 0.800 0 0 0 0 -1.400l-11 -6.800a0.800 0.800 0 0 0 -1.200 0.700z"/>'),
  pause: solid('<rect x="6" y="5" width="4.2" height="14" rx="1"/><rect x="13.8" y="5" width="4.2" height="14" rx="1"/>'),
  plus: stroke('<path d="M12 5.5v13M5.500 12h13"/>'),
  minus: stroke('<path d="M5.5 12h13"/>'),
  recentre: stroke('<circle cx="12" cy="12" r="6.5"/><path d="M12 2.5v4M12 17.500v4M2.500 12h4M17.500 12h4"/>'),
  check: stroke('<path d="M5.5 12.5l4.200 4.200l8.800 -9.200"/>'),
  close: stroke('<path d="M6.5 6.5l11 11M17.5 6.5l-11 11"/>'),
  eclipse: stroke('<circle cx="12" cy="12" r="8.5"/><circle cx="12" cy="12" r="5" fill="currentColor" stroke="none"/>'),
  sliders: stroke('<path d="M4 7.5h8M17 7.5h3M4 16.5h3M12 16.5h8"/><circle cx="14.5" cy="7.5" r="2.5"/><circle cx="9.500" cy="16.500" r="2.500"/>'),
  search: stroke('<circle cx="10.5" cy="10.5" r="6"/><path d="M15 15l5 5"/>'),
  ruler: stroke('<path d="M3.5 16.5l13-13l4 4l-13 13z"/><path d="M7.5 12.5l2 2M10.5 9.5l2 2M13.5 6.5l2 2"/>'),
  pencil: stroke('<path d="M4 20l1-4.5L16.5 4l3.5 3.5L8.5 19z"/><path d="M14 6.5l3.5 3.5"/>'),
  shapes: stroke('<circle cx="8" cy="8" r="4.5"/><circle cx="16.5" cy="16.5" r="4"/><path d="M15.5 4.5l4 4M19.5 4.5l-4 4M4.500 19.500h7"/>'),
  region: stroke('<path d="M3.5 8V4.5a1 1 0 0 1 1-1H8M13 3.5h3.5a1 1 0 0 1 1 1V8M3.5 13v3.5a1 1 0 0 0 1 1H8"/><circle cx="14.5" cy="14.5" r="3.5"/><path d="M17 17l3.5 3.5"/>'),
  grid: stroke('<rect x="3.5" y="3.5" width="7" height="7" rx="1.500"/><rect x="13.5" y="3.5" width="7" height="7" rx="1.500"/><rect x="3.5" y="13.5" width="7" height="7" rx="1.500"/><rect x="13.5" y="13.5" width="7" height="7" rx="1.500"/>'),
  brush: stroke('<path d="M20 4l-9.5 9.5"/><path d="M10.5 13.5c-2.500 -1 -5 0.500 -5 3.500c0 1.500 -1 2.500 -2 3c3 0.500 6.500 0 7.500 -2.500c0.500 -1.300 0.300 -2.700 -0.500 -4z"/><path d="M14.5 6.5l3 3"/>'),
  pin: stroke('<path d="M12 21c4-4.600 6-8 6-10.500a6 6 0 0 0-12 0C6 13 8 16.400 12 21z"/><circle cx="12" cy="10.500" r="2.200"/>'),
  clock: stroke('<circle cx="12" cy="12" r="8.5"/><path d="M12 7.500V12l3 2"/>'),
  compass: stroke('<circle cx="12" cy="12" r="8.5"/><path d="M15.5 8.5l-2 5l-5 2l2-5z"/>'),
  book: stroke('<path d="M4.5 5.500c2.500-1 5-1 7.500 0.500v13c-2.500-1.500-5-1.500-7.500-0.500z"/><path d="M19.500 5.500c-2.500-1-5-1-7.500 0.500v13c2.500-1.500 5-1.500 7.500-0.500z"/>'),
  star: stroke('<path d="M12 3.5l2.500 5.400l5.900 0.700l-4.400 4l1.200 5.800L12 16.500l-5.200 2.900l1.200 -5.800l-4.400 -4l5.900 -0.700z"/>'),
  key: stroke('<rect x="4" y="5" width="4" height="4" rx="1"/><rect x="4" y="15" width="4" height="4" rx="1"/><path d="M12 7h8M12 17h8"/>'),
};

export function fillIcons(root: ParentNode = document): void {
  for (const slot of root.querySelectorAll<HTMLElement>('[data-icon]')) {
    slot.innerHTML = ICONS[slot.dataset.icon ?? ''] ?? '';
  }
}
