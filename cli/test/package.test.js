// The package as npm will see it: what it says of itself has to agree with
// the list of platforms the engine is built for, or a release ships a tool
// that cannot find its engine.

import assert from 'node:assert/strict';
import { existsSync, readFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { test } from 'node:test';
import { fileURLToPath } from 'node:url';

import { findBinary } from '../src/engine.js';
import { ALIASES, COMMANDS, HELP, OPTIONS } from '../src/options.js';
import { binaryName, PACKAGE, packageName, targetName, targetOf, TARGETS } from '../src/targets.js';

const root = join(dirname(fileURLToPath(import.meta.url)), '..');
const pkg = JSON.parse(readFileSync(join(root, 'package.json'), 'utf8'));

test('the package is named as the program expects', () => {
  assert.equal(pkg.name, PACKAGE);
  assert.equal(pkg.type, 'module');
  assert.ok(existsSync(join(root, pkg.bin['atlas-engine'])));
  assert.match(readFileSync(join(root, pkg.bin['atlas-engine']), 'utf8'), /^#!\/usr\/bin\/env node\n/);
});

test('every platform package is an optional dependency at this very version', () => {
  const want = Object.fromEntries(TARGETS.map((t) => [packageName(t), pkg.version]).sort());
  assert.deepEqual(pkg.optionalDependencies, want);
  assert.equal(pkg.dependencies, undefined, 'the tool itself needs nothing but Node');
});

test('the files that are published are the ones the program runs', () => {
  assert.deepEqual(pkg.files, ['bin', 'src']);
  for (const file of ['README.md', 'LICENSE']) assert.ok(existsSync(join(root, file)), `${file} is published with the package`);
});

test('targets are told apart and named as Node names them', () => {
  assert.equal(new Set(TARGETS.map(targetName)).size, TARGETS.length);
  assert.equal(targetOf('linux', 'x64').goarch, 'amd64');
  assert.equal(targetOf('win32', 'arm64').goos, 'windows');
  assert.equal(targetOf('sunos', 'x64'), undefined);
  assert.equal(binaryName('win32'), 'atlas-engine-server.exe');
  assert.equal(binaryName('linux'), 'atlas-engine-server');
});

test('a platform without an engine is told what to do', () => {
  assert.throws(() => findBinary({}, 'sunos', 'x64'), /not built for sunos x64.*--server/s);
  assert.throws(() => findBinary({ ATLAS_ENGINE_BINARY: join(root, 'no-such-file') }), /ATLAS_ENGINE_BINARY names .* which does not exist/);
});

test('every command has its options and its help', () => {
  for (const [name] of COMMANDS) {
    assert.ok(OPTIONS[name], `options of ${name}`);
    assert.ok(HELP[name], `help of ${name}`);
  }
  // Help names every option of a command, so none is there unannounced.
  for (const name of ['generate', 'explore', 'settings', 'serve']) {
    for (const option of Object.keys(OPTIONS[name])) {
      if (['help', 'version'].includes(option)) continue;
      assert.ok(HELP[name].includes(`--${option}`), `help of ${name} leaves out --${option}`);
    }
  }
  assert.deepEqual(ALIASES, { s: 'seed' });
});
