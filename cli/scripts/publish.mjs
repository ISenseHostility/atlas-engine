// Publishes a release to npm: the engine's package for each platform first,
// then the tool that depends on them, so the tool is never on npm before the
// engines it needs.
//
//   node scripts/build.mjs --all       build every platform first
//   node scripts/publish.mjs --dry-run show what would be published
//   node scripts/publish.mjs           publish
//
// Whatever else is given goes to "npm publish" as it is: --tag next,
// --otp 123456, --provenance. A package whose version is already on npm is
// left alone, so a release that broke off half way can be run again.

import { spawnSync } from 'node:child_process';
import { existsSync, readFileSync, statSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

import { binaryName, packageName, targetName, TARGETS } from '../src/targets.js';

const cli = join(dirname(fileURLToPath(import.meta.url)), '..');
const pkg = JSON.parse(readFileSync(join(cli, 'package.json'), 'utf8'));
const passed = process.argv.slice(2);
const dryRun = passed.includes('--dry-run');
const shell = process.platform === 'win32'; // npm is a .cmd file there

function fail(message) {
  console.error(`publish: ${message}`);
  process.exit(1);
}

// 1. Everything has to be there, and of one version, before anything goes out.
const packages = [];
for (const t of TARGETS) {
  const dir = join(cli, 'npm', targetName(t));
  const binary = join(dir, 'bin', binaryName(t.platform));
  if (!existsSync(binary)) fail(`the engine for ${t.label} is not built: run "node scripts/build.mjs --all" first`);
  if (statSync(binary).size < 1 << 20) fail(`${binary} is too small to be the engine`);
  const manifest = JSON.parse(readFileSync(join(dir, 'package.json'), 'utf8'));
  if (manifest.name !== packageName(t) || manifest.version !== pkg.version) {
    fail(`${dir} holds ${manifest.name}@${manifest.version}, not ${packageName(t)}@${pkg.version}: build again`);
  }
  if (pkg.optionalDependencies?.[packageName(t)] !== pkg.version) {
    fail(`package.json must list ${packageName(t)} under optionalDependencies at ${pkg.version}`);
  }
  packages.push({ name: manifest.name, dir });
}
packages.push({ name: pkg.name, dir: cli });

// 2. Publish, the engines first.
for (const p of packages) {
  const seen = spawnSync('npm', ['view', `${p.name}@${pkg.version}`, 'version'], { encoding: 'utf8', shell });
  if (seen.status === 0 && seen.stdout.trim() === pkg.version) {
    console.log(`publish: ${p.name}@${pkg.version} is on npm already`);
    continue;
  }
  console.log(`publish: ${p.name}@${pkg.version}${dryRun ? ' (dry run)' : ''}`);
  const r = spawnSync('npm', ['publish', '--access', 'public', ...passed], { cwd: p.dir, stdio: 'inherit', shell });
  if (r.status !== 0) fail(`npm publish failed for ${p.name}; nothing after it was published`);
}
console.log(dryRun ? 'publish: dry run done, nothing was published' : `publish: ${pkg.name}@${pkg.version} is out`);
