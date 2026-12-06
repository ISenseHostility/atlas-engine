// The generate command: put a recipe together, have the engine run it, and
// write out what was asked for. Everything written comes from an endpoint the
// web app uses too; nothing is computed here.

import { existsSync, readFileSync } from 'node:fs';
import { mkdir, writeFile } from 'node:fs/promises';
import { dirname, join, relative, resolve } from 'node:path';

import { UsageError } from './args.js';
import { ApiError, eachLimit } from './client.js';
import { openEngine } from './engine.js';
import { runJob } from './job.js';
import { layerRows, selectLayers } from './layers.js';
import { OPTIONS } from './options.js';
import { changedSettings, findPreset, flagOf, resolveSettings, settingsFromLink } from './settings.js';
import { fileStem, formatBytes, formatCount, formatSeconds, slug, table } from './util.js';
import { findPlace, parseZoom, zoomFolder } from './zoom.js';

const SAVE_KINDS = ['planet', 'world', 'recipe'];
const MAP_KINDS = ['png', 'svg', 'geojson'];
const KEY_KINDS = ['csv', 'json'];
const BOOK_KINDS = ['html', 'md'];
const SIZES = [256, 512, 1024, 2048, 4096, 8192];

/** The options that ask for something to be written. With none of them, the usual three files are. */
const OUTPUTS = ['save', 'preview', 'map', 'layers', 'textures', 'heightmap', 'atlas', 'hexkey', 'gazetteer', 'data', 'flags', 'zoom', 'list-layers'];

/** A query string from the values that are set. */
function query(values) {
  const q = new URLSearchParams();
  for (const [k, v] of Object.entries(values)) if (v !== undefined && v !== '') q.set(k, String(v));
  return q.toString();
}

function oneOf(flag, given, allowed) {
  for (const v of given ?? []) {
    if (!allowed.includes(v)) throw new UsageError(`${flag} takes ${allowed.join(', ')}; got "${v}".`);
  }
}

/** Checks what can be checked before the engine is asked for anything. */
function checkOptions(opts) {
  oneOf('--save', opts.save, SAVE_KINDS);
  oneOf('--map', opts.map, MAP_KINDS);
  oneOf('--hexkey', opts.hexkey, KEY_KINDS);
  oneOf('--zoom-hexkey', opts['zoom-hexkey'], KEY_KINDS);
  oneOf('--gazetteer', opts.gazetteer, BOOK_KINDS);
  if (opts.size !== undefined && !SIZES.includes(Number(opts.size))) {
    throw new UsageError(`--size takes ${SIZES.join(', ')}; got "${opts.size}".`);
  }
  for (const flag of ['zoom-atlas', 'zoom-hexkey', 'zoom-plans']) {
    if (opts[flag] !== undefined && !opts.zoom) throw new UsageError(`--${flag} goes with --zoom, which says where to zoom in.`);
  }
  for (const flag of ['paper', 'orient', 'bbox', 'hexes', 'title', 'no-atlas-flags']) {
    if (opts[flag] !== undefined && !opts.atlas && !opts.hexkey && !(flag === 'title' && opts['zoom-atlas'])) {
      throw new UsageError(`--${flag} is for --atlas pages; ask for one, such as --atlas parchment.`);
    }
  }
  if (opts.frames && opts.save && !opts.save.includes('planet')) {
    throw new UsageError('--frames keeps the drift frames in the .planet file; add planet to --save.');
  }
  return (opts.zoom ?? []).map(parseZoom);
}

/**
 * Asks the engine whether it would take the options of an export, before any
 * world is generated for it. The export endpoints check their options first
 * and only then look for the world, so a key that names no world answers 400
 * for a bad option and 404 for good ones.
 */
async function preflight(client, opts) {
  const probe = async (path) => {
    try {
      await client.request(path);
    } catch (err) {
      if (err instanceof ApiError && err.status === 400) throw new UsageError(err.message);
      if (!(err instanceof ApiError) || err.status !== 404) throw err;
    }
  };
  const page = { paper: opts.paper, orient: opts.orient, bbox: opts.bbox, hexes: opts.hexes };
  for (const style of opts.atlas ?? []) await probe(`/api/export/atlas?${query({ key: '-', style, ...page })}`);
  if (opts.hexkey) await probe(`/api/export/hexkey?${query({ key: '-', ...page })}`);
  if (opts.heightmap) await probe(`/api/export/heightmap?${query({ key: '-', size: opts['heightmap-size'] })}`);
  for (const style of opts['zoom-atlas'] ?? []) await probe(`/api/regions/-/atlas?${query({ style })}`);
}

/** Puts the recipe together: the defaults, then a preset, an opened file, a link, and the settings given as flags. */
async function buildRecipe(client, schema, opts, extra, report) {
  let params = { ...schema.defaults };
  if (opts.preset !== undefined) Object.assign(params, findPreset(schema, opts.preset).params);
  let openedSeed;
  if (opts.open !== undefined) {
    if (!existsSync(opts.open)) throw new UsageError(`--open: there is no file ${opts.open}.`);
    let opened;
    try {
      opened = await client.upload('/api/import', opts.open);
    } catch (err) {
      if (err instanceof ApiError && err.status === 413) {
        throw new Error(`${err.message}. A .world file is large: open the .planet saved from the same world instead, or raise the server's -max-upload-mb.`);
      }
      throw err;
    }
    params = { ...opened.params };
    openedSeed = params.seed;
    if (opened.warning) report.warn(opened.warning);
  }
  if (opts.link !== undefined) Object.assign(params, settingsFromLink(schema, opts.link));
  const own = Object.keys(OPTIONS.generate).map((name) => `--${name}`);
  Object.assign(params, resolveSettings(schema, extra, own));
  // An opened world's terrain belongs to its seed; another seed starts afresh.
  if (openedSeed !== undefined && params.seed !== openedSeed) delete params.importId;
  if (opts.biomes !== undefined) {
    try {
      params.biomeTable = JSON.parse(readFileSync(opts.biomes, 'utf8'));
    } catch (err) {
      throw new UsageError(`--biomes: cannot read ${opts.biomes} as JSON: ${err.message}`);
    }
  }
  return params;
}

/** What a run will write, in words, for --dry-run. */
function plannedFiles(opts, stem) {
  const files = [];
  for (const kind of opts.save ?? []) files.push({ planet: `${stem}.planet`, world: `${stem}.world`, recipe: `${stem}.planet.json` }[kind]);
  if (opts.preview) files.push('preview.png');
  for (const kind of opts.map ?? []) files.push(`map.${kind}`);
  if (opts.heightmap) files.push('heightmap.png');
  for (const style of opts.atlas ?? []) files.push(`atlas-${style}.svg`);
  for (const kind of opts.hexkey ?? []) files.push(`hexkey.${kind}`);
  for (const kind of opts.gazetteer ?? []) files.push(`gazetteer.${kind}`);
  if (opts.layers) files.push(`layers/ (${opts.layers.join(', ')})`);
  if (opts.textures) files.push(`textures/ (${opts.textures.join(', ')})`);
  if (opts.data) files.push('data/');
  if (opts.flags) files.push('flags/');
  if (opts.zoom) files.push(`zoom/ (${opts.zoom.length} ${opts.zoom.length === 1 ? 'region' : 'regions'})`);
  return files;
}

/**
 * @param {Record<string, any>} opts
 * @param {import('./args.js').Extra[]} extra
 * @param {{ reporter: ReturnType<import('./progress.js').createReporter>, print: (text: string) => void, onInterrupt: (fn: () => Promise<void>) => void }} io
 */
export async function generate(opts, extra, io) {
  const report = io.reporter;
  opts = { ...opts };
  const zooms = checkOptions(opts);
  if (!OUTPUTS.some((name) => opts[name] !== undefined)) {
    opts.save = ['planet'];
    opts.preview = true;
    opts.map = ['png'];
  }

  const engine = await openEngine(opts, { log: report.engineLog });
  io.onInterrupt(engine.close);
  try {
    const { client } = engine;
    const schema = await client.json('/api/schema');
    const recipe = await buildRecipe(client, schema, opts, extra, report);
    const through = opts.through ?? schema.final;
    if (!schema.stages.includes(through)) {
      throw new UsageError(`--through: there is no stage "${through}". The stages are: ${schema.stages.join(', ')}.`);
    }
    const stages = schema.stages.slice(0, schema.stages.indexOf(through) + 1);
    const ran = (stage) => stages.includes(stage);
    const needs = (flag, stage, why) => {
      if (!ran(stage)) throw new UsageError(`${flag} needs ${why}: run through ${stage} or later (--through ${through} stops before it).`);
    };
    if (opts.flags) needs('--flags', 'countries', 'the countries');
    if (opts.save?.includes('world')) needs('--save world', 'erosion', 'the finished terrain');
    if (zooms.some((z) => z.name)) needs('--zoom by name', 'countries', 'the names the countries stage gives');
    await preflight(client, opts);

    if (opts['dry-run']) {
      const plan = await client.post('/api/plan', recipe);
      const stem = fileStem(plan.params.seed);
      const out = resolve(opts.out ?? stem);
      const changed = changedSettings(schema, plan.params);
      const files = plannedFiles(opts, stem);
      if (opts.json) {
        io.print(JSON.stringify({ dryRun: true, seed: plan.params.seed, through, out, settings: changed, params: plan.params, files }, null, 2));
      } else if (!opts.quiet) {
        const flags = Object.entries(changed).map(([key, value]) => [`  ${flagOf(key)}`, String(value).length > 60 ? `${String(value).slice(0, 57)}...` : String(value)]);
        io.print(`The settings that differ from the defaults:\n${flags.length ? table(flags) : '  none'}`);
        io.print(`Runs ${stages.length} stages, through ${through}.`);
        io.print(`Would write into ${out}:\n${files.map((f) => `  ${f}`).join('\n') || '  nothing'}`);
      }
      return;
    }

    // Run it.
    const t0 = Date.now();
    let jobId;
    io.onInterrupt(async () => {
      // An engine of our own goes with us; one that is shared is told to stop this run.
      if (jobId && !engine.local) await client.delete(`/api/jobs/${jobId}`).catch(() => {});
    });
    const job = await runJob(client, recipe, through, { onStart: (j) => (jobId = j.jobId), onEvent: report.run(stages) });
    jobId = undefined;
    const took = Date.now() - t0;
    report.clear();
    const params = job.params;
    const keys = job.keys;
    const key = keys[through];
    const stem = fileStem(params.seed);
    const out = resolve(opts.out ?? stem);
    const notes = params.notes || undefined;

    const manifests = new Map();
    const manifest = (stage) => {
      if (!manifests.has(stage)) manifests.set(stage, client.json(`/api/stages/${keys[stage]}/manifest`));
      return manifests.get(stage);
    };

    // What the world is like, in a line.
    const world = { seed: params.seed };
    if (ran('erosion')) world.landPct = (await manifest('erosion')).stats?.landPct;
    if (ran('countries')) {
      const m = await manifest('countries');
      world.countries = m.countries?.length ?? 0;
      world.cities = m.cities?.length ?? 0;
      world.population = (m.countries ?? []).reduce((sum, c) => sum + (c.population ?? 0), 0);
    }
    if (!opts.json && !opts.quiet) {
      const facts = [];
      if (world.landPct !== undefined) facts.push(`${world.landPct.toFixed(1)}% land`);
      if (world.countries !== undefined) facts.push(`${world.countries} countries`, `${world.cities} cities`, `${formatCount(world.population / 1e6)} million people`);
      io.print(`${params.seed}: ${facts.length ? `${facts.join(', ')}; ` : ''}${stages.length} stages through ${through} in ${formatSeconds(took)}`);
    }

    // Write it out.
    const written = [];
    const shown = (file) => relative(process.cwd(), join(out, file)) || '.';
    const record = (file, bytes) => {
      written.push({ path: file.split('\\').join('/'), bytes });
      if (!opts.json && !opts.quiet) io.print(`  ${shown(file)}  ${formatBytes(bytes)}`);
    };
    const save = async (file, path) => {
      report.status(`writing ${shown(file)}`);
      const bytes = await client.save(path, join(out, file));
      report.clear();
      record(file, bytes);
    };
    const write = async (file, text) => {
      await mkdir(dirname(join(out, file)), { recursive: true });
      await writeFile(join(out, file), text);
      record(file, Buffer.byteLength(text));
    };
    await mkdir(out, { recursive: true });

    for (const kind of opts.save ?? []) {
      if (kind === 'planet') await save(`${stem}.planet`, `/api/export?${query({ key, kind: 'full', frames: opts.frames ? 1 : undefined, notes })}`);
      if (kind === 'world') await save(`${stem}.world`, `/api/export?${query({ key, kind: 'world', notes })}`);
      if (kind === 'recipe') await save(`${stem}.planet.json`, `/api/export?${query({ key, kind: 'recipe', notes })}`);
    }
    if (opts.preview) await save('preview.png', `/api/preview.png?${query({ key })}`);
    for (const kind of opts.map ?? []) {
      if (kind === 'png') await save('map.png', `/api/export/picture?${query({ key, size: opts.size })}`);
      else await save(`map.${kind}`, `/api/export/vector?${query({ key, format: kind })}`);
    }
    if (opts.heightmap) await save('heightmap.png', `/api/export/heightmap?${query({ key, size: opts['heightmap-size'] })}`);
    const page = { paper: opts.paper, orient: opts.orient, bbox: opts.bbox, hexes: opts.hexes };
    for (const style of opts.atlas ?? []) {
      await save(`atlas-${style}.svg`, `/api/export/atlas?${query({ key, style, ...page, title: opts.title, flags: opts['no-atlas-flags'] ? undefined : 1 })}`);
    }
    for (const kind of opts.hexkey ?? []) await save(`hexkey.${kind}`, `/api/export/hexkey?${query({ key, format: kind, ...page })}`);
    for (const kind of opts.gazetteer ?? []) await save(`gazetteer.${kind}`, `/api/export/gazetteer?${query({ key, format: kind, notes })}`);

    if (opts.layers || opts.textures || opts['list-layers']) {
      const stageLayers = [];
      for (const stage of stages) stageLayers.push({ stage, key: keys[stage], layers: (await manifest(stage)).layers ?? [] });
      if (opts['list-layers']) {
        if (opts.json) world.layers = stageLayers.map((s) => ({ stage: s.stage, layers: s.layers }));
        else io.print(table(layerRows(stageLayers)));
      }
      const size = opts.size ?? 2048;
      if (opts.layers) {
        // The normal map is light for a shader, not a picture of anything.
        const picked = selectLayers(stageLayers, opts.layers).filter((p) => p.layer !== 'normals');
        await eachLimit(picked, 4, (p) => save(join('layers', `${p.stage}.${p.layer}.png`), `/api/stages/${p.key}/layers/${p.layer}?${query({ size, picture: 1 })}`));
      }
      if (opts.textures) {
        const picked = selectLayers(stageLayers, opts.textures);
        await eachLimit(picked, 4, (p) => save(join('textures', `${p.stage}.${p.layer}.png`), `/api/stages/${p.key}/layers/${p.layer}?${query({ size })}`));
        await write(
          join('textures', 'index.json'),
          `${JSON.stringify(
            {
              about:
                'Equirectangular textures, as the web app reads them. gray16 and gray8 hold numbers: value = min + pixel / full scale × (max − min), ' +
                'full scale being 65535 or 255; where log is true the number is log10(1 + value). A categorical layer holds the id of a class in each pixel. ' +
                'rgb8 holds a vector: red is east and green north, each from −1 at 0 to +1 at 255, in units of max.',
              size: Number(size),
              layers: picked.map((p) => ({ file: `${p.stage}.${p.layer}.png`, stage: p.stage, ...p.info })),
            },
            null,
            1,
          )}\n`,
        );
      }
    }

    if (opts.data) {
      for (const stage of stages) await save(join('data', `${stage}.json`), `/api/stages/${keys[stage]}/manifest`);
      if (ran('hydrology')) await save(join('data', 'rivers.json'), `/api/stages/${keys.hydrology}/rivers`);
      if (ran('countries')) await save(join('data', 'roads.json'), `/api/stages/${keys.countries}/roads`);
    }

    if (opts.flags) {
      const countries = (await manifest('countries')).countries ?? [];
      await eachLimit(countries, 6, (c) =>
        save(join('flags', `${String(c.id).padStart(3, '0')}-${slug(c.name, 'country')}.svg`), `/api/stages/${keys.countries}/flags/${c.id}.svg?w=480`),
      );
    }

    const regions = [];
    for (const [i, spec] of zooms.entries()) {
      let { lon, lat } = spec;
      if (spec.name) {
        const place = findPlace(await manifest('countries'), spec.name);
        if (!place) {
          const some = ((await manifest('countries')).countries ?? []).slice(0, 6).map((c) => c.capital).join(', ');
          throw new Error(`--zoom: this world has no place called "${spec.name}". Its towns include ${some}; --data writes every name into data/countries.json.`);
        }
        ({ lon, lat } = place);
      }
      report.status(`working out the region ${opts.zoom[i]}`);
      const region = await postRegion(client, { key, lon, lat, sizeKm: spec.sizeKm ?? 0, size: spec.size ?? 0 });
      report.clear();
      const dir = join('zoom', zoomFolder(spec, region));
      const at = `/api/regions/${region.id}`;
      await write(join(dir, 'region.json'), `${JSON.stringify(region, null, 1)}\n`);
      for (const layer of region.layers) await save(join(dir, `${layer}.png`), `${at}/layers/${layer}`);
      await save(join(dir, 'heightmap.png'), `${at}/heightmap`);
      for (const style of opts['zoom-atlas'] ?? []) await save(join(dir, `atlas-${style}.svg`), `${at}/atlas?${query({ style, title: opts.title })}`);
      for (const kind of opts['zoom-hexkey'] ?? []) await save(join(dir, `hexkey.${kind}`), `${at}/hexkey?${query({ format: kind })}`);
      if (opts['zoom-plans']) {
        for (const [n, town] of region.towns.entries()) {
          await save(join(dir, 'plans', `${String(n).padStart(2, '0')}-${slug(town.name, 'town')}.json`), `${at}/towns/${n}/plan`);
        }
      }
      regions.push({ folder: dir.split('\\').join('/'), lon: region.lon, lat: region.lat, sizeKm: region.sizeKm, size: region.size, kmPerPixel: region.kmPerPixel, towns: region.towns.length });
    }

    if (opts.json) {
      io.print(
        JSON.stringify(
          { seed: params.seed, through, engine: schema.engine, arch: schema.arch, seconds: took / 1000, out, world, settings: changedSettings(schema, params), params, keys, files: written, regions },
          null,
          2,
        ),
      );
    }
  } finally {
    report.clear();
    await engine.close();
  }
}

/** Asks for a region; the engine builds one at a time, so a busy one is asked again a little later. */
async function postRegion(client, body) {
  for (let attempt = 0; ; attempt++) {
    try {
      return await client.post('/api/regions', body);
    } catch (err) {
      // 503 is also what a region that took too long answers; that one is not worth asking for again.
      if (!(err instanceof ApiError) || err.status !== 503 || !/busy/.test(err.message) || attempt >= 5) throw err;
      await new Promise((r) => setTimeout(r, 5000));
    }
  }
}
