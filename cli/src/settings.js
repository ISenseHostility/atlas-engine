// The world's settings. The engine says what they are (GET /api/schema, the
// same list the web app builds its panels from), and every one becomes a
// flag: landPct is --land-pct. Nothing here names a setting, so the command
// line can never fall behind the engine it talks to.

import { readFileSync } from 'node:fs';
import { parseBool, UsageError } from './args.js';

/**
 * @typedef {object} ParamSpec
 * @property {string} key
 * @property {string} label
 * @property {string} stage
 * @property {'text' | 'int' | 'number' | 'bool'} kind
 * @property {number} min
 * @property {number} max
 * @property {number} step
 * @property {string | number} default
 * @property {boolean} [advanced]
 * @property {boolean} [hidden]
 * @property {string} [hint]
 *
 * @typedef {{ id: string, name: string, about: string, params: Record<string, string | number> }} Preset
 * @typedef {{ params: ParamSpec[], defaults: Record<string, any>, presets?: Preset[], stages: string[], final: string, engine: string, arch: string }} Schema
 */

/** landPct → --land-pct. */
export const flagOf = (key) => `--${key.replace(/[A-Z]/g, (c) => `-${c.toLowerCase()}`)}`;

/** How a flag and a key are compared: --land-pct, --landPct and --landpct are one flag. */
const fold = (name) => name.replace(/-/g, '').toLowerCase();

/** The setting a flag's name means, if any. */
export function findSpec(schema, name) {
  const want = fold(name);
  return schema.params.find((s) => fold(s.key) === want);
}

/** How many letters must change to turn one word into another. */
function distance(a, b) {
  const row = Array.from({ length: b.length + 1 }, (_, j) => j);
  for (let i = 1; i <= a.length; i++) {
    let prev = row[0];
    row[0] = i;
    for (let j = 1; j <= b.length; j++) {
      const keep = row[j];
      row[j] = Math.min(row[j] + 1, row[j - 1] + 1, prev + (a[i - 1] === b[j - 1] ? 0 : 1));
      prev = keep;
    }
  }
  return row[b.length];
}

/** The flag nearest to a name nobody knows, for "did you mean". */
export function nearestFlag(name, flags) {
  const want = fold(name);
  let best;
  let bestDistance = Infinity;
  for (const flag of flags) {
    const d = distance(want, fold(flag.replace(/^--/, '')));
    if (d < bestDistance) [best, bestDistance] = [flag, d];
  }
  return bestDistance <= Math.max(2, Math.floor(want.length / 3)) ? best : undefined;
}

const trimNumber = (v) => String(Number(v.toFixed(6)));

/** A setting's range in words: "5 to 95". */
export const rangeOf = (spec) => `${trimNumber(spec.min)} to ${trimNumber(spec.max)}`;

/**
 * Reads one setting's value as it was typed. Throws a UsageError that says
 * what the setting takes when the value is not that.
 * @param {ParamSpec} spec
 * @param {string | undefined} text  undefined for a flag given without a value
 * @param {string} flag  as the user wrote it, for the message
 * @param {(path: string) => string} [readFile]
 */
export function parseValue(spec, text, flag, readFile = (path) => readFileSync(path, 'utf8')) {
  if (spec.kind === 'bool') {
    if (text === undefined) return 1;
    const b = parseBool(text);
    if (b === undefined) throw new UsageError(`${flag} is a switch: leave the value out to turn it on, or give true or false.`);
    return b ? 1 : 0;
  }
  if (text === undefined) throw new UsageError(`${flag} needs a value${spec.kind === 'text' ? '' : `: a number from ${rangeOf(spec)}`}.`);
  if (spec.kind === 'text') {
    // The long settings the web app writes by hand (the edits, the notes, a
    // sketch) are easier kept in a file: --edits @edits.json.
    if (spec.hidden && text.startsWith('@')) {
      try {
        return readFile(text.slice(1)).trim();
      } catch (err) {
        throw new UsageError(`${flag}: cannot read ${text.slice(1)}: ${err.message}`);
      }
    }
    return text;
  }
  const whole = spec.kind === 'int';
  const v = Number(text);
  if (text.trim() === '' || !Number.isFinite(v) || (whole && !Number.isInteger(v))) {
    throw new UsageError(`${flag} takes a ${whole ? 'whole ' : ''}number from ${rangeOf(spec)}; got "${text}".`);
  }
  if (v < spec.min || v > spec.max) {
    throw new UsageError(`${flag} takes a ${whole ? 'whole ' : ''}number from ${rangeOf(spec)}; got ${text}.`);
  }
  return v;
}

/**
 * Turns the flags the program did not know into settings.
 * @param {Schema} schema
 * @param {import('./args.js').Extra[]} extra
 * @param {string[]} ownFlags  the program's own flags, for "did you mean"
 * @returns {Record<string, string | number>}
 */
export function resolveSettings(schema, extra, ownFlags = []) {
  const values = {};
  for (const e of extra) {
    let spec = findSpec(schema, e.name);
    let text = e.value;
    if (!spec && /^no-/i.test(e.name)) {
      // --no-hold-sea-level turns a switch off.
      const off = findSpec(schema, e.name.slice(3));
      if (off && off.kind === 'bool') {
        if (e.value !== undefined) throw new UsageError(`${e.flag} turns a switch off and takes no value.`);
        spec = off;
        text = 'false';
      }
    }
    if (!spec) {
      const near = nearestFlag(e.name, [...schema.params.map((s) => flagOf(s.key)), ...ownFlags]);
      throw new UsageError(
        `Unknown option ${e.flag}.${near ? ` Did you mean ${near}?` : ''} "atlas-engine settings" lists every setting of a world, and "atlas-engine help" the other options.`,
      );
    }
    values[spec.key] = parseValue(spec, text, e.flag);
  }
  return values;
}

/** The preset a word means: its id, or its name as the web app's menu has it. */
export function findPreset(schema, word) {
  const presets = schema.presets ?? [];
  const want = fold(word.replace(/\s+/g, ''));
  const preset = presets.find((p) => fold(p.id) === want || fold(p.name.replace(/\s+/g, '')) === want);
  if (!preset) {
    throw new UsageError(`There is no preset "${word}". The presets are: ${presets.map((p) => p.id).join(', ')}.`);
  }
  return preset;
}

/**
 * Reads the settings a link to a world carries: the web app writes the recipe
 * into the address (/?seed=vesper&landPct=40, or after a # in older links).
 * Takes the whole address or just the part after the question mark. What is
 * not a setting, or does not read as one, is left out, as the server does.
 * @param {Schema} schema
 * @param {string} link
 * @returns {Record<string, string | number>}
 */
export function settingsFromLink(schema, link) {
  let query = link.trim();
  try {
    const url = new URL(query);
    const named = (text) => schema.params.some((s) => new URLSearchParams(text).has(s.key));
    query = named(url.search) || url.hash.length < 2 ? url.search : url.hash;
  } catch {
    // Not a whole address: the query on its own.
  }
  const q = new URLSearchParams(query.replace(/^[?#]/, ''));
  const values = {};
  for (const spec of schema.params) {
    if (!q.has(spec.key)) continue;
    const text = q.get(spec.key);
    if (spec.kind === 'text') {
      values[spec.key] = text;
      continue;
    }
    const v = Number.parseFloat(text);
    if (!Number.isFinite(v)) continue;
    const whole = spec.kind !== 'number';
    values[spec.key] = Math.min(spec.max, Math.max(spec.min, whole ? Math.round(v) : v));
  }
  return values;
}

/** The settings of a recipe that are not at their default, in the schema's order. */
export function changedSettings(schema, params) {
  const changed = {};
  for (const spec of schema.params) {
    if (params[spec.key] !== undefined && params[spec.key] !== schema.defaults[spec.key]) changed[spec.key] = params[spec.key];
  }
  return changed;
}

const stageTitle = (stage) => stage.charAt(0).toUpperCase() + stage.slice(1);

/** What a setting takes, for the listing: "5 to 95" or "on or off". */
function takes(spec) {
  if (spec.kind === 'bool') return 'on or off';
  if (spec.kind === 'text') return 'text';
  return `${rangeOf(spec)}${spec.kind === 'int' ? ', whole' : ''}`;
}

function defaultOf(spec) {
  if (spec.kind === 'bool') return spec.default ? 'on' : 'off';
  if (spec.kind === 'text') return spec.default === '' ? 'none' : String(spec.default);
  return trimNumber(Number(spec.default));
}

/** The settings grouped as the pipeline runs them: [stage, its settings]. Settings no stage reads come last. */
export function settingsByStage(schema) {
  const groups = new Map();
  for (const stage of schema.stages) groups.set(stage, []);
  for (const spec of schema.params) {
    if (!groups.has(spec.stage)) groups.set(spec.stage, []);
    groups.get(spec.stage).push(spec);
  }
  return [...groups].filter(([, specs]) => specs.length > 0);
}

/**
 * Every setting as lines of text, for the terminal.
 * @param {Schema} schema
 * @param {{ stage?: string, hints?: boolean }} [o]
 */
export function settingsText(schema, o = {}) {
  let groups = settingsByStage(schema);
  if (o.stage) {
    const want = fold(o.stage);
    groups = groups.filter(([stage]) => fold(stage) === want);
    if (groups.length === 0) {
      throw new UsageError(`No settings belong to a stage "${o.stage}". The stages with settings are: ${settingsByStage(schema).map(([s]) => s).join(', ')}.`);
    }
  }
  const rows = groups.flatMap(([, specs]) => specs);
  const flagWidth = Math.max(...rows.map((s) => flagOf(s.key).length));
  const labelWidth = Math.max(...rows.map((s) => s.label.length));
  const lines = [];
  for (const [stage, specs] of groups) {
    const reads = schema.stages.includes(stage) ? '' : '  (kept with the recipe; no stage reads it)';
    lines.push(`${stageTitle(stage)}${reads}`);
    for (const s of specs) {
      const marks = [s.advanced ? 'advanced' : '', s.hidden ? 'written by the web app; @file reads it from a file' : ''].filter(Boolean).join('; ');
      lines.push(`  ${flagOf(s.key).padEnd(flagWidth)}  ${s.label.padEnd(labelWidth)}  ${takes(s)}, default ${defaultOf(s)}${marks ? `  (${marks})` : ''}`);
      if (o.hints && s.hint) lines.push(`  ${' '.repeat(flagWidth)}  ${s.hint}`);
    }
    lines.push('');
  }
  lines.pop();
  return lines.join('\n');
}

/** Every setting as a Markdown table, for a README. */
export function settingsMarkdown(schema) {
  const cell = (text) => String(text).replace(/\|/g, '\\|');
  const lines = ['| Flag | Setting | Stage | Takes | Default | |', '| --- | --- | --- | --- | --- | --- |'];
  for (const [stage, specs] of settingsByStage(schema)) {
    for (const s of specs) {
      // A hint is a phrase without a full stop; it gets one where more follows.
      const hint = s.hint ? `${s.hint[0].toUpperCase()}${s.hint.slice(1)}${/[.!?]$/.test(s.hint) ? '' : '.'}` : '';
      const about = [hint, s.advanced ? 'Advanced.' : '', s.hidden ? 'Written by the web app; `@file` reads it from a file.' : ''].filter(Boolean).join(' ');
      lines.push(`| \`${flagOf(s.key)}\` | ${cell(s.label)} | ${stage} | ${takes(s)} | ${cell(defaultOf(s))} | ${cell(about)} |`);
    }
  }
  return lines.join('\n');
}
