import { arcDeg, extend, parseStrokes, Sketch, STRENGTH, strokesText } from '../../sculpt';
import { recipeURL } from '../../state';
import { sampleScalar } from '../../textures';
import { SculptPanel } from '../../ui/sculptpanel';
import type { App } from '../app';
import { RAD } from '../constants';
import { el } from '../dom';

export interface Sculpting {
  setSculpting(on: boolean): void;
  paintSculptTool(): void;
}

/** The Sculpt tool: a sketch of the land, and strokes that shape the ground. */
export function createSculpting(app: App): Sculpting {
  const { params, defaults, shown, sculpt, state, dropPin } = app;
  const { setStatus } = app.status;
  const { canvas, stageEl } = app.scene;

  const sculptButton = el<HTMLButtonElement>('sculpt-toggle');
  const sculptPanel = new SculptPanel(el('sculpt-tool'), {
    close: () => setSculpting(false),
    tool: (tool) => {
      sculpt.tool = tool;
      if (tool !== 'land' && tool !== 'sea') sculpt.strength = STRENGTH[tool];
      paintSculptTool();
    },
    size: (deg) => {
      sculpt.size = deg;
    },
    strength: (m) => {
      sculpt.strength = m;
    },
    copyWorld: () => {
      const height = shown.elevation;
      if (!height) return;
      const sea = shown.sea;
      sculpt.sketch.copy((lon, lat) => sampleScalar(height, lon * RAD, lat * RAD) > sea);
      commitSculpt();
    },
    clearSketch: () => {
      sculpt.sketch = new Sketch();
      commitSculpt();
    },
    undoStroke: () => {
      sculpt.strokes.pop();
      commitSculpt();
    },
    clearStrokes: () => {
      sculpt.strokes = [];
      commitSculpt();
    },
  });

  function paintSculptTool(): void {
    if (!sculpt.on) sculptPanel.hide();
    else
      sculptPanel.show({
        tool: sculpt.tool,
        size: sculpt.size,
        strength: sculpt.strength,
        landFrac: sculpt.sketch.empty ? null : sculpt.sketch.landFrac(),
        strokes: sculpt.strokes.length,
        canCopy: !!shown.elevation,
        pending: app.controls.pipeline.groupStatus('surface') === 'changed',
      });
    app.scene.queueOverlays();
  }

  function setSculpting(on: boolean): void {
    if (on === sculpt.on) return;
    if (on) {
      app.tools.setMeasuring(false);
      app.tools.setEditing(false);
      app.tools.setRegioning(false);
      app.tools.setNoting(false);
      app.places.closeCard();
      dropPin();
      // What the recipe holds now: a reset or a new world may have changed it.
      sculpt.sketch = Sketch.parse(String(params.sketch ?? ''));
      sculpt.strokes = parseStrokes(String(params.brushes ?? ''));
    }
    sculpt.on = on;
    sculpt.drawing = null;
    sculptButton.setAttribute('aria-pressed', String(on));
    stageEl.toggleAttribute('data-sculpt', on);
    paintSculptTool();
  }
  sculptButton.addEventListener('click', () => setSculpting(!sculpt.on));

  /** Writes what is drawn into the recipe and the address; Generate grows the world from it. */
  function commitSculpt(): void {
    const sketch = sculpt.sketch.text();
    const brushes = strokesText(sculpt.strokes);
    if (sketch !== params.sketch || brushes !== params.brushes) {
      params.sketch = sketch;
      params.brushes = brushes;
      state.importId = null;
      history.replaceState(null, '', recipeURL(location.pathname, params, defaults));
      app.run.syncChrome();
      app.run.queuePlan();
    }
    paintSculptTool();
  }

  /** One step of a drag with the Sculpt tool, at canvas pixels. */
  function sculptAt(x: number, y: number): void {
    const d = sculpt.drawing;
    const at = app.scene.pick(x, y);
    if (!d || !at) return;
    const lon = at[0] / RAD;
    const lat = at[1] / RAD;
    if (sculpt.tool === 'land' || sculpt.tool === 'sea') {
      // Paint along the way from the last point, so a fast drag leaves no gaps.
      const from = d.last ?? [lon, lat];
      const steps = Math.max(1, Math.ceil(arcDeg(from[0], from[1], lon, lat) / Math.max(1, sculpt.size / 2)));
      let changed = false;
      for (let k = 1; k <= steps; k++) {
        const t = k / steps;
        changed = sculpt.sketch.paint(from[0] + (lon - from[0]) * t, from[1] + (lat - from[1]) * t, sculpt.size, sculpt.tool === 'land') || changed;
      }
      d.last = [lon, lat];
      if (changed) app.scene.queueOverlays();
      return;
    }
    d.stroke ??= { k: sculpt.tool, r: sculpt.size / 2, s: sculpt.strength, p: [] };
    if (d.stroke.p.length < 400 && extend(d.stroke, lon, lat)) app.scene.queueOverlays();
  }

  // A drag with the Sculpt tool out draws, rather than turning the planet:
  // caught on the way down, before the globe or the map hear of it. Hold
  // Shift (or use two fingers) to turn the planet as usual.
  canvas.parentElement!.addEventListener(
    'pointerdown',
    (e) => {
      if (!sculpt.on || e.target !== canvas || e.shiftKey || e.button !== 0 || sculpt.drawing) return;
      if (state.job || state.starting) {
        setStatus('Wait for the planet to finish before sculpting it.', 'info', 5);
        return;
      }
      e.stopPropagation();
      e.preventDefault();
      try {
        canvas.setPointerCapture(e.pointerId);
      } catch {
        // A pointer the browser no longer tracks: the drag still draws while it stays over the planet.
      }
      sculpt.drawing = { id: e.pointerId, stroke: null, last: null };
      const box = canvas.getBoundingClientRect();
      sculptAt(e.clientX - box.left, e.clientY - box.top);
    },
    { capture: true },
  );
  canvas.addEventListener('pointermove', (e) => {
    if (sculpt.drawing?.id !== e.pointerId) return;
    const box = canvas.getBoundingClientRect();
    sculptAt(e.clientX - box.left, e.clientY - box.top);
  });
  const endSculpt = (e: PointerEvent) => {
    const d = sculpt.drawing;
    if (d?.id !== e.pointerId) return;
    sculpt.drawing = null;
    if (d.stroke) sculpt.strokes.push(d.stroke);
    commitSculpt();
  };
  canvas.addEventListener('pointerup', endSculpt);
  canvas.addEventListener('pointercancel', endSculpt);

  return { setSculpting, paintSculptTool };
}
