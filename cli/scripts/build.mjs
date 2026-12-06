// Builds what the npm packages carry: the engine (the Go server with the web
// app inside it) for each platform, each in a package of its own under npm/.
//
//   node scripts/build.mjs                  this machine's platform only
//   node scripts/build.mjs --all            every platform, for a release
//   node scripts/build.mjs --targets linux-x64,darwin-arm64
//   node scripts/build.mjs --skip-frontend  use the web app as it was last built
//
// Needs Go (set GO to its path when it is not on PATH) and, for the web app, npm.

import { spawnSync } from 'node:child_process';
import { chmodSync, copyFileSync, existsSync, mkdirSync, readFileSync, rmSync, statSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

import { binaryName, PACKAGE, packageName, targetName, targetOf, TARGETS } from '../src/targets.js';

const cli = join(dirname(fileURLToPath(import.meta.url)), '..');
const repo = join(cli, '..');
const backend = join(repo, 'backend');
const frontend = join(repo, 'frontend');
const dist = join(backend, 'internal', 'web', 'dist');
const pkg = JSON.parse(readFileSync(join(cli, 'package.json'), 'utf8'));

const args = process.argv.slice(2);
const has = (flag) => args.includes(flag);
const valueOf = (flag) => (args.includes(flag) ? args[args.indexOf(flag) + 1] : undefined);

function fail(message) {
  console.error(`build: ${message}`);
  process.exit(1);
}

function run(command, commandArgs, options) {
  // npm is a .cmd file on Windows, which only a shell can start.
  const shell = process.platform === 'win32' && command === 'npm';
  const r = spawnSync(command, commandArgs, { stdio: 'inherit', shell, ...options });
  if (r.error) fail(`cannot run ${command}: ${r.error.message}`);
  if (r.status !== 0) fail(`${command} ${commandArgs.join(' ')} failed`);
}

let targets;
if (has('--all')) {
  targets = TARGETS;
} else if (valueOf('--targets')) {
  targets = valueOf('--targets').split(',').map((name) => {
    const t = TARGETS.find((x) => targetName(x) === name.trim());
    if (!t) fail(`there is no target "${name}". The targets are: ${TARGETS.map(targetName).join(', ')}`);
    return t;
  });
} else {
  const own = targetOf(process.platform, process.arch);
  if (!own) fail(`the engine is not built for ${process.platform} ${process.arch}; name the targets with --targets`);
  targets = [own];
}

// 1. The web app. Vite writes it into the backend, where the build embeds it.
if (has('--skip-frontend')) {
  if (!existsSync(join(dist, 'index.html'))) fail('the web app has not been built yet: run again without --skip-frontend');
  console.log('build: using the web app as it was last built');
} else {
  if (!existsSync(join(frontend, 'node_modules'))) run('npm', ['ci'], { cwd: frontend });
  run('npm', ['run', 'build'], { cwd: frontend });
}

// 2. The engine, and a package around it, for each target.
const go = process.env.GO || 'go';
for (const t of targets) {
  const dir = join(cli, 'npm', targetName(t));
  rmSync(dir, { recursive: true, force: true });
  mkdirSync(join(dir, 'bin'), { recursive: true });
  const out = join(dir, 'bin', binaryName(t.platform));
  console.log(`build: ${t.label}`);
  run(go, ['build', '-tags', 'embed', '-trimpath', '-ldflags', '-s -w', '-o', out, './cmd/server'], {
    cwd: backend,
    env: { ...process.env, GOOS: t.goos, GOARCH: t.goarch, CGO_ENABLED: '0' },
  });
  if (process.platform !== 'win32') chmodSync(out, 0o755);

  const manifest = {
    name: packageName(t),
    version: pkg.version,
    description: `The Atlas Engine for ${t.label}: the program ${PACKAGE} runs. Install ${PACKAGE} instead of this.`,
    license: pkg.license,
    author: pkg.author,
    homepage: pkg.homepage,
    repository: pkg.repository,
    bugs: pkg.bugs,
    os: [t.platform],
    cpu: [t.arch],
    files: ['bin'],
    // Naming the engine as the package's program makes npm mark it as one it
    // may run when it installs it, also when the package was packed on
    // Windows, which keeps no such mark on a file.
    bin: { 'atlas-engine-server': `bin/${binaryName(t.platform)}` },
    // Yarn's zip store cannot run a program from inside an archive.
    preferUnplugged: true,
  };
  writeFileSync(join(dir, 'package.json'), `${JSON.stringify(manifest, null, 2)}\n`);
  writeFileSync(
    join(dir, 'README.md'),
    `# ${packageName(t)}\n\nThe Atlas Engine for ${t.label}. It is the engine [\`${PACKAGE}\`](https://www.npmjs.com/package/${PACKAGE}) runs, ` +
      `and npm installs it with that package on the machines it fits. There is nothing to use here on its own:\n\n` +
      `\`\`\`sh\nnpm install -g ${PACKAGE}\n\`\`\`\n`,
  );
  copyFileSync(join(repo, 'LICENSE'), join(dir, 'LICENSE'));
  console.log(`build: ${packageName(t)}@${pkg.version}, ${(statSync(out).size / 1e6).toFixed(1)} MB`);
}
