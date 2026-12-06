import { api } from '../api/client';
import { planetInside } from '../api/worldfile';
import { applyPreset, decodeRecipe, presetOf, recipeURL } from '../state';
import { h } from '../ui/controls';
import { createSeedExplorer } from '../ui/explorer';
import { attachMenu } from '../ui/menu';
import type { App } from './app';
import { el } from './dom';

/** The top bar: the seed and its explorer, the presets, the link, and opening a saved world. */
export function setupTopBar(app: App): void {
  const { schema, defaults, params, terrainKeys, state, requestParams } = app;
  const { setStatus } = app.status;

  const randomSeed = () => {
    const a = ['ve', 'ka', 'lo', 'mi', 'ra', 'tha', 'no', 'el', 'sy', 'ur', 'da', 'qu', 'is', 'ae', 'bren', 'cor', 'fa', 'hal'];
    const b = ['ria', 'ldor', 'nth', 'mere', 'ssa', 'von', 'tir', 'lune', 'ros', 'wyn', 'dar', 'phe', 'gar', 'lis'];
    const pick = (list: string[]) => list[Math.floor(Math.random() * list.length)];
    return `${pick(a)}${pick(a)}${pick(b)}-${Math.floor(100 + Math.random() * 900)}`;
  };

  const fileInput = el<HTMLInputElement>('file');
  const seedInput = el<HTMLInputElement>('seed');

  /** After settings were replaced wholesale: an opened file, a pasted link, a new seed. */
  const refreshInputs = () => {
    seedInput.value = String(params.seed);
    app.controls.settings.refresh();
    app.run.syncChrome();
  };

  seedInput.addEventListener('input', () => {
    params.seed = seedInput.value;
    state.importId = null;
    app.tools.dropEdits();
    app.run.syncChrome();
    app.run.queuePlan();
  });
  seedInput.addEventListener('keydown', (e) => {
    if (e.key === 'Enter') void app.run.generate();
  });
  const explorer = createSeedExplorer(randomSeed, (seed) => {
    state.importId = null;
    params.seed = seed;
    // A sketch would put the same land on every seed: the one picked is shown as it is.
    params.sketch = '';
    params.brushes = '';
    app.tools.dropEdits();
    refreshInputs();
    history.replaceState(null, '', recipeURL(location.pathname, params, defaults));
    app.run.syncChrome();
    void app.run.generate();
  });
  el('explore-seeds').addEventListener('click', () => explorer.open(requestParams()));
  el('random-seed').addEventListener('click', () => {
    state.importId = null;
    params.seed = randomSeed();
    app.tools.dropEdits();
    refreshInputs();
    app.run.queuePlan();
  });
  el('copy-link').addEventListener('click', async () => {
    // The link says what is on screen now: the layer, the clock, the card and the pin.
    app.link.capture();
    history.replaceState(null, '', recipeURL(location.pathname, params, defaults));
    const shows = app.link.describe();
    try {
      await navigator.clipboard.writeText(location.href);
      setStatus(
        `Link copied. It carries the seed and every setting${shows ? `, and opens on what you see: ${shows}` : ''}. Where it is pasted it shows a picture of the planet.`,
        'info',
        shows ? 10 : 7,
      );
    } catch {
      setStatus('Could not copy the link. It is in the address bar.', 'info', 8);
    }
  });
  el('open').addEventListener('click', () => fileInput.click());

  // Presets: a kind of world to start from. The seed stays; every other setting is the preset's or goes back to its default.
  const presets = schema.presets ?? [];
  const presetMenu = el<HTMLDivElement>('preset-menu');
  el('preset-wrap').hidden = presets.length === 0;
  presetMenu.append(h('p', 'menu-heading', 'Start from · your seed stays'));
  const choosing = attachMenu(el<HTMLButtonElement>('presets'), presetMenu, () => {
    const now = presetOf(presets, params, defaults);
    for (const item of presetMenu.querySelectorAll<HTMLButtonElement>('[data-preset]')) item.setAttribute('aria-checked', String(item.dataset.preset === now));
  });
  for (const preset of presets) {
    const item = h('button');
    item.type = 'button';
    item.setAttribute('role', 'menuitemradio');
    item.dataset.preset = preset.id;
    item.append(h('b', '', preset.name), h('small', '', preset.about));
    item.addEventListener('click', () => {
      choosing.close();
      const next = applyPreset(preset, params, defaults);
      const changed = Object.keys(next).filter((key) => next[key] !== params[key]);
      // A world opened from a file is left behind once its terrain settings change.
      if (changed.some((key) => terrainKeys.has(key))) state.importId = null;
      // The defaults hold no hand edits, so a preset leaves none.
      Object.assign(params, next);
      app.tools.editsReplaced();
      refreshInputs();
      app.scene.applyView();
      app.run.queuePlan();
      const count = `${changed.length} ${changed.length === 1 ? 'setting' : 'settings'}`;
      setStatus(changed.length ? `${preset.name}: ${count} changed. Press Generate to grow this world.` : `The settings already are those of ${preset.name}.`, 'info', 8);
    });
    presetMenu.append(item);
  }

  fileInput.addEventListener('change', async () => {
    const file = fileInput.files?.[0];
    fileInput.value = '';
    if (!file || state.job) return;
    setStatus(`Opening ${file.name}…`);
    try {
      // Of a .world only the .planet inside is read, so only that is sent.
      const result = await api.importFile(await planetInside(file), file.name);
      for (const key of Object.keys(defaults)) {
        const v = result.params[key];
        if (typeof v === typeof defaults[key]) params[key] = v as string | number;
      }
      state.biomeTable = result.params.biomeTable ? JSON.stringify(result.params.biomeTable) : null;
      state.importId = typeof result.params.importId === 'string' ? result.params.importId : null;
      // The file's own hand edits came with its settings; a file from before there were any has none.
      if (typeof params.edits === 'string' && typeof result.params.edits !== 'string') params.edits = '';
      app.tools.editsReplaced();
      refreshInputs();
      app.scene.applyView();
      await app.run.replan();
      await app.run.generate();
      // After generate(), which clears the note: say what is happening and why.
      setStatus(result.warning || (result.kind === 'full' ? 'Opened the saved world. Recomputing climate, rivers and biomes…' : 'Opened the recipe. Regenerating the world…'), 'info', result.warning ? 0 : 8);
    } catch (err) {
      setStatus(`Could not open ${file.name}: ${(err as Error).message}`, 'error');
    }
  });

  // A link from before the recipe moved into the query string, pasted over this page.
  addEventListener('hashchange', () => {
    if (location.hash.length < 2) return;
    state.importId = null;
    Object.assign(params, decodeRecipe(location.hash, defaults));
    app.tools.editsReplaced();
    refreshInputs();
    app.run.queuePlan();
  });

  seedInput.value = String(params.seed);
}
