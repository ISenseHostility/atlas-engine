import { api } from '../../api/client';
import { regionSizes, worldCellKm } from '../../region';
import { RegionPanel } from '../../ui/regionpanel';
import { RegionView } from '../../ui/regionview';
import type { App } from '../app';
import { download, el } from '../dom';

export interface Regioning {
  regionView: RegionView;
  setRegioning(on: boolean): void;
  /** A click with the regional zoom out: the square moves there. Degrees. */
  regionAt(lonDeg: number, latDeg: number): void;
  /** The size picked, held to what this planet allows. */
  regionSizeKm(): number;
  closeRegionView(): void;
}

/** The regional zoom: a square of the planet worked out again at finer detail. */
export function createRegioning(app: App): Regioning {
  const { world, regionTool, manifest, atPresent, toPresent, radiusKm, dropPin } = app;
  const { setStatus } = app.status;
  const { canvas, stageEl } = app.scene;

  const regionButton = el<HTMLButtonElement>('region-toggle');
  const regionPanel = new RegionPanel(el('region-tool'), {
    close: () => setRegioning(false),
    change: (sizeKm, size) => {
      regionTool.sizeKm = sizeKm;
      regionTool.size = size;
      regionTool.error = '';
      paintRegionTool();
    },
    zoom: () => void zoomIntoRegion(),
    cancel: () => {
      regionTool.busy?.abort();
      regionTool.busy = null;
      paintRegionTool();
    },
  });
  const regionView = new RegionView(el('region-view'), {
    close: () => closeRegionView(),
    status: setStatus,
    download,
  });

  /** How far apart the cells of the world on screen lie, km. */
  const worldKm = () => worldCellKm(manifest('erosion')?.level ?? 8, radiusKm());

  /** The size picked, held to what this planet allows. */
  function regionSizeKm(): number {
    const sizes = regionSizes(radiusKm());
    const want = regionTool.sizeKm;
    return sizes.includes(want) ? want : sizes.reduce((best, km) => (Math.abs(km - want) < Math.abs(best - want) ? km : best), sizes[0]);
  }

  function paintRegionTool(): void {
    if (!regionTool.on) regionPanel.hide();
    else
      regionPanel.show({
        centre: regionTool.centre,
        sizeKm: regionSizeKm(),
        size: regionTool.size,
        radiusKm: radiusKm(),
        worldKm: worldKm(),
        busy: !!regionTool.busy,
        error: regionTool.error,
      });
    app.scene.queueOverlays();
  }

  function setRegioning(on: boolean): void {
    if (on === regionTool.on) return;
    if (on && !(manifest('biomes') && world.keys.biomes)) {
      setStatus('A region is worked out from the finished world. Generate the planet through its biomes first.', 'info', 8);
      return;
    }
    if (on && !atPresent()) {
      setStatus(toPresent('zoom in on a region'), 'info', 8);
      return;
    }
    if (on) {
      app.tools.setMeasuring(false);
      app.tools.setEditing(false);
      app.tools.setSculpting(false);
      app.places.closeCard();
      dropPin();
    } else {
      regionTool.busy?.abort();
      regionTool.busy = null;
    }
    regionTool.on = on;
    regionTool.error = '';
    regionButton.setAttribute('aria-pressed', String(on));
    stageEl.toggleAttribute('data-region', on);
    paintRegionTool();
    app.probe.queueProbe();
  }
  regionButton.addEventListener('click', () => setRegioning(!regionTool.on));

  /** A click with the regional zoom out: the square moves there. Degrees. */
  function regionAt(lonDeg: number, latDeg: number): void {
    if (regionTool.busy) return;
    regionTool.centre = [lonDeg, latDeg];
    regionTool.error = '';
    paintRegionTool();
  }

  async function zoomIntoRegion(): Promise<void> {
    const centre = regionTool.centre;
    const key = world.keys.biomes;
    if (!centre || !key || regionTool.busy) return;
    const abort = new AbortController();
    regionTool.busy = abort;
    regionTool.error = '';
    paintRegionTool();
    try {
      const data = await api.region(key, centre[0], centre[1], regionSizeKm(), regionTool.size, abort.signal);
      if (regionTool.busy !== abort) return;
      regionView.open(data);
      stageEl.toggleAttribute('data-region-open', true);
    } catch (err) {
      if (!abort.signal.aborted) regionTool.error = err instanceof Error ? err.message : String(err);
    } finally {
      if (regionTool.busy === abort) regionTool.busy = null;
      paintRegionTool();
    }
  }

  function closeRegionView(): void {
    regionView.close();
    stageEl.removeAttribute('data-region-open');
    canvas.focus({ preventScroll: true });
  }

  return { regionView, setRegioning, regionAt, regionSizeKm, closeRegionView };
}
