import assert from 'node:assert/strict';
import { test } from 'node:test';

import { parseArgs, UsageError } from '../src/args.js';
import { changedSettings, findPreset, flagOf, resolveSettings, settingsFromLink, settingsMarkdown, settingsText } from '../src/settings.js';

// A schema of the engine's shape, cut down to one setting of each kind.
const schema = {
  stages: ['supercontinent', 'climate', 'erosion', 'countries'],
  final: 'countries',
  params: [
    { key: 'seed', label: 'Seed', stage: 'supercontinent', kind: 'text', min: 0, max: 0, step: 0, default: 'terra' },
    { key: 'landPct', label: 'Land %', stage: 'supercontinent', kind: 'number', min: 5, max: 95, step: 1, default: 29 },
    { key: 'holdSeaLevel', label: 'Land % at the start only', stage: 'supercontinent', kind: 'bool', min: 0, max: 1, step: 1, default: 0, hint: 'holds the sea level' },
    { key: 'axialTilt', label: 'Axial tilt (°)', stage: 'climate', kind: 'number', min: 0, max: 60, step: 0.5, default: 23.5 },
    { key: 'seaLevelShift', label: 'Sea level change (m)', stage: 'erosion', kind: 'number', min: -300, max: 300, step: 5, default: 0 },
    { key: 'countryCount', label: 'Countries', stage: 'countries', kind: 'int', min: 2, max: 250, step: 1, default: 40, advanced: true },
    { key: 'edits', label: 'Edits', stage: 'countries', kind: 'text', min: 0, max: 0, step: 0, default: '', hidden: true },
    { key: 'notes', label: 'Notes', stage: 'notes', kind: 'text', min: 0, max: 0, step: 0, default: '', hidden: true },
  ],
  defaults: { seed: 'terra', landPct: 29, holdSeaLevel: 0, axialTilt: 23.5, seaLevelShift: 0, countryCount: 40, edits: '', notes: '' },
  presets: [
    { id: 'earth', name: 'Earth-like', about: 'The defaults.', params: {} },
    { id: 'water', name: 'Water world', about: 'Little land.', params: { landPct: 8, countryCount: 14 } },
  ],
};

const settingsOf = (...argv) => resolveSettings(schema, parseArgs(argv, {}).extra, ['--out']);

test('a key becomes a flag', () => {
  assert.equal(flagOf('landPct'), '--land-pct');
  assert.equal(flagOf('seed'), '--seed');
  assert.equal(flagOf('seaLevelShift'), '--sea-level-shift');
});

test('settings are read by their kind', () => {
  assert.deepEqual(settingsOf('--seed', 'vesper', '--land-pct', '40.5', '--country-count=60', '--sea-level-shift', '-120'), {
    seed: 'vesper',
    landPct: 40.5,
    countryCount: 60,
    seaLevelShift: -120,
  });
});

test('a flag is the same flag however it is written', () => {
  assert.deepEqual(settingsOf('--landPct', '40'), { landPct: 40 });
  assert.deepEqual(settingsOf('--landpct', '40'), { landPct: 40 });
  assert.deepEqual(settingsOf('--Land-Pct', '40'), { landPct: 40 });
});

test('a switch is on without a value, and off with --no-', () => {
  assert.deepEqual(settingsOf('--hold-sea-level'), { holdSeaLevel: 1 });
  assert.deepEqual(settingsOf('--hold-sea-level', 'false'), { holdSeaLevel: 0 });
  assert.deepEqual(settingsOf('--hold-sea-level=yes'), { holdSeaLevel: 1 });
  assert.deepEqual(settingsOf('--no-hold-sea-level'), { holdSeaLevel: 0 });
  assert.throws(() => settingsOf('--hold-sea-level', 'perhaps'), /is a switch/);
  assert.throws(() => settingsOf('--no-land-pct'), /Unknown option --no-land-pct/);
});

test('the last of a setting given twice counts', () => {
  assert.deepEqual(settingsOf('--land-pct', '40', '--land-pct', '50'), { landPct: 50 });
});

test('a value out of range or of the wrong kind says what the setting takes', () => {
  assert.throws(() => settingsOf('--land-pct', '120'), /--land-pct takes a number from 5 to 95; got 120\./);
  assert.throws(() => settingsOf('--land-pct', 'much'), /--land-pct takes a number from 5 to 95; got "much"\./);
  assert.throws(() => settingsOf('--country-count', '40.5'), /--country-count takes a whole number from 2 to 250/);
  assert.throws(() => settingsOf('--land-pct'), /--land-pct needs a value: a number from 5 to 95/);
  assert.throws(() => settingsOf('--land-pct', ''), UsageError);
});

test('an unknown flag names the nearest one', () => {
  assert.throws(() => settingsOf('--lnad-pct', '40'), /Unknown option --lnad-pct\. Did you mean --land-pct\?/);
  assert.throws(() => settingsOf('--ot', 'x'), /Did you mean --out\?/);
  assert.throws(() => settingsOf('--zzzzzzzzzz'), (err) => err instanceof UsageError && !/Did you mean/.test(err.message));
});

test('a setting the web app writes can come from a file', () => {
  const read = (path) => (path === 'edits.json' ? ' {"names":{}}\n' : '');
  const spec = schema.params.find((s) => s.key === 'edits');
  const seed = schema.params.find((s) => s.key === 'seed');
  // parseValue is what resolveSettings calls; here with a reader that needs no disk.
  return import('../src/settings.js').then(({ parseValue }) => {
    assert.equal(parseValue(spec, '@edits.json', '--edits', read), '{"names":{}}');
    assert.equal(parseValue(spec, '{"names":{}}', '--edits', read), '{"names":{}}');
    // A seed is whatever was typed, an @ too.
    assert.equal(parseValue(seed, '@home', '--seed', read), '@home');
  });
});

test('presets go by id or by name', () => {
  assert.equal(findPreset(schema, 'water').id, 'water');
  assert.equal(findPreset(schema, 'Water World').id, 'water');
  assert.equal(findPreset(schema, 'earth-like').id, 'earth');
  assert.throws(() => findPreset(schema, 'lava'), /no preset "lava".*earth, water/);
});

test('a link carries its recipe in the address', () => {
  assert.deepEqual(settingsFromLink(schema, 'https://planet.example/?seed=vesper&landPct=40&utm_source=chat'), { seed: 'vesper', landPct: 40 });
  assert.deepEqual(settingsFromLink(schema, 'seed=a%20b&countryCount=60.4'), { seed: 'a b', countryCount: 60 });
  assert.deepEqual(settingsFromLink(schema, '?holdSeaLevel=1&axialTilt=nonsense'), { holdSeaLevel: 1 });
  // Older links keep the recipe after a #.
  assert.deepEqual(settingsFromLink(schema, 'https://planet.example/#seed=old&landPct=12'), { seed: 'old', landPct: 12 });
  // Out of range is brought into range, as the server does.
  assert.deepEqual(settingsFromLink(schema, 'landPct=400'), { landPct: 95 });
});

test('the settings that differ from the defaults', () => {
  assert.deepEqual(changedSettings(schema, { ...schema.defaults, landPct: 40, importId: 'abc' }), { landPct: 40 });
});

test('the listing has every setting under its stage', () => {
  const text = settingsText(schema, { hints: true });
  for (const s of schema.params) assert.ok(text.includes(flagOf(s.key)), flagOf(s.key));
  assert.match(text, /^Supercontinent\n {2}--seed/m);
  assert.match(text, /--land-pct +Land % +5 to 95, default 29/);
  assert.match(text, /--hold-sea-level +Land % at the start only +on or off, default off\n +holds the sea level/);
  assert.match(text, /--country-count +Countries +2 to 250, whole, default 40 +\(advanced\)/);
  assert.match(text, /Notes {2}\(kept with the recipe; no stage reads it\)/);
  assert.ok(!settingsText(schema, { stage: 'climate' }).includes('--seed'));
  assert.throws(() => settingsText(schema, { stage: 'weather' }), /No settings belong to a stage "weather"/);
  const md = settingsMarkdown(schema);
  assert.equal(md.split('\n').length, schema.params.length + 2);
});
