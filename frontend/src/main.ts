import '@fontsource-variable/inter/wght.css';
import './style.css';

import { api, type Plan, type Schema } from './api/client';
import { createCore, type App } from './app/app';
import { setupClicks } from './app/clicks';
import { createControls } from './app/controls';
import { createDisplay } from './app/display';
import { createLink } from './app/link';
import { createRecent } from './app/recent';
import { storedUnits } from './app/units';
import { setUnits } from './units';
import { setupKeys } from './app/keys';
import { createPlaces } from './app/places';
import { createProbe } from './app/probe';
import { createRun } from './app/run';
import { setupSaveMenu } from './app/savemenu';
import { createScene } from './app/scene';
import { createStatus } from './app/status';
import { createTools } from './app/tools';
import { setupTopBar } from './app/topbar';
import { createCodexPart } from './app/codex';
import { createSkyPart } from './app/sky';
import { createTour } from './app/tour';
import { fillIcons } from './ui/icons';
import { GROUPS, groupsFor } from './ui/stages';

/**
 * Starts the page: asks the server what it can do, makes the parts of the app
 * (each in its own file under app/) and paints the world the address names.
 */
async function boot(): Promise<void> {
  // The units picked last time, before anything is written.
  setUnits(storedUnits());
  fillIcons();
  const status = createStatus();
  const { setStatus, setPill } = status;

  let schema: Schema;
  try {
    schema = await api.schema();
  } catch {
    setPill('error', 'Server not answering');
    setStatus('The planet server is not answering. Start it, then reload this page.', 'error');
    return;
  }

  // The pipeline shows the steps this server runs: an older one has no resources stage.
  GROUPS.splice(0, GROUPS.length, ...groupsFor(schema.stages));

  // The parts are made in the order their listeners must be heard in: a tap is
  // read before the Sculpt tool sees it, and the menus before the keys.
  const app = { ...createCore(schema), status } as App;
  const { state, world } = app;
  app.scene = createScene(app);
  app.probe = createProbe(app);
  setupClicks(app);
  app.places = createPlaces(app);
  app.tools = createTools(app);
  app.display = createDisplay(app);
  app.run = createRun(app);
  app.controls = createControls(app);
  app.link = createLink(app, app.linkedView);
  app.recent = createRecent(app);
  setupTopBar(app);
  setupSaveMenu(app);
  // The tour hears Escape and the arrows before the other keys do.
  app.tour = createTour(app);
  app.sky = createSkyPart(app);
  app.codex = createCodexPart(app);
  setupKeys(app);

  // ---- first paint ---------------------------------------------------------
  app.controls.pipeline.select(state.selected);
  app.scene.applyView();
  app.run.syncChrome();
  await app.run.replan();
  if (state.plan) {
    const ready = (state.plan as Plan).order.filter((s) => (state.plan as Plan).cached[s]);
    app.run.adopt((state.plan as Plan).keys);
    await Promise.all(ready.map((s) => app.run.loadManifest(s, world.keys[s]).catch(() => undefined)));
    if ((state.plan as Plan).cached[schema.final]) state.baseline = app.run.snapshot();
    else setStatus('Press Generate to grow this planet from its seed.');
    app.run.syncChrome();
    app.tools.syncEditButton();
  }
}

void boot();
