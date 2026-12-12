// The program's own options, command by command, and what "help" prints. The
// settings of a world are not here: those come from the engine (settings.js).

/** @typedef {import('./args.js').OptionSpec} OptionSpec */

/** Options every command takes. @type {Record<string, OptionSpec>} */
const common = {
  server: { type: 'value' },
  'cache-mb': { type: 'value' },
  habitability: { type: 'value' },
  verbose: { type: 'flag' },
  quiet: { type: 'flag', short: 'q' },
  json: { type: 'flag' },
  help: { type: 'flag', short: 'h' },
  version: { type: 'flag', short: 'v' },
};

/** @type {Record<string, Record<string, OptionSpec>>} */
export const OPTIONS = {
  generate: {
    ...common,
    // where the recipe comes from
    preset: { type: 'value' },
    open: { type: 'value' },
    link: { type: 'value' },
    biomes: { type: 'value' },
    through: { type: 'value' },
    // where the files go
    out: { type: 'value', short: 'o' },
    'dry-run': { type: 'flag' },
    // what is written
    save: { type: 'list' },
    frames: { type: 'flag' },
    preview: { type: 'flag' },
    map: { type: 'list' },
    layers: { type: 'list' },
    textures: { type: 'list' },
    size: { type: 'value' },
    'list-layers': { type: 'flag' },
    heightmap: { type: 'flag' },
    'heightmap-size': { type: 'value' },
    atlas: { type: 'list' },
    paper: { type: 'value' },
    orient: { type: 'value' },
    bbox: { type: 'value' },
    hexes: { type: 'value' },
    title: { type: 'value' },
    'no-atlas-flags': { type: 'flag' },
    'atlas-era': { type: 'value' },
    hexkey: { type: 'list' },
    gazetteer: { type: 'list' },
    site: { type: 'flag' },
    'no-site-maps': { type: 'flag' },
    tiles: { type: 'value' },
    'tile-format': { type: 'value' },
    data: { type: 'flag' },
    flags: { type: 'flag' },
    script: { type: 'flag' },
    sky: { type: 'each' },
    zoom: { type: 'each' },
    'zoom-atlas': { type: 'list' },
    'zoom-hexkey': { type: 'list' },
    'zoom-plans': { type: 'flag' },
  },
  explore: {
    ...common,
    preset: { type: 'value' },
    link: { type: 'value' },
    count: { type: 'value' },
    seeds: { type: 'list' },
    out: { type: 'value', short: 'o' },
  },
  settings: {
    ...common,
    stage: { type: 'value' },
    hints: { type: 'flag' },
    markdown: { type: 'flag' },
  },
  presets: { ...common },
  stages: { ...common },
  // serve runs the engine of this package and prints no result, so it takes
  // neither --server nor --json.
  serve: {
    port: { type: 'value' },
    host: { type: 'value' },
    'cache-mb': { type: 'value' },
    jobs: { type: 'value' },
    biomes: { type: 'value' },
    habitability: { type: 'value' },
    verbose: { type: 'flag' },
    quiet: { type: 'flag', short: 'q' },
    help: { type: 'flag', short: 'h' },
  },
  help: { ...common },
  version: { ...common },
};

/** Short letters that stand for a setting of the world. */
export const ALIASES = { s: 'seed' };

/** The commands, with a line on each. */
export const COMMANDS = [
  ['generate', 'Grow a world from a seed and write it out (the default: "atlas-engine --seed terra")'],
  ['explore', 'Look over several seeds quickly: land, continents, islands, a small map of each'],
  ['settings', 'List every setting of a world, with its range and default'],
  ['presets', 'List the starting points: Earth-like, water world, ice age and the rest'],
  ['stages', 'List the stages of the pipeline, in the order they run'],
  ['serve', 'Run the web app on this machine'],
  ['help', 'Show this, or "help <command>" for one command'],
  ['version', 'Show the version of this tool and of the engine'],
];

const ENGINE = `Engine (any command):
  --server <url>         Use an engine that already runs there instead of starting
                         the one that comes with this package. Also read from the
                         ATLAS_ENGINE_SERVER environment variable.
  --cache-mb <n>         Memory the engine may keep worlds in, in MB (default 2048).
                         Raise it for --surface-level 9 with a .world file.
  --habitability <file>  Habitability curves to use instead of the built-in ones
                         (see the web app's Habitability stage for the file).
  --verbose              Show the engine's own log.
  -q, --quiet            Say nothing but errors.
  --json                 Print the result as JSON on standard output.`;

export const HELP = {
  main: `Atlas Engine: grow a planet from a seed, without a browser.

Usage:
  atlas-engine [generate] [settings] [what to write] [-o <folder>]
  atlas-engine <command> [options]

Commands:
${COMMANDS.map(([name, about]) => `  ${name.padEnd(9)} ${about}`).join('\n')}

Examples:
  atlas-engine --seed terra
      The world of the seed "terra" into ./terra: its .planet file (which the
      web app opens), a picture from space and a flat map.
  atlas-engine --seed vesper --land-pct 40 --country-count 60 --atlas parchment,hex --gazetteer html
      Two settings changed, two atlas pages and the gazetteer.
  atlas-engine --preset water --seed thalassa --save world -o out/thalassa
      A water world, with everything that was generated for it in one .world file.
  atlas-engine --seed terra --zoom "Bataskas,600" --zoom-atlas parchment
      The region 600 km across around the town of Bataskas, and a page of it.

Every setting of the web app is a flag here: "atlas-engine settings" lists them.
"atlas-engine help generate" lists what can be written.
Same seed + same settings = same world, here and in the web app.`,

  generate: `Usage: atlas-engine [generate] [settings] [what to write] [-o <folder>]

Grows a world and writes what you ask for. With nothing asked for it writes the
.planet file, preview.png and map.png.

The recipe (later lines win over earlier ones):
  --preset <id>          Start from a preset; "atlas-engine presets" lists them.
  --open <file>          Start from a saved world: a .planet, a .world or a
                         .planet.json recipe. A .planet keeps its terrain exactly.
  --link <url>           Start from a link the web app copied (the settings are in
                         its address).
  --<setting> <value>    Any setting of a world, by its name: --seed terra,
                         --land-pct 40, --moons 2. A switch takes no value
                         (--hold-sea-level; --no-hold-sea-level turns it off).
                         "atlas-engine settings" lists them all.
  -s <text>              Short for --seed.
  --biomes <file>        A biome table of your own, as JSON (the web app's Biomes
                         stage downloads the built-in one to start from).
  --through <stage>      Stop after this stage instead of running to the end;
                         "atlas-engine stages" lists them.

Where it goes:
  -o, --out <folder>     The folder to write into (default: one named after the seed).
  --dry-run              Print the recipe and what would be written, and stop.

What to write (lists are separated by commas):
  --save <kinds>         planet   <seed>.planet, the world as the web app saves it
                         world    <seed>.world, everything generated (about 170 MB)
                         recipe   <seed>.planet.json, the seed and settings only
  --frames               Keep the drift's frames in the .planet, for the timeline.
  --preview              preview.png: the planet from space, 1200 × 630.
  --map <kinds>          png      map.png, the world flat: biomes over shaded relief
                         svg      map.svg, a drawing: coasts, countries, rivers, roads, names
                         geojson  map.geojson, the same as map data
  --layers <names>       Pictures of layers, in colours, as layers/<stage>.<layer>.png.
                         "all", names (biome, temperatureMean), * for any letters
                         (precipitation*), stage.layer or stage.* for one stage.
  --textures <names>     The same layers as the data the web app reads (16-bit
                         greyscale and the like), with textures/index.json to decode them.
  --size <px>            Width of pictures, textures and map.png: 256, 512, 1024,
                         2048 (default), 4096 or 8192.
  --list-layers          List the layers this world has, and write nothing.
  --heightmap            heightmap.png: 16-bit greyscale, sea level mid-grey.
  --heightmap-size <px>  2048, 4096 (default) or 8192.
  --atlas <styles>       Pages for print, as atlas-<style>.svg: parchment, ink, hex,
                         diplomacy, languages, swing.
  --paper <size>         a4, a3 (default), a2, a1, a0, letter, tabloid or poster.
  --orient <way>         auto (default), landscape or portrait.
  --bbox <w,s,e,n>       The part of the world on the page, in degrees.
  --hexes <n>            Hexes across a hex page, 8 to 200 (default 40).
  --title <text>         The title on the page.
  --no-atlas-flags       Leave the flags off the pages.
  --atlas-era <n|all>    The world of another time, for parchment, ink and hex: the
                         number of an era of the history, the oldest being 0, as
                         atlas-<style>-era<n>.svg; or all, for a page of every era
                         and one of today in atlas-<style>-eras.zip.
  --hexkey <kinds>       The table to the hex page, as hexkey.csv or hexkey.json, with
                         a d6 of encounters and the rumours of every hex; md writes
                         those as a booklet, hex-tables.md.
  --gazetteer <kinds>    The world as a book: html, md.
  --site                 The world as a site under site/: linked pages, one for every
                         country with its maps, and for every faith, language and
                         era. Opens from disk, or goes on any web server.
  --no-site-maps         Leave the atlas page of each country out of the site,
                         which is most of its size.
  --tiles <zoom>         The world as map tiles under webmap/, for Leaflet, MapLibre
                         and the like: tiles/{z}/{x}/{y} from zoom 0 to the one given
                         (0 to 6; 5 is 1,365 tiles), with a page that shows them.
  --tile-format <kind>   jpg (the default, small) or png (exact).
  --data                 Every stage's tables as JSON under data/: countries,
                         towns, names, the history, the chronicle, rivers, roads.
  --flags                Every country's flag, under flags/.
  --script               Letter the --atlas pages and the --flags in the scripts of
                         the world: each country and town in the writing of its
                         own language, with its name in plain letters under it.
  --sky <town>           The night sky over a town, as sky/<town>.svg: the stars,
                         the moons and the figures its people see in them, by
                         their names. "Town,day,hour" picks the day (0 is the
                         spring equinox of the north) and the hour there (0 to
                         24; 0 is midnight, the default). May be given more
                         than once.
  --zoom <place>         A region worked out finely, under zoom/ (with lairs.json,
                         the monsters that lair in it): "lon,lat,km" or
                         "Name,km" (a town, sight, sea, range or country). Add the
                         pixels a side as a last part: 512, 768 (default) or 1024.
                         May be given more than once.
  --zoom-atlas <styles>  Pages of each region: parchment, ink, hex.
  --zoom-hexkey <kinds>  The table to each region's hex page: csv, json, and md for
                         its encounters and rumours as a booklet.
  --zoom-plans           The street plan of every town in each region, as JSON, with
                         its inns, shops, temples and the people worth knowing.

${ENGINE}`,

  explore: `Usage: atlas-engine explore [settings] [--count <n> | --seeds <a,b,c>] [-o <folder>]

Looks over seeds as the web app's seed explorer does: each world is worked out
coarsely, as far as its sea level, and summed up as its share of land, its
continents, islands and inland seas, and the share of its land that is upland.
The settings you give apply to every seed.

  --count <n>            How many random seeds to look at (default 8).
  --seeds <a,b,c>        Look at these seeds instead.
  -o, --out <folder>     Also write a small map of each seed there, as <seed>.png.
  --preset <id>, --link <url>, --<setting> <value>   As for generate.

${ENGINE}`,

  settings: `Usage: atlas-engine settings [--stage <stage>] [--hints] [--json | --markdown]

Lists every setting of a world as the flag that sets it, with its range and
default. They are the settings of the web app's panels, read from the engine.

  --stage <stage>        Only the settings of one stage.
  --hints                Add the line of advice the web app shows for a setting.
  --markdown             Print a Markdown table.

${ENGINE}`,

  presets: `Usage: atlas-engine presets [--json]

Lists the presets --preset takes, with the settings each one changes.

${ENGINE}`,

  stages: `Usage: atlas-engine stages [--json]

Lists the stages of the pipeline in the order they run, for --through.

${ENGINE}`,

  serve: `Usage: atlas-engine serve [--port <n>] [--host <address>]

Runs the web app on this machine until you press Ctrl+C.

  --port <n>             The port to listen on (default 8080).
  --host <address>       The address to listen on (default 127.0.0.1: this
                         machine only; 0.0.0.0 lets others on the network in).
  --cache-mb <n>         Memory the engine may keep worlds in, in MB (default 2048).
  --jobs <n>             Worlds that may be generated at once (default 2).
  --biomes <file>        A biome table to use instead of the built-in one.
  --habitability <file>  Habitability curves to use instead of the built-in ones.
  --verbose              Show the engine's own log.
  -q, --quiet            Do not print the address.`,

  help: 'Usage: atlas-engine help [command]',
  version: 'Usage: atlas-engine version [--json]',
};
