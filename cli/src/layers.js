// Which layers --layers and --textures mean. A world's layers are known once
// it is generated: every stage lists its own in its manifest.

import { UsageError } from './args.js';
import { nearestFlag } from './settings.js';

/**
 * @typedef {{ name: string, format: string, min: number, max: number, unit?: string, categorical?: boolean, log?: boolean, level: number }} LayerInfo
 * @typedef {{ stage: string, key: string, layers: LayerInfo[] }} StageLayers
 * @typedef {{ stage: string, key: string, layer: string, info: LayerInfo }} Picked
 */

/** A pattern with * for any run of letters, as a test for a whole name. */
function matcher(pattern) {
  const source = pattern.split('*').map((part) => part.replace(/[.+?^${}()|[\]\\]/g, '\\$&')).join('.*');
  const re = new RegExp(`^${source}$`, 'i');
  return (name) => re.test(name);
}

/**
 * Picks layers by the words of a list:
 *
 *   all               every layer of every stage
 *   biome             the layer of that name; where two stages have one (the
 *                     climate runs twice), the later stage's
 *   temperature*      every layer whose name fits, * standing for anything
 *   climate1.ice      a layer of one stage; also climate1:ice
 *   history.*         every layer of one stage
 *
 * @param {StageLayers[]} stages  the stages that ran, in pipeline order
 * @param {string[]} wanted
 * @returns {Picked[]}  each layer once, in pipeline order
 */
export function selectLayers(stages, wanted) {
  /** @type {Picked[]} */
  const every = stages.flatMap((s) => s.layers.map((info) => ({ stage: s.stage, key: s.key, layer: info.name, info })));
  const picked = new Set();
  for (const word of wanted) {
    let found = [];
    if (word.toLowerCase() === 'all') {
      found = every;
    } else {
      const cut = word.search(/[.:/]/);
      if (cut >= 0) {
        const inStage = matcher(word.slice(0, cut));
        const named = matcher(word.slice(cut + 1));
        found = every.filter((p) => inStage(p.stage) && named(p.layer));
      } else {
        // Without a stage, a name means the last stage that has it.
        const named = matcher(word);
        const last = new Map();
        for (const p of every) if (named(p.layer)) last.set(p.layer, p);
        found = [...last.values()];
      }
    }
    if (found.length === 0) {
      const near = nearestFlag(word.replace(/^.*[.:/]/, ''), [...new Set(every.map((p) => p.layer))]);
      throw new UsageError(`No layer of this world is called "${word}".${near ? ` Did you mean ${near}?` : ''} --list-layers shows them all.`);
    }
    for (const p of found) picked.add(p);
  }
  return every.filter((p) => picked.has(p));
}

/** A number that ends a layer's name ("era07"), split off: ["era", 7, 2]. */
function series(name) {
  const m = /^(.*?)(\d+)$/.exec(name);
  return m ? [m[1], Number(m[2]), m[2].length] : undefined;
}

/**
 * The layers of each stage as rows for a table, with the numbered runs
 * (twelve months, forty eras) folded into one row each.
 * @param {StageLayers[]} stages
 * @returns {string[][]}
 */
export function layerRows(stages) {
  const rows = [['STAGE', 'LAYER', 'HOLDS', 'RANGE']];
  for (const s of stages) {
    for (let i = 0; i < s.layers.length; i++) {
      const info = s.layers[i];
      let name = info.name;
      const first = series(name);
      if (first) {
        let j = i;
        while (j + 1 < s.layers.length) {
          const next = series(s.layers[j + 1].name);
          if (!next || next[0] !== first[0] || next[1] !== series(s.layers[j].name)[1] + 1) break;
          j++;
        }
        if (j > i) {
          name = `${info.name} … ${s.layers[j].name}`;
          i = j;
        }
      }
      const holds = info.categorical ? 'classes' : info.format === 'rgb8' ? 'vectors' : `numbers${info.log ? ', log scale' : ''}`;
      const range = info.categorical ? '' : `${info.min} to ${info.max}${info.unit ? ` ${info.unit}` : ''}`;
      rows.push([s.stage, name, holds, range]);
    }
  }
  return rows;
}
