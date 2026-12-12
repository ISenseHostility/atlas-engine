import { api, fantasyQuery } from '../api/client';
import { atlasEra, atlasFileName, atlasURL, hexKeyURL, rasterize, visibleBounds } from '../atlas';
import { capturePicture } from '../capture';
import { createAtlasDialog } from '../ui/atlasdialog';
import { attachMenu } from '../ui/menu';
import type { App } from './app';
import { download, el } from './dom';
import { createRecording } from './record';

/** The Save menu: the world as a file, a picture, a video, a heightmap, a map, an atlas page, a gazetteer, a site or map tiles. */
export function setupSaveMenu(app: App): void {
  const { schema, params, view, world, shown, manifest } = app;
  const { setStatus } = app.status;
  const { canvas, renderer, labelOverlay } = app.scene;

  /** Saves what the planet view shows right now, names included, at twice the size it has on screen. */
  async function savePicture(): Promise<void> {
    if (!shown.elevation) {
      setStatus('There is nothing to take a picture of yet. Press Generate first.');
      return;
    }
    const ratio = renderer.getPixelRatio();
    try {
      renderer.setPixelRatio(Math.max(2, ratio));
      app.scene.renderFrame();
      const shot = capturePicture(canvas, labelOverlay.shown());
      renderer.setPixelRatio(ratio);
      const url = URL.createObjectURL(await shot);
      const stem = String(params.seed).replace(/[^a-zA-Z0-9_-]+/g, '-').replace(/^-+|-+$/g, '') || 'world';
      download(url, `${stem}-${view.layer}.png`);
      URL.revokeObjectURL(url);
    } catch (err) {
      renderer.setPixelRatio(ratio);
      setStatus(`Could not save the picture: ${(err as Error).message}`, 'error');
    }
  }

  // The timeline as a video; while one is being recorded the same item ends it.
  const recording = createRecording(app);
  const videoItem = el<HTMLDivElement>('save-menu').querySelector<HTMLButtonElement>('[data-save="video"] b');
  el<HTMLButtonElement>('save').addEventListener('click', () => {
    if (videoItem) videoItem.textContent = recording.recording() ? 'Stop recording' : 'Video of the timeline';
  });

  // Save menu: the whole world, with or without the drift frames, everything generated for it, or just the recipe.
  const saveMenu = el<HTMLDivElement>('save-menu');
  const saveItems = [...saveMenu.querySelectorAll<HTMLButtonElement>('[data-save]')];
  const saving = attachMenu(el<HTMLButtonElement>('save'), saveMenu);
  // Atlas print: a page drawn on the server, saved as it is or drawn into a PNG here.
  const atlasDialog = createAtlasDialog(async ({ options, format }) => {
    const stage = [...schema.stages].reverse().find((s) => manifest(s));
    if (!stage || !manifest('countries')) {
      setStatus('There is no finished world to print yet. Press Generate first.');
      return;
    }
    const url = atlasURL(world.keys[stage], options);
    if (format === 'svg') {
      download(url);
      setStatus(atlasEra(options) === 'all' ? 'Drawing a page for every era of the history. The download starts when the last is done…' : 'Drawing the atlas page…', 'info', atlasEra(options) === 'all' ? 12 : 6);
      return;
    }
    setStatus(`Drawing the atlas page at ${format} dpi…`);
    try {
      const resp = await fetch(url);
      if (!resp.ok) {
        let message = `the server answered ${resp.status}`;
        try {
          message = ((await resp.json()) as { error?: string }).error ?? message;
        } catch {
          // not JSON: keep the status
        }
        throw new Error(message);
      }
      const png = await rasterize(await resp.text(), format);
      const href = URL.createObjectURL(png);
      download(href, atlasFileName(String(params.seed), options, format));
      window.setTimeout(() => URL.revokeObjectURL(href), 30_000);
      setStatus('Atlas page saved.', 'info', 5);
    } catch (err) {
      setStatus(`Could not make the atlas page: ${(err as Error).message}.`, 'error');
    }
  }, (options, format) => {
    // The key to the hex page: the dialog stays open, for the page itself.
    const stage = [...schema.stages].reverse().find((s) => manifest(s));
    if (!stage || !manifest('countries')) {
      setStatus('There is no finished world to make a hex key of yet. Press Generate first.');
      return;
    }
    download(hexKeyURL(world.keys[stage], options, format) + fantasyQuery());
    setStatus(format === 'md' ? 'Writing the encounters and rumours of every hex…' : 'Writing the hex key…', 'info', 6);
  });
  for (const item of saveItems) {
    item.addEventListener('click', () => {
      saving.close();
      const what = item.dataset.save ?? '';
      const stage = [...schema.stages].reverse().find((s) => manifest(s));
      if (what === 'picture') {
        void savePicture();
        return;
      }
      if (what === 'video') {
        void recording.record();
        return;
      }
      if (what === 'atlas') {
        if (!stage || !manifest('countries')) {
          setStatus('There is no finished world to print yet. Press Generate first.');
          return;
        }
        // The eras before the present, which is the history's last; the dialog opens on the one the timeline shows.
        const eras = (app.historyNow()?.eras ?? []).slice(0, -1).map((e) => e.yearsAgo);
        atlasDialog.open({ bounds: visibleBounds(app.scene.pick, canvas.clientWidth, canvas.clientHeight), seed: String(params.seed), eras, era: app.eraShown() });
        return;
      }
      if (what === 'gazetteer' || what === 'gazetteer-md') {
        if (!stage || !manifest('countries')) {
          setStatus('The gazetteer describes the countries. Generate the world through its countries first.');
          return;
        }
        download(api.gazetteerURL(world.keys[stage], what === 'gazetteer' ? 'html' : 'md', String(app.params.notes ?? '')));
        setStatus('Writing the gazetteer…', 'info', 6);
        return;
      }
      if (what === 'site') {
        if (!stage || !manifest('countries')) {
          setStatus('The site has a page for every country. Generate the world through its countries first.');
          return;
        }
        download(api.siteURL(world.keys[stage], String(app.params.notes ?? '')));
        setStatus('Writing the pages and drawing a map for every country. The download starts when the last is done…', 'info', 12);
        return;
      }
      if (what === 'tiles') {
        if (!stage || !manifest('countries')) {
          setStatus('The tiles come with the borders and names. Generate the world through its countries first.');
          return;
        }
        download(api.tilesURL(world.keys[stage]));
        setStatus('Cutting 1,365 map tiles. The download starts when the last is done…', 'info', 10);
        return;
      }
      if (what === 'heightmap' || what === 'svg' || what === 'geojson') {
        // These need the finished terrain; the map also the countries on it.
        if (!stage || !manifest('erosion') || (what !== 'heightmap' && !manifest('countries'))) {
          setStatus('There is no finished world to export yet. Press Generate first.');
          return;
        }
        const key = world.keys[stage];
        const size = Math.max(4096, view.textureSize);
        download(what === 'heightmap' ? api.heightmapURL(key, size) : api.vectorURL(key, what));
        setStatus(what === 'heightmap' ? `Rendering the heightmap, ${size} × ${size / 2}…` : 'Drawing the map…', 'info', 6);
        return;
      }
      const kind = what === 'recipe' ? 'recipe' : what === 'world' ? 'world' : 'full';
      if (!stage || (kind !== 'recipe' && !manifest('erosion'))) {
        setStatus('There is no finished world to save yet. Press Generate first.');
        return;
      }
      if (kind === 'world') {
        // Everything generated so far, up to the last stage that is there.
        download(api.exportURL(world.keys[stage], 'world', false, String(app.params.notes ?? '')));
        setStatus(
          manifest(schema.final)
            ? 'Gathering everything into one file. It is large: the download takes a moment to start…'
            : `Gathering everything generated so far, through ${stage}. Generate the world to the end for its countries and history too.`,
          'info',
          10,
        );
        return;
      }
      download(api.exportURL(world.keys[stage], kind, what === 'full-frames', String(app.params.notes ?? '')));
    });
  }
}
