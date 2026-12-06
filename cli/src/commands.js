// The smaller commands: explore, settings, presets, stages, serve, version.

import { existsSync, readFileSync } from 'node:fs';
import { mkdir, writeFile } from 'node:fs/promises';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

import { UsageError } from './args.js';
import { findBinary, openEngine, startServer } from './engine.js';
import { OPTIONS } from './options.js';
import { findPreset, flagOf, resolveSettings, settingsFromLink, settingsMarkdown, settingsText } from './settings.js';
import { fileStem, table } from './util.js';

/** This package's own version. */
export function packageVersion() {
  const file = join(dirname(fileURLToPath(import.meta.url)), '..', 'package.json');
  return JSON.parse(readFileSync(file, 'utf8')).version;
}

/** Runs a command that only needs to ask the engine something. */
async function withEngine(opts, io, job) {
  const engine = await openEngine(opts, { log: io.reporter.engineLog });
  io.onInterrupt(engine.close);
  try {
    return await job(engine.client);
  } finally {
    await engine.close();
  }
}

function noSettings(extra, command) {
  if (extra.length > 0) throw new UsageError(`Unknown option ${extra[0].flag}. Run "atlas-engine help ${command}" for the options.`);
}

/** A seed like the ones the web app's dice roll: "velorldor-417". */
export function randomSeed(random = Math.random) {
  const a = ['ve', 'ka', 'lo', 'mi', 'ra', 'tha', 'no', 'el', 'sy', 'ur', 'da', 'qu', 'is', 'ae', 'bren', 'cor', 'fa', 'hal'];
  const b = ['ria', 'ldor', 'nth', 'mere', 'ssa', 'von', 'tir', 'lune', 'ros', 'wyn', 'dar', 'phe', 'gar', 'lis'];
  const pick = (list) => list[Math.floor(random() * list.length)];
  return `${pick(a)}${pick(a)}${pick(b)}-${Math.floor(100 + random() * 900)}`;
}

export async function explore(opts, extra, io) {
  let count = 8;
  if (opts.count !== undefined) {
    count = Number(opts.count);
    if (!Number.isInteger(count) || count < 1 || count > 200) throw new UsageError(`--count takes a whole number from 1 to 200; got "${opts.count}".`);
  }
  if (opts.count !== undefined && opts.seeds) throw new UsageError('Give --count for random seeds or --seeds for your own, not both.');
  await withEngine(opts, io, async (client) => {
    const schema = await client.json('/api/schema');
    const recipe = { ...schema.defaults };
    if (opts.preset !== undefined) Object.assign(recipe, findPreset(schema, opts.preset).params);
    if (opts.link !== undefined) Object.assign(recipe, settingsFromLink(schema, opts.link));
    const own = Object.keys(OPTIONS.explore).map((name) => `--${name}`);
    const given = resolveSettings(schema, extra, own);
    if (given.seed !== undefined && !opts.seeds) opts = { ...opts, seeds: [String(given.seed)] };
    Object.assign(recipe, given);
    const seeds = opts.seeds ?? Array.from({ length: count }, () => randomSeed());
    const out = opts.out === undefined ? undefined : resolve(opts.out);
    if (out) await mkdir(out, { recursive: true });

    const found = [];
    const rows = [['SEED', 'LAND', 'CONTINENTS', 'ISLANDS', 'INLAND SEAS', 'LARGEST', 'UPLAND']];
    for (const [i, seed] of seeds.entries()) {
      io.reporter.status(`looking at ${seed} (${i + 1} of ${seeds.length})`);
      const e = await client.post('/api/explore', { ...recipe, seed });
      const s = e.stats;
      const row = { seed: e.seed, ...s };
      if (out) {
        row.picture = join(out, `${fileStem(e.seed)}.png`);
        await writeFile(row.picture, Buffer.from(e.thumb.slice(e.thumb.indexOf(',') + 1), 'base64'));
      }
      found.push(row);
      rows.push([e.seed, `${s.landPct.toFixed(1)}%`, s.continents, s.islands, s.inlandSeas, `${s.largestPct.toFixed(1)}%`, `${s.mountainPct.toFixed(1)}%`]);
    }
    io.reporter.clear();
    if (opts.json) io.print(JSON.stringify(found, null, 2));
    else if (!opts.quiet) {
      io.print(table(rows));
      io.print('\nA continent is a landmass of 1% of the globe or more. LARGEST is the largest one\'s share of the globe, UPLAND the share of the land 1,500 m or more above the sea, before erosion.');
      if (out) io.print(`A small map of each seed is in ${out}.`);
    }
  });
}

export async function settings(opts, extra, io) {
  noSettings(extra, 'settings');
  await withEngine(opts, io, async (client) => {
    const schema = await client.json('/api/schema');
    if (opts.json) io.print(JSON.stringify(schema.params.map((s) => ({ flag: flagOf(s.key), ...s })), null, 2));
    else if (opts.markdown) io.print(settingsMarkdown(schema));
    else {
      io.print(settingsText(schema, { stage: opts.stage, hints: opts.hints }));
      if (!opts.hints) io.print('\n--hints adds a line of advice to each setting.');
    }
  });
}

export async function presets(opts, extra, io) {
  noSettings(extra, 'presets');
  await withEngine(opts, io, async (client) => {
    const schema = await client.json('/api/schema');
    const list = schema.presets ?? [];
    if (opts.json) return io.print(JSON.stringify(list, null, 2));
    const lines = [];
    for (const p of list) {
      lines.push(`${p.id}  (${p.name})`, `  ${p.about}`);
      const changes = Object.entries(p.params).map(([key, value]) => `${flagOf(key)} ${value}`);
      if (changes.length) lines.push(`  ${changes.join(' ')}`);
      lines.push('');
    }
    lines.push('Use one with --preset <id>; settings you give after it still count.');
    io.print(lines.join('\n'));
  });
}

export async function stages(opts, extra, io) {
  noSettings(extra, 'stages');
  await withEngine(opts, io, async (client) => {
    const schema = await client.json('/api/schema');
    if (opts.json) return io.print(JSON.stringify({ stages: schema.stages, final: schema.final }, null, 2));
    const counts = new Map();
    for (const s of schema.params) if (!s.hidden) counts.set(s.stage, (counts.get(s.stage) ?? 0) + 1);
    const rows = schema.stages.map((stage, i) => [String(i + 1).padStart(2), stage, counts.has(stage) ? `${counts.get(stage)} ${counts.get(stage) === 1 ? 'setting' : 'settings'}` : '']);
    io.print(table(rows));
    io.print(`\nA run goes through ${schema.final} unless --through names an earlier stage. climate1 and trade1 are the first passes of the two stages that run twice.`);
  });
}

export async function version(opts, extra, io) {
  noSettings(extra, 'version');
  const info = { cli: packageVersion() };
  try {
    await withEngine(opts, io, async (client) => {
      const schema = await client.json('/api/schema');
      info.engine = schema.engine;
      info.arch = schema.arch;
    });
  } catch (err) {
    info.engineError = err.message;
  }
  if (opts.json) return io.print(JSON.stringify(info, null, 2));
  io.print(`atlas-engine ${info.cli}`);
  io.print(info.engine ? `engine ${info.engine} (${info.arch})` : `engine: ${info.engineError}`);
}

/** Runs the web app on this machine until it is stopped. */
export async function serve(opts, extra, io) {
  noSettings(extra, 'serve');
  const whole = (flag, min, max, fallback) => {
    if (opts[flag] === undefined) return fallback;
    const n = Number(opts[flag]);
    if (!Number.isInteger(n) || n < min || n > max) throw new UsageError(`--${flag} takes a whole number from ${min} to ${max}; got "${opts[flag]}".`);
    return n;
  };
  const port = whole('port', 0, 65535, 8080);
  const args = [];
  const cache = whole('cache-mb', 64, 1 << 20, undefined);
  if (cache !== undefined) args.push('-cache-mb', String(cache));
  const jobs = whole('jobs', 1, 64, undefined);
  if (jobs !== undefined) args.push('-jobs', String(jobs));
  for (const [flag, name] of [['biomes', 'biome table'], ['habitability', 'habitability file']]) {
    if (opts[flag] === undefined) continue;
    if (!existsSync(opts[flag])) throw new UsageError(`--${flag}: there is no ${name} at ${opts[flag]}.`);
    args.push(`-${flag}`, resolve(opts[flag]));
  }
  findBinary(); // fails here, in plain words, when the engine is not installed
  let embedded = true;
  const server = await startServer({
    args,
    host: opts.host ?? '127.0.0.1',
    port,
    onLog: (line) => {
      if (/no frontend embedded/.test(line)) embedded = false;
      if (opts.verbose && line.trim() !== '') process.stderr.write(`${line}\n`);
    },
  });
  io.onInterrupt(server.stop);
  if (!opts.quiet) {
    io.print(embedded ? `Atlas Engine is running at ${server.url}` : `The engine's API is running at ${server.url} (this build has no web app in it)`);
    io.print('Press Ctrl+C to stop.');
  }
  const code = await server.exited;
  if (code) throw new Error(`The engine stopped with exit code ${code}.`);
}
