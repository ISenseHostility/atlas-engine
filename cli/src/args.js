// Reads the command line. The program knows its own options ahead of time;
// the world's settings it only learns from the engine, so every other --flag
// is kept as it was written and matched against the settings later.

/** Thrown for a command line that cannot be understood. The program exits with 2. */
export class UsageError extends Error {}

/**
 * @typedef {'flag' | 'value' | 'list' | 'each'} OptionType
 *   flag: on when given (--x, or --x=false to say off)
 *   value: takes one value; the last one given counts
 *   list: takes values separated by commas, and may be given more than once
 *   each: may be given more than once; every value is kept whole
 * @typedef {{ type: OptionType, short?: string }} OptionSpec
 * @typedef {{ flag: string, name: string, value: string | undefined }} Extra
 */

const TRUE = new Set(['1', 'true', 'yes', 'on']);
const FALSE = new Set(['0', 'false', 'no', 'off']);

/** Reads yes or no out of a word, or undefined when it is neither. */
export function parseBool(text) {
  const t = String(text).trim().toLowerCase();
  if (TRUE.has(t)) return true;
  if (FALSE.has(t)) return false;
  return undefined;
}

/** Whether a word after a flag we do not know can be its value: anything but another flag. -12 and -.5 are numbers, not flags. */
const looksLikeValue = (token) => !token.startsWith('-') || /^-(\d|\.\d)/.test(token) || token === '-';

/**
 * Splits a command line into the options the program knows, the flags it does
 * not (in the order they were written), and the words that are neither.
 *
 * @param {string[]} argv
 * @param {Record<string, OptionSpec>} spec  options by their long name, without the dashes
 * @param {Record<string, string>} [aliases]  short letters that stand for a flag the spec does not hold, such as s for seed
 * @returns {{ opts: Record<string, any>, extra: Extra[], positionals: string[] }}
 */
export function parseArgs(argv, spec, aliases = {}) {
  const opts = {};
  /** @type {Extra[]} */
  const extra = [];
  const positionals = [];
  const shorts = {};
  for (const [name, o] of Object.entries(spec)) if (o.short) shorts[o.short] = name;

  for (let i = 0; i < argv.length; i++) {
    const token = argv[i];
    if (token === '--') {
      positionals.push(...argv.slice(i + 1));
      break;
    }
    if (!token.startsWith('-') || token === '-') {
      positionals.push(token);
      continue;
    }

    let name;
    let value;
    if (token.startsWith('--')) {
      const eq = token.indexOf('=');
      name = eq < 0 ? token.slice(2) : token.slice(2, eq);
      value = eq < 0 ? undefined : token.slice(eq + 1);
      if (name === '') throw new UsageError(`"${token}" is not an option.`);
    } else {
      // One short option at a time: -o dir, -q. Letters are not bundled.
      const letter = token.slice(1, 2);
      const rest = token.slice(2);
      name = shorts[letter] ?? aliases[letter];
      if (!name) throw new UsageError(`Unknown option ${token}. Run "atlas-engine help" for the options.`);
      if (rest !== '') value = rest.startsWith('=') ? rest.slice(1) : rest;
    }
    const flag = token.startsWith('--') ? `--${name}` : `-${token.slice(1, 2)}`;

    const known = spec[name];
    if (!known) {
      if (value === undefined && i + 1 < argv.length && looksLikeValue(argv[i + 1])) value = argv[++i];
      extra.push({ flag: `--${name}`, name, value });
      continue;
    }
    if (known.type === 'flag') {
      if (value === undefined) {
        opts[name] = true;
      } else {
        const b = parseBool(value);
        if (b === undefined) throw new UsageError(`${flag} is a switch: leave the value out, or give true or false.`);
        opts[name] = b;
      }
      continue;
    }
    if (value === undefined) {
      if (i + 1 >= argv.length) throw new UsageError(`${flag} needs a value.`);
      value = argv[++i];
    }
    if (known.type === 'value') {
      opts[name] = value;
    } else if (known.type === 'each') {
      (opts[name] ??= []).push(value);
    } else {
      const parts = value.split(',').map((p) => p.trim()).filter((p) => p !== '');
      (opts[name] ??= []).push(...parts);
    }
  }
  return { opts, extra, positionals };
}
