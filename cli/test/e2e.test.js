// The whole tool against the real engine: the program is run as a user runs
// it, and what it writes is looked at. Skipped where the engine has not been
// built (npm run build).

import assert from 'node:assert/strict';
import { execFile } from 'node:child_process';
import { existsSync, mkdtempSync, readdirSync, readFileSync, rmSync, statSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { after, before, describe, test } from 'node:test';
import { fileURLToPath } from 'node:url';

import { findBinary, startServer } from '../src/engine.js';
import { OPTIONS } from '../src/options.js';
import { flagOf } from '../src/settings.js';
import { withSettings } from '../scripts/readme.mjs';

const bin = join(dirname(fileURLToPath(import.meta.url)), '..', 'bin', 'atlas-engine.js');

let built = true;
try {
  findBinary();
} catch {
  built = false;
}

/** Runs the program and resolves with how it ended. */
function run(args, options = {}) {
  return new Promise((resolve) => {
    execFile(process.execPath, [bin, ...args], { maxBuffer: 64 << 20, ...options }, (err, stdout, stderr) => {
      resolve({ code: err ? (err.code ?? 1) : 0, stdout, stderr });
    });
  });
}

// A world small enough to grow in a second or two.
const SMALL = ['--tectonic-level', '5', '--surface-level', '7', '--drift-steps', '40', '--country-count', '12', '--city-count', '30'];

const isPNG = (file) => readFileSync(file).subarray(0, 8).equals(Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]));
const isZip = (file) => readFileSync(file).subarray(0, 2).toString() === 'PK';

describe('atlas-engine, with its engine', { skip: built ? false : 'the engine is not built: npm run build' }, () => {
  let dir;
  before(() => {
    dir = mkdtempSync(join(tmpdir(), 'atlas-engine-test-'));
  });
  after(() => {
    rmSync(dir, { recursive: true, force: true });
  });

  test('every setting of the engine is a flag, and none hides behind an option of the tool', async () => {
    const r = await run(['settings', '--json']);
    assert.equal(r.code, 0, r.stderr);
    const settings = JSON.parse(r.stdout);
    assert.ok(settings.length > 80, `${settings.length} settings`);
    const fold = (flag) => flag.replace(/-/g, '').toLowerCase();
    const own = new Set(Object.values(OPTIONS).flatMap((spec) => Object.keys(spec)).map(fold));
    for (const s of settings) {
      assert.equal(s.flag, flagOf(s.key));
      assert.ok(!own.has(fold(s.flag)), `${s.flag} is also an option of the tool, which would hide the setting`);
      // --no-<switch> must not be taken for an option either.
      if (s.kind === 'bool') assert.ok(!own.has(fold(`no-${s.key}`)), `--no-${s.key}`);
    }
    // The listing a person reads has them all too.
    const text = await run(['settings']);
    for (const s of settings) assert.ok(text.stdout.includes(s.flag), s.flag);
  });

  test('the README lists the settings the engine has', async () => {
    const table = (await run(['settings', '--markdown'])).stdout;
    const file = join(dirname(fileURLToPath(import.meta.url)), '..', 'README.md');
    const readme = readFileSync(file, 'utf8').replaceAll('\r', '');
    assert.equal(withSettings(readme, table), readme, 'the settings changed: run "node scripts/readme.mjs" to write them into README.md');
  });

  test('presets and stages are listed', async () => {
    const presets = JSON.parse((await run(['presets', '--json'])).stdout);
    assert.ok(presets.some((p) => p.id === 'water'));
    const stages = JSON.parse((await run(['stages', '--json'])).stdout);
    assert.equal(stages.stages.at(-1), stages.final);
    assert.ok(stages.stages.includes('countries'));
  });

  test('a world is generated and written out', async () => {
    const out = join(dir, 'world');
    const r = await run([
      '--seed', 'e2e', ...SMALL, '--moons', '2', '--hold-sea-level',
      '--save', 'planet,recipe', '--preview', '--map', 'png,svg,geojson', '--size', '512', '--heightmap', '--heightmap-size', '2048',
      '--atlas', 'parchment,hex', '--paper', 'a4', '--hexes', '24', '--hexkey', 'csv,md', '--gazetteer', 'md', '--site', '--tiles', '1',
      '--layers', 'biome,temperature0*', '--textures', 'erosion.elevation', '--data', '--flags', '--script',
      '--zoom', '10,20,300,512', '--zoom-atlas', 'ink',
      '-o', out, '--json',
    ]);
    assert.equal(r.code, 0, r.stderr);
    const result = JSON.parse(r.stdout);
    assert.equal(result.seed, 'e2e');
    assert.equal(result.through, 'trade');
    assert.deepEqual(result.settings, { seed: 'e2e', tectonicLevel: 5, holdSeaLevel: 1, driftSteps: 40, surfaceLevel: 7, moons: 2, countryCount: 12, cityCount: 30 });
    assert.ok(result.world.countries >= 2 && result.world.landPct > 5, JSON.stringify(result.world));

    // Every file the result names is there, and is as large as it says.
    for (const f of result.files) assert.equal(statSync(join(out, f.path)).size, f.bytes, f.path);
    const paths = result.files.map((f) => f.path);
    for (const want of [
      'e2e.planet', 'e2e.planet.json', 'preview.png', 'map.png', 'map.svg', 'map.geojson', 'heightmap.png',
      'atlas-parchment.svg', 'atlas-hex.svg', 'hexkey.csv', 'hex-tables.md', 'gazetteer.md', 'site/index.html', 'site/style.css', 'site/maps/world.svg', 'webmap/index.html', 'webmap/map.js', 'webmap/tiles/0/0/0.jpg', 'webmap/tiles/1/1/1.jpg',
      'layers/biomes.biome.png', 'layers/climate.temperature01.png', 'layers/climate.temperature09.png',
      'textures/erosion.elevation.png', 'textures/index.json',
      'data/countries.json', 'data/chronicle.json', 'data/rivers.json', 'data/roads.json',
    ]) {
      assert.ok(paths.includes(want), `${want} was not written; got ${paths.join(', ')}`);
    }
    assert.equal(paths.filter((p) => p.startsWith('flags/')).length, result.world.countries);
    assert.ok(!paths.some((p) => p.endsWith('.part')));
    // --script: the page names its countries in their own letters, and a flag carries its country's name.
    assert.match(readFileSync(join(out, 'atlas-parchment.svg'), 'utf8'), /<g class="ns">/);
    const flag = paths.find((p) => p.startsWith('flags/'));
    assert.match(readFileSync(join(out, flag), 'utf8'), /fill="#f4efe2"/, flag);

    assert.ok(isZip(join(out, 'e2e.planet')));
    for (const png of ['preview.png', 'map.png', 'heightmap.png', 'layers/biomes.biome.png', 'textures/erosion.elevation.png']) assert.ok(isPNG(join(out, png)), png);
    assert.equal(JSON.parse(readFileSync(join(out, 'e2e.planet.json'), 'utf8')).params.moons, 2);
    assert.match(readFileSync(join(out, 'atlas-parchment.svg'), 'utf8'), /Drawn by Atlas Engine/);
    assert.equal(JSON.parse(readFileSync(join(out, 'map.geojson'), 'utf8')).type, 'FeatureCollection');
    assert.match(readFileSync(join(out, 'gazetteer.md'), 'utf8'), /^# /);
    // The site: a page for every country, each linked from the front page.
    const front = readFileSync(join(out, 'site', 'index.html'), 'utf8');
    const pages = paths.filter((p) => p.startsWith('site/countries/'));
    assert.equal(pages.length, result.world.countries);
    for (const p of pages) assert.ok(front.includes(`href="${p.slice('site/'.length)}"`), `${p} is not linked from the front page`);
    // The picture of a layer is in colours; the texture is the data, in 16-bit grey.
    assert.equal(readFileSync(join(out, 'textures/erosion.elevation.png'))[24], 16);
    assert.notEqual(readFileSync(join(out, 'layers/biomes.biome.png'))[25], 0);
    assert.equal(JSON.parse(readFileSync(join(out, 'textures/index.json'), 'utf8')).layers[0].unit, 'm');

    // The region.
    assert.equal(result.regions.length, 1);
    const region = join(out, result.regions[0].folder);
    assert.equal(result.regions[0].folder, 'zoom/20.00N-10.00E-300km');
    assert.equal(JSON.parse(readFileSync(join(region, 'region.json'), 'utf8')).size, 512);
    for (const png of ['terrain.png', 'biome.png', 'heightmap.png']) assert.ok(isPNG(join(region, png)), png);
    assert.ok(existsSync(join(region, 'atlas-ink.svg')));
    assert.ok(Array.isArray(JSON.parse(readFileSync(join(region, 'lairs.json'), 'utf8')).lairs));

    // The night sky over a town of this world, on a day and at an hour.
    const capital = JSON.parse(readFileSync(join(out, 'data', 'countries.json'), 'utf8')).countries[0].capital;
    const sky = await run(['--seed', 'e2e', ...SMALL, '--moons', '2', '--hold-sea-level', '--through', 'countries', '--sky', `${capital},120,22`, '--sky', capital, '-o', join(dir, 'sky'), '--json']);
    assert.equal(sky.code, 0, sky.stderr);
    const charts = JSON.parse(sky.stdout).files.map((f) => f.path);
    assert.equal(charts.length, 2, charts.join(', '));
    assert.ok(charts.every((p) => /^sky\/[a-z0-9-]+(-day120-22h)?\.svg$/.test(p)), charts.join(', '));
    assert.match(readFileSync(join(dir, 'sky', charts[0]), 'utf8'), new RegExp(`The sky over ${capital}`));

    // The saved world opens again, with its terrain as it was.
    const again = await run(['--open', join(out, 'e2e.planet'), '--through', 'erosion', '--save', 'recipe', '-o', join(dir, 'again'), '--json']);
    assert.equal(again.code, 0, again.stderr);
    const reopened = JSON.parse(again.stdout);
    assert.equal(reopened.seed, 'e2e');
    assert.equal(reopened.settings.moons, 2);
    assert.ok(reopened.params.importId, 'an opened .planet keeps its own terrain');
    assert.equal(Math.round(reopened.world.landPct * 10), Math.round(result.world.landPct * 10));
  });

  test('with nothing asked for, the world file and two pictures are written', async () => {
    const r = await run(['-s', 'plain', ...SMALL, '--through', 'biomes'], { cwd: dir });
    assert.equal(r.code, 0, r.stderr);
    assert.deepEqual(readdirSync(join(dir, 'plain')).sort(), ['map.png', 'plain.planet', 'preview.png']);
    assert.match(r.stdout, /^plain: \d+\.\d% land; 10 stages through biomes in /);
    assert.match(r.stderr, /\[10\/10\] biomes/);
    // --quiet says nothing at all.
    const quiet = await run(['-s', 'plain', ...SMALL, '--through', 'biomes', '--quiet'], { cwd: dir });
    assert.deepEqual([quiet.code, quiet.stdout, quiet.stderr], [0, '', '']);
  });

  test('a dry run writes nothing', async () => {
    const r = await run(['--preset', 'water', '--seed', 'dry', '--land-pct', '12', '--dry-run', '--json', '-o', join(dir, 'dry')]);
    assert.equal(r.code, 0, r.stderr);
    const plan = JSON.parse(r.stdout);
    assert.equal(plan.settings.landPct, 12, 'a setting given after a preset counts');
    assert.equal(plan.settings.countryCount, 14, 'the preset sets the rest');
    assert.deepEqual(plan.files, ['dry.planet', 'preview.png', 'map.png']);
    assert.ok(!existsSync(join(dir, 'dry')));
  });

  test('what cannot be done is said before any world is generated', async () => {
    const cases = [
      [['--seed', 'x', '--land-pct', '120'], /--land-pct takes a number from 5 to 95/],
      [['--seed', 'x', '--save', 'everything'], /--save takes planet, world, recipe/],
      [['--seed', 'x', '--through', 'weather'], /there is no stage "weather"/],
      [['--seed', 'x', '--through', 'biomes', '--flags'], /--flags needs the countries/],
      [['--seed', 'x', '--atlas', 'parchment', '--paper', 'a9'], /paper must be/],
      [['--seed', 'x', '--atlas', 'watercolour'], /style/],
      [['--seed', 'x', '--heightmap', '--heightmap-size', '1000'], /size must be 2048, 4096 or 8192/],
      [['--seed', 'x', '--zoom', 'nowhere,wide'], /not a number of km/],
      [['--seed', 'x', '--paper', 'a4'], /--paper is for --atlas pages/],
      [['--seed', 'x', '--script'], /--script letters --atlas pages and --flags/],
      [['--seed', 'x', '--sky', 'Monora,noon'], /"noon" is not a day/],
      [['--seed', 'x', '--through', 'biomes', '--sky', 'Monora'], /--sky needs the countries/],
      [['--seed', 'x', '--preset', 'lava'], /no preset "lava"/],
      [['--seed', 'x', '--open', join(dir, 'missing.planet')], /there is no file/],
      [['--seed', 'x', 'stray'], /"stray" is neither an option nor the value of one/],
    ];
    for (const [args, message] of cases) {
      const t0 = Date.now();
      const r = await run([...args, '-o', join(dir, 'never')]);
      assert.equal(r.code, 2, `${args.join(' ')}: ${r.stderr}`);
      assert.match(r.stderr, message);
      assert.equal(r.stdout, '');
      assert.ok(Date.now() - t0 < 5000, `${args.join(' ')} took long enough to have generated a world`);
    }
    assert.ok(!existsSync(join(dir, 'never')));
  });

  test('an engine that already runs is used through --server', async () => {
    const server = await startServer();
    try {
      const out = join(dir, 'remote');
      const r = await run(['--server', server.url, '--seed', 'remote', ...SMALL, '--through', 'sealevel', '--layers', 'mask', '-o', out, '--json']);
      assert.equal(r.code, 0, r.stderr);
      assert.deepEqual(JSON.parse(r.stdout).files.map((f) => f.path), ['layers/sealevel.mask.png']);
      // The address may come from the environment, and without its scheme.
      const env = await run(['version', '--json'], { env: { ...process.env, ATLAS_ENGINE_SERVER: server.url.replace('http://', '') } });
      assert.match(JSON.parse(env.stdout).engine, /^\d+\.\d+\.\d+$/);
      const local = await run(['--server', server.url, '--cache-mb', '512', '--seed', 'x']);
      assert.equal(local.code, 2);
    } finally {
      await server.stop();
    }
    const gone = await run(['--server', server.url, '--seed', 'x']);
    assert.equal(gone.code, 1);
    assert.match(gone.stderr, /Cannot reach the engine at/);
  });

  test('explore sums seeds up', async () => {
    const r = await run(['explore', '--seeds', 'terra,vesper', '--tectonic-level', '5', '--drift-steps', '40', '--json', '-o', join(dir, 'seeds')]);
    assert.equal(r.code, 0, r.stderr);
    const seeds = JSON.parse(r.stdout);
    assert.deepEqual(seeds.map((s) => s.seed), ['terra', 'vesper']);
    for (const s of seeds) {
      assert.ok(s.continents >= 1 && s.landPct > 5, JSON.stringify(s));
      assert.ok(isPNG(s.picture));
    }
  });
});
