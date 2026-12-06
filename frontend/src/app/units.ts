import { setUnits, UNITS_KEY, type UnitSystem } from '../units';
import type { App } from './app';

/** The units the reader picked last time in this browser; metric where there is no choice kept. */
export function storedUnits(): UnitSystem {
  try {
    return window.localStorage.getItem(UNITS_KEY) === 'imperial' ? 'imperial' : 'metric';
  } catch {
    return 'metric';
  }
}

/**
 * Changes the units the page writes in, keeps the choice in the browser's
 * storage, and writes again everything that stands on the screen: the map
 * key, the readout, the card, the ruler and the region.
 */
export function changeUnits(app: App, next: UnitSystem): void {
  setUnits(next);
  try {
    if (next === 'metric') window.localStorage.removeItem(UNITS_KEY);
    else window.localStorage.setItem(UNITS_KEY, next);
  } catch {
    // Without storage the choice lasts as long as the page.
  }
  app.display.queueDisplay();
  app.probe.queueProbe();
  const { country, polity } = app.places.card;
  if (country !== null) app.places.openCountry(country);
  else if (polity !== null) app.places.openState(polity);
  if (app.measure.on) app.tools.paintRuler();
  app.tools.paintRegionTool();
  if (app.tools.regionView.isOpen) app.tools.regionView.unitsChanged();
}
