import { api } from '../../api/client';
import { dropRegion, keepRegion, openRegionText, parseOpenRegion, parseSavedRegions, regionSizes, savedIndex, serialiseSavedRegions, worldCellKm, type SavedRegion } from '../../region';
import { recipeURL } from '../../state';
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
  /** Writes the regional zoom's panel again. */
  paintRegionTool(): void;
  /** Open the region the link names, once this world has the stages a region needs. */
  openLinkedRegion(): void;
  /** After the settings were replaced from outside: the open region and the kept ones are another recipe's. */
  regionsReplaced(): void;
}

/** The regional zoom: a square of the planet worked out again at finer detail. */
export function createRegioning(app: App): Regioning {
  const { world, params, defaults, regionTool, manifest, atPresent, toPresent, radiusKm, dropPin } = app;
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
    reopen: (index) => {
      const r = kept()[index];
      if (!r || regionTool.busy) return;
      regionTool.centre = [r.lon, r.lat];
      regionTool.sizeKm = r.sizeKm;
      regionTool.size = r.size;
      void zoomIntoRegion();
    },
    forget: (index) => {
      setKept(dropRegion(kept(), index));
      if (regionView.isOpen) regionView.paintKeep();
    },
  });

  /** The regions kept with the recipe. */
  const kept = (): SavedRegion[] => parseSavedRegions(params.regions);
  /** Writes the recipe's address again. No stage reads the regions, so nothing is drawn again. */
  const sayWhere = () => history.replaceState(null, '', recipeURL(location.pathname, params, defaults));
  function setKept(list: SavedRegion[]): void {
    if (!('regions' in defaults)) return;
    params.regions = serialiseSavedRegions(list);
    sayWhere();
    paintRegionTool();
  }
  /** The region on screen, as the recipe names it. */
  let openRegion: SavedRegion | null = null;
  function setOpen(r: SavedRegion | null): void {
    openRegion = r;
    if (!('region' in defaults)) return;
    params.region = openRegionText(r);
    sayWhere();
  }
  const regionView = new RegionView(el('region-view'), {
    close: () => closeRegionView(),
    status: setStatus,
    download,
    title: () => String(params.seed || 'A region'),
    keptAs: () => {
      const at = openRegion ? savedIndex(kept(), openRegion) : -1;
      return at < 0 ? null : (kept()[at].name ?? '');
    },
    keep: (name) => {
      if (!openRegion) return;
      if (name === null) setKept(dropRegion(kept(), savedIndex(kept(), openRegion)));
      else {
        const before = kept();
        const after = keepRegion(before, openRegion, name);
        if (after === before) setStatus('A planet keeps 24 regions at most. Forget one first.', 'info', 7);
        setKept(after);
      }
      regionView.paintKeep();
    },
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
        kept: kept(),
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
      app.tools.setNoting(false);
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
      // Before the view opens: its keep button asks whether this square is one of the kept.
      setOpen({ lon: data.lon, lat: data.lat, sizeKm: data.sizeKm, size: data.size });
      regionView.open(data);
      stageEl.toggleAttribute('data-region-open', true);
    } catch (err) {
      if (!abort.signal.aborted) regionTool.error = err instanceof Error ? err.message : String(err);
    } finally {
      if (regionTool.busy === abort) regionTool.busy = null;
      paintRegionTool();
    }
  }

  let linked = false;
  function openLinkedRegion(): void {
    if (linked) return;
    const r = parseOpenRegion(params.region);
    if (!r) {
      linked = true;
      return;
    }
    if (!(manifest('biomes') && world.keys.biomes) || !atPresent() || regionTool.busy) return;
    linked = true;
    regionTool.centre = [r.lon, r.lat];
    regionTool.sizeKm = r.sizeKm;
    regionTool.size = r.size;
    void zoomIntoRegion();
  }

  function regionsReplaced(): void {
    linked = true;
    if (regionView.isOpen) closeRegionView();
    else openRegion = null;
    paintRegionTool();
  }

  function closeRegionView(): void {
    setOpen(null);
    // Closed by hand, a region the link named is not opened again.
    linked = true;
    regionView.close();
    stageEl.removeAttribute('data-region-open');
    canvas.focus({ preventScroll: true });
  }

  return { regionView, setRegioning, regionAt, regionSizeKm, closeRegionView, paintRegionTool, openLinkedRegion, regionsReplaced };
}
