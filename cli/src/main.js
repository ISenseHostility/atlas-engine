// The program: reads the command line, picks the command, and turns whatever
// goes wrong into one line and an exit code.

import { parseArgs, UsageError } from './args.js';
import { ApiError } from './client.js';
import * as commands from './commands.js';
import { generate } from './generate.js';
import { Cancelled } from './job.js';
import { ALIASES, COMMANDS, HELP, OPTIONS } from './options.js';
import { createReporter } from './progress.js';

const RUN = {
  generate,
  explore: commands.explore,
  settings: commands.settings,
  presets: commands.presets,
  stages: commands.stages,
  serve: commands.serve,
  version: commands.version,
};

/**
 * @param {string[]} argv  the command line after the program's name
 * @returns {Promise<number>}  the exit code
 */
export async function main(argv) {
  const print = (text) => process.stdout.write(`${text}\n`);
  // The command is the first word that is not an option or an option's value;
  // by rule it comes first, so "atlas-engine explore --count 4" and
  // "atlas-engine --seed terra" are told apart by their first word.
  let command = 'generate';
  let rest = argv;
  if (argv.length > 0 && !argv[0].startsWith('-')) {
    if (!COMMANDS.some(([name]) => name === argv[0])) {
      process.stderr.write(`atlas-engine: there is no command "${argv[0]}". The commands are: ${COMMANDS.map(([name]) => name).join(', ')}.\n`);
      return 2;
    }
    command = argv[0];
    rest = argv.slice(1);
  }
  if (argv.length === 0) {
    print(HELP.main);
    return 0;
  }

  let reporter = createReporter();
  const interrupts = [];
  let interrupted = false;
  const onSignal = async () => {
    if (interrupted) process.exit(130);
    interrupted = true;
    reporter.clear();
    await Promise.allSettled(interrupts.map((fn) => fn()));
    process.exit(130);
  };
  process.on('SIGINT', onSignal);
  process.on('SIGTERM', onSignal);

  try {
    const { opts, extra, positionals } = parseArgs(rest, OPTIONS[command], ALIASES);
    if (command === 'help') {
      const topic = positionals[0];
      if (topic !== undefined && !HELP[topic]) throw new UsageError(`There is no command "${topic}" to give help on.`);
      print(topic ? HELP[topic] : HELP.main);
      return 0;
    }
    if (opts.help) {
      print(command === 'generate' && rest.length === argv.length && argv.length === 1 ? HELP.main : HELP[command]);
      return 0;
    }
    if (opts.version && command === 'generate') command = 'version';
    if (positionals.length > 0) {
      throw new UsageError(`"${positionals[0]}" is neither an option nor the value of one. A value with spaces needs quotes, and the seed is given with --seed.`);
    }
    if (opts.quiet && opts.verbose) throw new UsageError('--quiet and --verbose cannot both be given.');
    reporter = createReporter({ quiet: opts.quiet, verbose: opts.verbose });
    await RUN[command](opts, extra, { reporter, print, onInterrupt: (fn) => interrupts.push(fn) });
    return 0;
  } catch (err) {
    reporter.clear();
    if (err instanceof UsageError) {
      process.stderr.write(`atlas-engine: ${err.message}\n`);
      return 2;
    }
    if (err instanceof Cancelled) {
      process.stderr.write('atlas-engine: the run was cancelled.\n');
      return 130;
    }
    // What the engine says, and what this program says, are written for the
    // user as they are. Anything else is a fault here: show where.
    const known = err instanceof ApiError || (err instanceof Error && err.constructor === Error);
    process.stderr.write(`atlas-engine: ${known || !err?.stack ? err.message ?? err : err.stack}\n`);
    return 1;
  } finally {
    process.removeListener('SIGINT', onSignal);
    process.removeListener('SIGTERM', onSignal);
  }
}
