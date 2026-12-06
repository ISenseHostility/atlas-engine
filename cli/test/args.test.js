import assert from 'node:assert/strict';
import { test } from 'node:test';

import { parseArgs, parseBool, UsageError } from '../src/args.js';

const spec = {
  out: { type: 'value', short: 'o' },
  quiet: { type: 'flag', short: 'q' },
  bbox: { type: 'value' },
  atlas: { type: 'list' },
  zoom: { type: 'each' },
};

test('known options are read by their kind', () => {
  const { opts, extra, positionals } = parseArgs(['-o', 'dir', '--quiet', '--atlas', 'parchment, hex', '--atlas=ink', '--zoom', '1,2,300', '--zoom', 'Name,400'], spec);
  assert.deepEqual(opts, { out: 'dir', quiet: true, atlas: ['parchment', 'hex', 'ink'], zoom: ['1,2,300', 'Name,400'] });
  assert.deepEqual(extra, []);
  assert.deepEqual(positionals, []);
});

test('a known option takes the next word as its value, whatever it looks like', () => {
  assert.equal(parseArgs(['--bbox', '-30,-10,40,50'], spec).opts.bbox, '-30,-10,40,50');
  assert.equal(parseArgs(['--bbox=-30,-10,40,50'], spec).opts.bbox, '-30,-10,40,50');
  assert.equal(parseArgs(['-odir'], spec).opts.out, 'dir');
});

test('flags the program does not know are kept for the settings, in order', () => {
  const { extra } = parseArgs(['--seed', 'terra', '--land-pct=40', '--hold-sea-level', '--sea-level-shift', '-120', '--monthly-rain', '--out', 'x', '--no-ice-sea-level'], spec);
  assert.deepEqual(extra, [
    { flag: '--seed', name: 'seed', value: 'terra' },
    { flag: '--land-pct', name: 'land-pct', value: '40' },
    { flag: '--hold-sea-level', name: 'hold-sea-level', value: undefined },
    { flag: '--sea-level-shift', name: 'sea-level-shift', value: '-120' },
    { flag: '--monthly-rain', name: 'monthly-rain', value: undefined },
    { flag: '--no-ice-sea-level', name: 'no-ice-sea-level', value: undefined },
  ]);
});

test('an empty value is a value', () => {
  assert.deepEqual(parseArgs(['--seed='], spec).extra, [{ flag: '--seed', name: 'seed', value: '' }]);
  assert.deepEqual(parseArgs(['--seed', ''], spec).extra, [{ flag: '--seed', name: 'seed', value: '' }]);
});

test('a short letter may stand for a setting', () => {
  assert.deepEqual(parseArgs(['-s', 'terra'], spec, { s: 'seed' }).extra, [{ flag: '--seed', name: 'seed', value: 'terra' }]);
});

test('words that are no option are positionals, and -- ends the options', () => {
  assert.deepEqual(parseArgs(['one', '--quiet', '--', '--two'], spec).positionals, ['one', '--two']);
});

test('a switch may be told true or false', () => {
  assert.equal(parseArgs(['--quiet=false'], spec).opts.quiet, false);
  assert.throws(() => parseArgs(['--quiet=maybe'], spec), UsageError);
});

test('what cannot be read is a usage error', () => {
  assert.throws(() => parseArgs(['--out'], spec), /--out needs a value/);
  assert.throws(() => parseArgs(['-x'], spec), /Unknown option -x/);
  assert.throws(() => parseArgs(['--=3'], spec), UsageError);
});

test('parseBool', () => {
  for (const yes of ['1', 'true', 'YES', 'on']) assert.equal(parseBool(yes), true);
  for (const no of ['0', 'false', 'No', 'off']) assert.equal(parseBool(no), false);
  assert.equal(parseBool('2'), undefined);
});
