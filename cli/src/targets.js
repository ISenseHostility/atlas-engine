// The platforms the engine is built for. The build script, the publish script
// and the program itself all read this one list, so a platform added here is
// built, published and found.

/** The npm package of the command-line tool. */
export const PACKAGE = 'atlas-engine-cli';

/**
 * @typedef {object} Target
 * @property {string} platform  process.platform of the machine it runs on
 * @property {string} arch      process.arch of that machine
 * @property {string} goos      what Go calls the platform
 * @property {string} goarch    what Go calls the processor
 * @property {string} label     the platform in words
 */

/** @type {Target[]} */
export const TARGETS = [
  { platform: 'linux', arch: 'x64', goos: 'linux', goarch: 'amd64', label: 'Linux x64' },
  { platform: 'linux', arch: 'arm64', goos: 'linux', goarch: 'arm64', label: 'Linux arm64' },
  { platform: 'darwin', arch: 'x64', goos: 'darwin', goarch: 'amd64', label: 'macOS x64 (Intel)' },
  { platform: 'darwin', arch: 'arm64', goos: 'darwin', goarch: 'arm64', label: 'macOS arm64 (Apple silicon)' },
  { platform: 'win32', arch: 'x64', goos: 'windows', goarch: 'amd64', label: 'Windows x64' },
  { platform: 'win32', arch: 'arm64', goos: 'windows', goarch: 'arm64', label: 'Windows arm64' },
];

/** "linux-x64": the name of a target's folder under npm/, and the end of its package's name. */
export const targetName = (t) => `${t.platform}-${t.arch}`;

/** The npm package that carries the engine for one target. */
export const packageName = (t) => `${PACKAGE}-${targetName(t)}`;

/** The engine's file name on a platform. */
export const binaryName = (platform) => (platform === 'win32' ? 'atlas-engine-server.exe' : 'atlas-engine-server');

/** The target of a platform and processor, if the engine is built for it. */
export const targetOf = (platform, arch) => TARGETS.find((t) => t.platform === platform && t.arch === arch);
