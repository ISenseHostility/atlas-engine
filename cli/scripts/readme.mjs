// Writes the table of settings into README.md, between its two marks, from
// what the engine itself says its settings are. Run it after a setting was
// added or changed (the tests fail until it is):
//
//   node scripts/readme.mjs

import { execFileSync } from 'node:child_process';
import { readFileSync, writeFileSync } from 'node:fs';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';

const cli = join(dirname(fileURLToPath(import.meta.url)), '..');
export const START = '<!-- settings:start (written by scripts/readme.mjs) -->';
export const END = '<!-- settings:end -->';

/** The README with the table put between its marks. */
export function withSettings(readme, table) {
  const a = readme.indexOf(START);
  const b = readme.indexOf(END);
  if (a < 0 || b < a) throw new Error('README.md has lost the marks the table of settings goes between');
  return `${readme.slice(0, a + START.length)}\n${table.trim()}\n${readme.slice(b)}`;
}

if (process.argv[1] === fileURLToPath(import.meta.url)) {
  const table = execFileSync(process.execPath, [join(cli, 'bin', 'atlas-engine.js'), 'settings', '--markdown'], { encoding: 'utf8' });
  const file = join(cli, 'README.md');
  writeFileSync(file, withSettings(readFileSync(file, 'utf8'), table));
  console.log(`readme: ${table.trim().split('\n').length - 2} settings written into README.md`);
}
