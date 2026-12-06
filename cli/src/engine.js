// Where the engine comes from. It is the Go server of the web app: either one
// that already runs somewhere (--server), or the copy that ships with this
// package, started on a free port for as long as the command runs.

import { spawn } from 'node:child_process';
import { chmodSync, existsSync, statSync } from 'node:fs';
import { createRequire } from 'node:module';
import { dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

import { UsageError } from './args.js';
import { Client } from './client.js';
import { binaryName, PACKAGE, packageName, targetName, targetOf, TARGETS } from './targets.js';

const here = dirname(fileURLToPath(import.meta.url));
const require = createRequire(import.meta.url);

/**
 * Finds the engine for this machine: the one ATLAS_ENGINE_BINARY names, the
 * one npm installed beside this package, or the one built in a checkout of
 * the repository (npm run build).
 */
export function findBinary(env = process.env, platform = process.platform, arch = process.arch) {
  if (env.ATLAS_ENGINE_BINARY) {
    const path = resolve(env.ATLAS_ENGINE_BINARY);
    if (!existsSync(path)) throw new Error(`ATLAS_ENGINE_BINARY names ${path}, which does not exist.`);
    return path;
  }
  const target = targetOf(platform, arch);
  if (!target) {
    throw new Error(
      `Atlas Engine is not built for ${platform} ${arch}. It runs on: ${TARGETS.map((t) => t.label).join(', ')}. ` +
        'To use an engine that runs elsewhere, pass --server with its address.',
    );
  }
  const file = binaryName(platform);
  try {
    const path = join(dirname(require.resolve(`${packageName(target)}/package.json`)), 'bin', file);
    if (existsSync(path)) return path;
  } catch {
    // not installed: try the checkout
  }
  const built = join(here, '..', 'npm', targetName(target), 'bin', file);
  if (existsSync(built)) return built;
  throw new Error(
    `The engine for ${target.label} is not installed. It comes in the package ${packageName(target)}, which npm installs with ${PACKAGE} ` +
      'unless optional dependencies are switched off (--omit=optional, --no-optional): install again without that. ' +
      'In a checkout of the repository, run "npm run build" in cli/. Or pass --server with the address of an engine that is already running.',
  );
}

/** Makes sure a file may be run. A package published from Windows carries no such permission. */
function makeRunnable(path) {
  if (process.platform === 'win32') return;
  try {
    if ((statSync(path).mode & 0o111) === 0) chmodSync(path, 0o755);
  } catch {
    // the spawn will say what is wrong
  }
}

/**
 * Starts the engine and waits until it listens.
 * @param {object} o
 * @param {string[]} o.args  flags for the server, after the address
 * @param {string} [o.host]
 * @param {number} [o.port]  0 for any free port
 * @param {(line: string) => void} [o.onLog]  gets every line the server logs
 * @returns {Promise<{ url: string, child: import('node:child_process').ChildProcess, exited: Promise<number | null>, stop: () => Promise<void> }>}
 */
export function startServer({ args = [], host = '127.0.0.1', port = 0, onLog } = {}) {
  const binary = findBinary();
  makeRunnable(binary);
  return new Promise((resolveStart, reject) => {
    // The server stops when its standard input closes, so it never outlives
    // this process, whatever ends it.
    const child = spawn(binary, ['-addr', `${host}:${port}`, '-exit-with-stdin', ...args], {
      stdio: ['pipe', 'ignore', 'pipe'],
      windowsHide: true,
    });
    const tail = [];
    let started = false;
    let pending = '';
    const exited = new Promise((done) => child.once('exit', (code) => done(code)));
    const stop = async () => {
      if (child.exitCode !== null || child.signalCode !== null) return;
      child.stdin.end();
      child.kill();
      // Not waited on for ever, and the wait itself must not hold the program open.
      let timer;
      await Promise.race([exited, new Promise((r) => (timer = setTimeout(r, 2000)))]);
      clearTimeout(timer);
    };
    const onExit = () => child.kill();
    process.once('exit', onExit);
    const timer = setTimeout(() => {
      if (started) return;
      child.kill();
      reject(new Error(`The engine did not start within 30 seconds.\n${tail.join('\n')}`));
    }, 30000);

    child.stderr.setEncoding('utf8');
    child.stderr.on('data', (chunk) => {
      pending += chunk;
      const lines = pending.split(/\r?\n/);
      pending = lines.pop();
      for (const line of lines) {
        tail.push(line);
        if (tail.length > 12) tail.shift();
        onLog?.(line);
        const m = !started && /listening on (\S+)/.exec(line);
        if (m) {
          started = true;
          clearTimeout(timer);
          const at = m[1].slice(m[1].lastIndexOf(':') + 1);
          // A server asked to listen everywhere is reached on this machine.
          const reach = host === '0.0.0.0' || host === '::' || host === '' ? '127.0.0.1' : host;
          resolveStart({ url: `http://${reach.includes(':') ? `[${reach}]` : reach}:${at}`, child, exited, stop });
        }
      }
    });
    child.once('error', (err) => {
      clearTimeout(timer);
      reject(new Error(`Cannot start the engine at ${binary}: ${err.message}`));
    });
    child.once('exit', (code) => {
      clearTimeout(timer);
      process.removeListener('exit', onExit);
      if (!started) reject(new Error(`The engine stopped before it was ready (exit code ${code}).\n${tail.join('\n')}`.trim()));
    });
  });
}

/** Reads --server or ATLAS_ENGINE_SERVER into an address, or undefined for the engine of this package. */
export function serverAddress(opts, env = process.env) {
  let address = opts.server ?? env.ATLAS_ENGINE_SERVER;
  if (!address) return undefined;
  if (!/^https?:\/\//i.test(address)) address = `http://${address}`;
  try {
    const url = new URL(address);
    return url.origin + url.pathname.replace(/\/+$/, '');
  } catch {
    throw new UsageError(`--server takes the address of an engine, such as http://localhost:8080; got "${address}".`);
  }
}

/**
 * Gets an engine to talk to: the one at --server, or one started here.
 * @param {Record<string, any>} opts  the command line's options
 * @param {{ log?: (line: string) => void }} [o]
 * @returns {Promise<{ client: Client, local: boolean, close: () => Promise<void> }>}
 */
export async function openEngine(opts, o = {}) {
  const address = serverAddress(opts);
  if (address) {
    for (const flag of ['habitability', 'cache-mb']) {
      if (opts[flag] !== undefined) {
        throw new UsageError(`--${flag} is a setting of the engine this command starts; it cannot be given to one that already runs at --server.`);
      }
    }
    const client = new Client(address);
    await client.json('/api/health');
    return { client, local: false, close: async () => {} };
  }
  const args = [
    // An opened .world file is sent whole, and it is large.
    '-max-upload-mb', '4096',
  ];
  if (opts['cache-mb'] !== undefined) {
    const mb = Number(opts['cache-mb']);
    if (!Number.isInteger(mb) || mb < 64) throw new UsageError(`--cache-mb takes a whole number of MB, 64 or more; got "${opts['cache-mb']}".`);
    args.push('-cache-mb', String(mb));
  }
  if (opts.habitability !== undefined) {
    if (!existsSync(opts.habitability)) throw new UsageError(`--habitability: there is no file ${opts.habitability}.`);
    args.push('-habitability', resolve(opts.habitability));
  }
  const server = await startServer({ args, onLog: o.log });
  return { client: new Client(server.url), local: true, close: server.stop };
}
