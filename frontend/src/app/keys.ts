import type { App } from './app';

/** The keys that work anywhere on the page. Set up last, so a menu that spends an Escape is heard first. */
export function setupKeys(app: App): void {
  const { measure, edit, sculpt, regionTool, notes, state, dropPin } = app;

  // "/" or Ctrl+K opens the search; Escape leaves a region, or puts away the mark, a tool or the card, in that order.
  document.addEventListener('keydown', (e) => {
    const typing = !!(e.target as HTMLElement | null)?.closest?.('input, textarea, select');
    // The search works over a region too: there it looks through the region's own names.
    const slash = e.key === '/' && !typing && !e.ctrlKey && !e.metaKey && !e.altKey;
    if (slash || (e.key.toLowerCase() === 'k' && (e.ctrlKey || e.metaKey) && !e.altKey)) {
      e.preventDefault();
      app.places.finder.open();
      return;
    }
    if (app.tools.regionView.isOpen) {
      if (e.key === 'Escape' && !e.defaultPrevented && !typing) app.tools.closeRegionView();
      return;
    }
    if (e.key !== 'Escape' || e.defaultPrevented || typing) return;
    if (state.pinLabel) dropPin();
    else if (regionTool.on) app.tools.setRegioning(false);
    else if (sculpt.on) app.tools.setSculpting(false);
    else if (measure.on) app.tools.setMeasuring(false);
    else if (edit.on) app.tools.setEditing(false);
    else if (notes.on) app.tools.setNoting(false);
    else app.places.closeCard();
    app.probe.queueProbe();
  });
}
