import { COUNTRY_UNCLAIMED, COUNTRY_WATER } from '../countries';
import { polityOfState } from '../erastate';
import { sampleCategory } from '../textures';
import type { App } from './app';
import { RAD } from './constants';

/** Taps and clicks on the planet: a finger pins a spot, and a press that is not a drag picks what lies under it. */
export function setupClicks(app: App): void {
  const { measure, edit, regionTool, notes, state, atPresent, dropPin } = app;
  const { canvas } = app.scene;

  // A tap pins the spot under the finger; a tap on the pin, or on its readout, lets it go.
  let tap: { id: number; x: number; y: number; at: number } | null = null;
  let fingers = 0;
  canvas.addEventListener('pointerdown', (e) => {
    if (e.pointerType !== 'touch') return;
    fingers++;
    tap = fingers === 1 ? { id: e.pointerId, x: e.clientX, y: e.clientY, at: e.timeStamp } : null;
  });
  const liftFinger = (e: PointerEvent) => {
    if (e.pointerType !== 'touch') return;
    fingers = Math.max(0, fingers - 1);
    const began = tap;
    if (!began || began.id !== e.pointerId) return;
    tap = null;
    // A drag or a long press is not a tap.
    if (e.type !== 'pointerup' || e.timeStamp - began.at > 500 || Math.hypot(e.clientX - began.x, e.clientY - began.y) > 10) return;
    const box = canvas.getBoundingClientRect();
    const x = e.clientX - box.left;
    const y = e.clientY - box.top;
    if (measure.on || edit.on || notes.on) {
      clickAt(x, y);
      return;
    }
    const old = app.scene.pinScreen();
    const letGo = !!old && Math.hypot(old[0] - x, old[1] - y) < 28;
    dropPin();
    if (!letGo) {
      state.pin = app.scene.pick(x, y);
      clickAt(x, y);
    }
    app.probe.queueProbe();
    app.link.note();
  };
  canvas.addEventListener('pointerup', liftFinger);
  canvas.addEventListener('pointercancel', liftFinger);

  // With a mouse, a click that is not the end of a drag picks what is under it.
  let press: { x: number; y: number; at: number } | null = null;
  canvas.addEventListener('pointerdown', (e) => {
    press = e.pointerType !== 'touch' && e.button === 0 ? { x: e.clientX, y: e.clientY, at: e.timeStamp } : null;
  });
  canvas.addEventListener('pointerup', (e) => {
    const began = press;
    press = null;
    if (!began || e.pointerType === 'touch' || e.timeStamp - began.at > 700 || Math.hypot(e.clientX - began.x, e.clientY - began.y) > 5) return;
    const box = canvas.getBoundingClientRect();
    // A place the search marked has been seen by now.
    if (state.pinLabel) dropPin();
    clickAt(e.clientX - box.left, e.clientY - box.top);
    app.probe.queueProbe();
    app.link.note();
  });

  /** A click or a tap on the planet, in canvas pixels: a town for the measure tool, a name or a spot for the edit tool, else the country under it. */
  function clickAt(x: number, y: number): void {
    const at = app.scene.pick(x, y);
    if (regionTool.on) {
      if (at) app.tools.regionAt(at[0] / RAD, at[1] / RAD);
      return;
    }
    if (measure.on) {
      if (at) app.tools.measureAt(at[0] / RAD, at[1] / RAD);
      return;
    }
    if (edit.on) {
      if (at) app.tools.editAt(at[0] / RAD, at[1] / RAD);
      return;
    }
    if (notes.on) {
      if (at) app.tools.noteAt(at[0] / RAD, at[1] / RAD);
      return;
    }
    const layer = state.probeData.country;
    const era = app.eraShown();
    const history = app.historyNow();
    if (at && layer && era !== null && history && state.frameIndex === null) {
      // In an era of the past the layer read is the era's: the state under the pointer opens its card of then.
      const polity = polityOfState(history, era, sampleCategory(layer, at[0], at[1]));
      if (polity) app.places.openState(polity);
      else app.places.closeCard();
      return;
    }
    if (!at || !layer || !atPresent()) return app.places.closeCard();
    const id = sampleCategory(layer, at[0], at[1]);
    if (id <= COUNTRY_WATER || id === COUNTRY_UNCLAIMED) app.places.closeCard();
    else app.places.openCountry(id);
  }
}
