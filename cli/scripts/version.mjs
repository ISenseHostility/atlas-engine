// Run by "npm version <new>": the engines' packages are pinned to the very
// version of the tool, so the pins move with it.

import { readFileSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

import { packageName, TARGETS } from '../src/targets.js';

const file = join(dirname(fileURLToPath(import.meta.url)), '..', 'package.json');
const pkg = JSON.parse(readFileSync(file, 'utf8'));
pkg.optionalDependencies = Object.fromEntries(TARGETS.map((t) => [packageName(t), pkg.version]).sort());
writeFileSync(file, `${JSON.stringify(pkg, null, 2)}\n`);
console.log(`version: the engines are pinned to ${pkg.version}; build them again before a release`);
