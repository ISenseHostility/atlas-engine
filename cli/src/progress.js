// What the command says while it works. All of it goes to standard error, so
// standard output holds only what was asked for: the files, or the JSON.

import { formatSeconds } from './util.js';

/**
 * @param {{ quiet?: boolean, verbose?: boolean, stream?: NodeJS.WriteStream }} [o]
 */
export function createReporter(o = {}) {
  const stream = o.stream ?? process.stderr;
  const live = Boolean(stream.isTTY) && !o.quiet && !o.verbose;
  let lineOpen = false;

  const clear = () => {
    if (lineOpen) stream.write('\r\x1b[2K');
    lineOpen = false;
  };
  /** A line that stays. */
  const say = (text) => {
    if (o.quiet) return;
    clear();
    stream.write(`${text}\n`);
  };
  /** A line the next one replaces; on a terminal only. */
  const status = (text) => {
    if (!live) return;
    const width = stream.columns ?? 80;
    stream.write(`\r\x1b[2K${text.length >= width ? `${text.slice(0, width - 2)}…` : text}`);
    lineOpen = true;
  };

  return {
    say,
    status,
    clear,
    /** Something the user should know, even with --quiet. */
    warn(text) {
      clear();
      stream.write(`${text}\n`);
    },
    /** A line of the engine's own log, with --verbose. */
    engineLog(line) {
      if (o.verbose && line.trim() !== '') stream.write(`  engine: ${line}\n`);
    },

    /**
     * Follows a run: gets the job's events, and says where the pipeline is.
     * @param {string[]} stages  the stages the run covers, in order
     */
    run(stages) {
      const started = new Map();
      const count = stages.length;
      const label = (stage) => `[${String(stages.indexOf(stage) + 1).padStart(String(count).length)}/${count}] ${stage}`;
      return (e) => {
        if (!e.stage || !stages.includes(e.stage)) return;
        if (e.type === 'started') {
          started.set(e.stage, Date.now());
          status(label(e.stage));
        } else if (e.type === 'progress') {
          status(`${label(e.stage)}  ${String(Math.round((e.frac ?? 0) * 100)).padStart(3)}%${e.msg ? `  ${e.msg}` : ''}`);
        } else if (e.type === 'done' || e.type === 'cached') {
          const took = started.has(e.stage) ? formatSeconds(Date.now() - started.get(e.stage)) : 'cached';
          // On a terminal the moving line is enough; in a log each stage gets a line.
          if (live) status(`${label(e.stage)}  ${took}`);
          else say(`${label(e.stage)}  ${took}`);
        } else if (e.type === 'queued') {
          status('waiting for the engine: other worlds are being generated');
        }
      };
    },
  };
}
