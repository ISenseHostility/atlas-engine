import { api, fantasyTag } from '../api/client';
import { countriesLegend, countryColor, cultureColor, formatPeople, toHex } from '../countries';
import { diplomacyLegend, diplomacyPalette } from '../diplomacy';
import { eraDiplomacyLegend, eraDiplomacyPalette, eraTonguesLegend, eraTonguesPalette, unsplitThen } from '../erastate';
import { faithColor, faithLayer, faithLegend, faithStep } from '../faiths';
import { eraFlags, eraLegend, eraPalette, presentPalette } from '../history';
import { MONTH_RAIN_SCALE, monthLayer, monthRainLabels, MONTHS } from '../months';
import { CVD_ECOSYSTEMS, CVD_HAZARDS, ECO_PATTERNS, HAZARD_PATTERNS, natureLegend } from '../nature';
import { CVD_CATEGORY, CVD_LIMITS, CVD_RESOURCES, cvdBiome, cvdKoppen, RAMPS } from '../palettes';
import { biomePattern, cyclePattern, koppenPattern, LIMIT_PATTERNS, RESOURCE_PATTERNS } from '../patterns';
import { byFamily, familyOf } from '../peoples';
import { calendarLines, tideText } from '../calendar';
import { SWING_MAX } from '../climatechart';
import { OPEN_SKIES, SKIES } from '../weather';
import { bestiaryCount, realmColor, realmLegend } from '../wildlife';
import { raceOf } from '../races';
import { peoplesNow } from './folk';
import { resourceLegend } from '../resources';
import { tonguesLegend, tonguesPalette } from '../tongues';
import { WEALTH_RANGE, wealthLegend } from '../trade';
import { hexToRGB, Mode, plateColor } from '../shading';
import type { Layer } from '../textures';
import { formatWhole } from '../ui/probe';
import { areaUnit, densityIn, heightText, rainText, speedText, tempSpanText, tempText, unitSystem } from '../units';

/** A height in km on a map key: feet where the reader picked them. */
const tall = (km: number): string => (unitSystem() === 'imperial' ? heightText(km * 1000) : `${km} km`);
import { yearsAgo } from '../ui/timeline';
import { landShares } from '../zones';
import type { App } from './app';
import { CATEGORY, LIMITS, opaque, UNSCORED, type RGBA } from './constants';

/** Where the picture stands when its layer is chosen. */
export interface LayerSetting {
  /** A drift frame is on screen, not a finished stage. */
  scrubbing: boolean;
  /** The stage the terrain is drawn from. */
  source: string;
  /** The month drawn, or null for the year or a half-year. */
  month: number | null;
  /** The history, while the timeline replays it; the era of it drawn, or null for today; and that era's layer. */
  history: ReturnType<App['historyNow']>;
  era: number | null;
  eraURL: string | null;
  /** The stages the climate and the plates are read from: '' before they have run. */
  climate: string;
  tectonic: string;
}

/** What a layer draws over the terrain: its textures and colours, and its key. */
export interface LayerDrawing {
  /** Whether the month's snow and sea ice are drawn on the terrain. */
  snow: boolean;
  /** The shader's mode: one of Mode. */
  mode: number;
  /** The layer of numbers, and the range its texture is decoded to. */
  dataURL: string | null;
  dataInfo: { min: number; max: number; log: boolean };
  /** The layer of categories, the colour of each and, with Patterns on, its glyph. */
  catURL: string | null;
  palette: Map<number, RGBA> | null;
  glyphs: Map<number, number> | null;
  /** Why the layer cannot be shown yet; '' when it can. */
  missing: string;
  landOnly: boolean;
  /** Draws the key. Called once the textures are in: some keys count what the layer holds. */
  drawLegend: (cat: Layer | null, elevation: Layer, sea: number) => void;
}

/** The layer picked in the toolbar, as what to load and how to colour it. A new layer gets a case here. */
export function chooseLayer(app: App, at: LayerSetting): LayerDrawing {
  const { view, world, state, manifest, layerURL } = app;
  const { uniforms, legend } = app.scene;
  const { scrubbing, source, month, history, era, eraURL, climate, tectonic } = at;
  const season = view.season;
  let snow = false;
  let mode: number = Mode.terrain;
  let dataURL: string | null = null;
  let dataInfo = { min: 0, max: 1, log: false };
  let catURL: string | null = null;
  let palette: Map<number, RGBA> | null = null;
  // The glyph laid over each category id, with Patterns on.
  let glyphs: Map<number, number> | null = null;
  const safe = view.palette === 'cvd';
  /** The key's glyph for an entry: only shown with Patterns on. */
  const keyGlyph = (g: number | undefined) => (view.patterns && g !== undefined && g >= 0 ? g : undefined);
  let missing = '';
  let landOnly = false;
  const frameOnly = 'Drift frames only show terrain, plates and crust type. Move the timeline to “Finished world” to see this layer.';
  // Called once the textures are in: some legends count what the layer holds.
  let drawLegend: (cat: Layer | null, elevation: Layer, sea: number) => void = () => legend.hide();

  switch (view.layer) {
    case 'terrain': {
      if (month !== null) {
        // The month's temperature says where the snow lies and where the sea is frozen over.
        snow = true;
        dataURL = layerURL('climate', monthLayer('temperature', month));
        dataInfo = { min: -80, max: 80, log: false };
      }
      // How much of the planet is land: exactly land %, unless the sea level was held from the start.
      const landStats = manifest(source === 'surface' ? 'sealevel' : source)?.stats as { landPct?: number; iceSeaDropM?: number } | undefined;
      const landPct = landStats?.landPct;
      // With the ice counted, the sea stands lower by what the sheets hold.
      const iceDrop = landStats?.iceSeaDropM ? ` · sea ${heightText(landStats.iceSeaDropM)} lower for the ice` : '';
      const land = landPct === undefined ? '' : ` · ${landPct.toFixed(1)}% land${iceDrop}`;
      const title = month === null ? `Height above sea level${land}` : `Height above sea level · snow and sea ice of month ${month + 1}`;
      drawLegend = () =>
        // Colour stops sit where landColor() in shading.glsl puts them, on a 0 to 6 km scale.
        legend.ramp(title, ['#547f45 0%', '#80994f 5%', '#bdb370 15%', '#a1825e 30%', '#85706a 53%', '#dbdbdb 80%', '#f7f7f7 100%'], ['coast', tall(2), tall(4), tall(6)]);
      break;
    }
    case 'biomes': {
      const biomes = manifest('biomes')?.biomes;
      if (!biomes || scrubbing) {
        missing = scrubbing ? frameOnly : 'Biomes appear once generation has finished.';
        break;
      }
      mode = Mode.biome;
      catURL = layerURL('biomes', 'biome');
      const biomeColour = (b: { name: string; color: string }) => (safe ? cvdBiome(b.name, b.color) : b.color);
      palette = new Map(biomes.map((b) => [b.id, [...hexToRGB(biomeColour(b)), /ocean|shelf/i.test(b.name) ? 0 : 255] as RGBA]));
      glyphs = new Map(biomes.map((b) => [b.id, biomePattern(b.name)]));
      const share = (manifest('biomes')?.stats?.sharePct ?? {}) as Record<string, number>;
      drawLegend = () =>
        legend.swatches(
          'Biomes',
          biomes
            .filter((b) => share[b.name] !== undefined)
            .map((b) => ({ id: b.id, name: b.name, color: biomeColour(b), note: `${share[b.name].toFixed(1)}%`, pattern: keyGlyph(biomePattern(b.name)) })),
        );
      break;
    }
    case 'habitability':
    case 'limit': {
      const habitability = manifest('habitability');
      if (!habitability || scrubbing) {
        missing = scrubbing ? frameOnly : 'Habitability appears once generation has finished.';
        break;
      }
      // The limit layer also tells the score layer where there is no score to draw.
      catURL = layerURL('habitability', 'limit');
      if (view.layer === 'habitability') {
        mode = Mode.habitability;
        dataURL = layerURL('habitability', 'habitability');
        dataInfo = { min: 0, max: 1, log: false };
        // The stops of habitabilityColor() in shading.glsl.
        drawLegend = () => legend.ramp('Habitability · grey has no score', ['#1c1714', '#4a2b17', '#8c4f1c', '#d68a2b', '#ffd67a'], ['0 · poor', '0.5', '1 · good']);
      } else {
        mode = Mode.category;
        const limitColour = (l: (typeof LIMITS)[number]) => (safe ? CVD_LIMITS[l.key] : l.color);
        palette = new Map([...LIMITS.map((l) => [l.id, opaque(limitColour(l))] as [number, RGBA]), [UNSCORED.id, opaque(UNSCORED.color)]]);
        glyphs = new Map(LIMITS.map((l) => [l.id, LIMIT_PATTERNS[l.key]]));
        const share = (habitability.stats?.limitedByPct ?? {}) as Record<string, number>;
        drawLegend = () =>
          legend.swatches('What holds each place back', [
            ...LIMITS.map((l) => ({
              id: l.id,
              name: l.name,
              color: limitColour(l),
              note: share[l.key] === undefined ? undefined : `${share[l.key].toFixed(1)}%`,
              pattern: keyGlyph(LIMIT_PATTERNS[l.key]),
            })),
            UNSCORED,
          ]);
      }
      break;
    }
    case 'countries': {
      const countries = manifest('countries');
      if (!countries?.countries || scrubbing) {
        missing = scrubbing ? frameOnly : 'Countries appear once generation has finished.';
        break;
      }
      mode = Mode.category;
      if (history && era !== null) {
        // The states of an era, in the colours they keep through the whole history.
        catURL = eraURL;
        palette = new Map([...eraPalette(history, era)].map(([id, rgb]) => [id, [...rgb, 255] as RGBA]));
        const when = yearsAgo(history.eras[era].yearsAgo);
        const flags = eraFlags(history, era).map((f) => ({ name: f.name, url: api.flagURL(world.keys.history, f.id, 54) }));
        drawLegend = () => legend.summary(`States · ${when}`, eraLegend(history, era), flags);
        break;
      }
      catURL = layerURL('countries', 'country');
      // Water and unclaimed land stay out of the palette, so they draw as muted terrain.
      // Replaying the history, today's countries take the colours the history gave them, so a state keeps its colour to the end.
      const colours = history ? presentPalette(history) : null;
      palette = new Map(countries.countries.map((c) => [c.id, [...(colours?.get(c.id) ?? countryColor(c.color)), 255] as RGBA]));
      const stats = (countries.stats ?? {}) as Parameters<typeof countriesLegend>[0];
      // The flags of the most populous countries.
      const flags = [...countries.countries]
        .sort((a, b) => b.population - a.population)
        .slice(0, 8)
        .map((c) => ({ name: c.name, url: api.flagURL(world.keys.countries, c.id, 54) }));
      drawLegend = () => legend.summary('Countries', countriesLegend(stats), flags);
      break;
    }
    case 'religion': {
      const data = manifest('faiths')?.faiths;
      if (!data?.steps.length || scrubbing) {
        missing = scrubbing ? frameOnly : 'Faiths appear once generation has finished.';
        break;
      }
      mode = Mode.category;
      const step = faithStep(data, era);
      catURL = layerURL('faiths', faithLayer(step));
      // Water and land no faith has reached stay out of the palette, so they draw as muted terrain.
      palette = new Map(data.faiths.map((f) => [f.id, [...faithColor(f.id, data.faiths), 255] as RGBA]));
      glyphs = new Map(data.faiths.map((f) => [f.id, cyclePattern(f.root)]));
      const when = yearsAgo(data.steps[step].yearsAgo);
      drawLegend = () =>
        legend.swatches(
          `Faiths · ${when}`,
          faithLegend(data, step).map((item) => ({ ...item, pattern: keyGlyph(glyphs!.get(item.id)) })),
        );
      break;
    }
    case 'diplomacy': {
      const chronicle = manifest('chronicle');
      const data = chronicle?.chronicle?.diplomacy;
      const rows = manifest('countries')?.countries;
      if (history && era !== null && eraURL && !scrubbing) {
        // An era of the past: its states, coloured by the wars and the unions the history tells of them, or as seen from the state on the card.
        mode = Mode.category;
        catURL = eraURL;
        const picked = app.places.card.polity;
        palette = new Map([...eraDiplomacyPalette(history, era, picked)].map(([id, rgb]) => [id, [...rgb, 255] as RGBA]));
        const key = eraDiplomacyLegend(history, era, picked, yearsAgo(history.eras[era].yearsAgo));
        drawLegend = () => legend.swatches(key.title, key.items);
        break;
      }
      if (!data || !rows || !chronicle.layers.some((l) => l.name === 'diplomacy') || scrubbing || era !== null) {
        missing = scrubbing ? frameOnly : era !== null ? 'Diplomacy is that of today: move the timeline to the present to see it.' : 'Diplomacy appears once the chronicle is written.';
        break;
      }
      mode = Mode.category;
      catURL = layerURL('chronicle', 'diplomacy');
      // Seen from the country whose card is open, else bloc by bloc.
      const selected = app.places.card.country;
      palette = new Map([...diplomacyPalette(data, selected)].map(([id, rgb]) => [id, [...rgb, 255] as RGBA]));
      const key = diplomacyLegend(data, rows, selected);
      drawLegend = () => legend.swatches(key.title, key.items);
      break;
    }
    case 'languages': {
      const chronicle = manifest('chronicle');
      const data = chronicle?.chronicle?.tongues;
      const cultures = manifest('countries')?.cultures;
      if (history && era !== null && cultures?.length && !scrubbing) {
        // An era of the past: each people in the colour of the tongue it spoke then, so languages that had not yet branched off run together.
        mode = Mode.category;
        catURL = layerURL('countries', 'culture');
        const years = history.eras[era].yearsAgo;
        palette = new Map([...eraTonguesPalette(cultures, years)].map(([id, rgb]) => [id, [...rgb, 255] as RGBA]));
        glyphs = new Map([...eraTonguesPalette(cultures, years).keys()].map((id) => [id, cyclePattern(id)]));
        const unsplit = unsplitThen(cultures, years);
        const title = `Languages · ${yearsAgo(years)} · ${unsplit ? `${unsplit} of today’s had not yet branched off` : 'the same languages as today'} · on the land their speakers hold today`;
        drawLegend = () =>
          legend.swatches(
            title,
            eraTonguesLegend(history, era, cultures).map((item) => ({ ...item, pattern: keyGlyph(cyclePattern(item.id)) })),
          );
        break;
      }
      if (!chronicle || !data?.dialects.length || !cultures || !chronicle.layers.some((l) => l.name === 'dialect') || scrubbing || era !== null) {
        missing = scrubbing ? frameOnly : era !== null ? 'The languages are those of today: move the timeline to the present to see them.' : 'Languages and dialects appear once the chronicle is written.';
        break;
      }
      mode = Mode.category;
      catURL = layerURL('chronicle', 'dialect');
      // A language is one hue across the borders, its dialects shades of it; land where nothing is spoken draws as terrain.
      palette = new Map([...tonguesPalette(data)].map(([id, rgb]) => [id, [...rgb, 255] as RGBA]));
      glyphs = new Map(data.dialects.map((d) => [d.id, cyclePattern(d.culture)]));
      const stats = (chronicle.stats ?? {}) as { minorityPct?: number };
      const apart = stats.minorityPct ? ` · ${stats.minorityPct.toFixed(1)}% speak another language than their country` : '';
      drawLegend = () =>
        legend.swatches(
          `Languages · shades are dialects${apart}`,
          tonguesLegend(data, cultures).map((item) => ({ ...item, pattern: keyGlyph(cyclePattern(item.id)) })),
        );
      break;
    }
    case 'culture': {
      const cultures = manifest('countries')?.cultures;
      if (!cultures?.length || scrubbing) {
        missing = scrubbing ? frameOnly : 'Cultures appear once generation has finished.';
        break;
      }
      mode = Mode.category;
      catURL = layerURL('countries', 'culture');
      // Water and land no people lives on stay out of the palette, so they draw as muted terrain.
      palette = new Map(cultures.map((c) => [c.id, [...cultureColor(c.id), 255] as RGBA]));
      glyphs = new Map(cultures.map((c) => [c.id, cyclePattern(c.id)]));
      const all = cultures.reduce((sum, c) => sum + c.speakers, 0) || 1;
      const families = manifest('countries')?.families ?? [];
      // Family by family, each from its homeland outward; the arrows on the planet are the branchings.
      const family = (c: (typeof cultures)[number]) => familyOf(c, families)?.name;
      // What manner of people each is, where the world has more than humans; the key is drawn again when the server has said.
      const peoples = peoplesNow(app);
      const race = (c: (typeof cultures)[number]) => raceOf(peoples, c.id)?.plural;
      drawLegend = () =>
        legend.swatches(
          families.length ? 'Cultures by language family · share of the people · arrows: who branched from whom' : 'Cultures and their languages · share of the people',
          byFamily(cultures, families).map((c) => ({
            id: c.id,
            name: c.name,
            color: toHex(cultureColor(c.id)),
            note: `${race(c) ? `${race(c)} · ` : ''}${family(c) ? `${family(c)} · ` : ''}${((100 * c.speakers) / all).toFixed(1)}%`,
            pattern: keyGlyph(cyclePattern(c.id)),
          })),
        );
      break;
    }
    case 'population': {
      const countries = manifest('countries');
      if (!countries?.layers.some((l) => l.name === 'population') || scrubbing) {
        missing = scrubbing ? frameOnly : 'Population appears once generation has finished.';
        break;
      }
      mode = Mode.population;
      dataURL = layerURL('countries', 'population');
      dataInfo = { min: 0, max: 4, log: true };
      const stats = (countries.stats ?? {}) as { population?: number; peakDensity?: number };
      const peak = Math.max(stats.peakDensity ?? 0, 1);
      uniforms.uRange.value.set(0, peak);
      // The scale is logarithmic: its middle is the square root of its top.
      const middle = Math.sqrt(1 + peak) - 1;
      const perArea = (perKm2: number) => {
        const v = densityIn(perKm2);
        return v >= 10 ? formatWhole(v) : v.toFixed(1);
      };
      drawLegend = () =>
        legend.ramp(`People per ${areaUnit()} · ${formatPeople(stats.population ?? 0)} in all`, ['#1a1729', '#4d2161', '#9e336b', '#eb7845', '#ffe699'], ['0', perArea(middle), perArea(peak)]);
      break;
    }
    case 'wealth': {
      const trade = app.tradeNow();
      if (!trade?.trade || !trade.layers.some((l) => l.name === 'wealth') || scrubbing) {
        missing = scrubbing ? frameOnly : 'Wealth appears once the trade has been worked out.';
        break;
      }
      mode = Mode.wealth;
      dataURL = layerURL(app.tradeStage(), 'wealth');
      dataInfo = { min: 0, max: 600, log: false };
      uniforms.uRange.value.set(WEALTH_RANGE[0], WEALTH_RANGE[1]);
      const data = trade.trade;
      const names = new Map((manifest('countries')?.countries ?? []).map((r) => [r.id, r.name]));
      drawLegend = () =>
        legend.ramp(
          'Wealth · the world’s mean is 100',
          ['#5c382b', '#a8805c', '#e6dbb3', '#6bad73', '#facc40'],
          ['25', '50', '100', '200', '400'],
          wealthLegend(data, (id) => names.get(id) ?? ''),
        );
      break;
    }
    case 'resources': {
      const resources = manifest('resources');
      const kinds = resources?.resources;
      if (!kinds || scrubbing) {
        missing = scrubbing ? frameOnly : 'Resources appear once generation has finished.';
        break;
      }
      mode = Mode.category;
      catURL = layerURL('resources', 'resource');
      // Water and land with nothing to speak of (id 0) stay out of the palette, so they draw as muted terrain.
      const shown = safe ? kinds.map((k) => ({ ...k, color: CVD_RESOURCES[k.key] ?? k.color })) : kinds;
      palette = new Map(shown.filter((k) => k.id > 0).map((k) => [k.id, opaque(k.color)]));
      glyphs = new Map(shown.map((k) => [k.id, RESOURCE_PATTERNS[k.key] ?? -1]));
      const share = (resources.stats?.sharePct ?? {}) as Record<string, number>;
      drawLegend = () =>
        legend.swatches(
          'Resources · share of the land',
          resourceLegend(shown, share).map((item) => ({ ...item, pattern: keyGlyph(glyphs!.get(item.id)) })),
        );
      break;
    }
    case 'hazards':
    case 'ecosystems': {
      const nature = manifest('nature');
      const hazards = view.layer === 'hazards';
      const defs = hazards ? nature?.hazards : nature?.ecosystems;
      if (!defs || scrubbing) {
        missing = scrubbing ? frameOnly : 'Hazards and ecosystems appear once generation has finished.';
        break;
      }
      mode = Mode.category;
      catURL = layerURL('nature', hazards ? 'hazard' : 'ecosystem');
      const safeColours = safe ? (hazards ? CVD_HAZARDS : CVD_ECOSYSTEMS) : null;
      const patterns = hazards ? HAZARD_PATTERNS : ECO_PATTERNS;
      const items = natureLegend(defs, ((nature!.stats?.[hazards ? 'hazardPct' : 'ecoPct'] ?? {}) as Record<string, number>), safeColours);
      palette = new Map(items.map((d) => [d.id, opaque(d.color)]));
      glyphs = new Map(defs.map((d) => [d.id, patterns[d.key] ?? -1]));
      drawLegend = () =>
        legend.swatches(
          hazards ? 'Natural hazards · share of the land' : 'Ecosystems · share of the globe',
          items.map((item) => ({ ...item, pattern: keyGlyph(glyphs!.get(item.id)) })),
        );
      break;
    }
    case 'tides': {
      const nature = manifest('nature');
      if (!nature?.layers.some((l) => l.name === 'tide') || scrubbing) {
        missing = scrubbing ? frameOnly : 'Tides appear once the hazards and ecosystems have been mapped.';
        break;
      }
      mode = Mode.shore;
      dataURL = layerURL('nature', 'tide');
      dataInfo = { min: 0, max: 16, log: false };
      uniforms.uRange.value.set(0.15, 8);
      const tideStats = (nature.stats ?? {}) as { tideMeanM?: number; tideMaxM?: number };
      const calendar = nature.calendar;
      drawLegend = () =>
        legend.ramp(
          `Tidal range · ${tideText(tideStats.tideMeanM ?? 0)} on average, ${tideText(tideStats.tideMaxM ?? 0)} at most`,
          ['#ccede6', '#73cccc', '#298cbf', '#4047a6', '#bf338c'],
          ['0', ...[2, 4, 6, 8].map((m) => heightText(m))],
          calendar ? calendarLines(calendar) : [],
        );
      break;
    }
    case 'koppen': {
      const zones = climate ? manifest(climate)?.koppen : undefined;
      if (!zones || scrubbing) {
        missing = scrubbing ? frameOnly : 'Climate zones appear once generation reaches the climate stage.';
        break;
      }
      mode = Mode.biome;
      landOnly = true;
      catURL = layerURL(climate, 'koppen');
      const zoneColour = (z: { code: string; color: string }) => (safe ? cvdKoppen(z.code, z.color) : z.color);
      palette = new Map(zones.map((z) => [z.id, opaque(zoneColour(z))]));
      glyphs = new Map(zones.map((z) => [z.id, koppenPattern(z.code)]));
      drawLegend = (cat, elevation, sea) => {
        // Only the zones that cover at least half a percent of this world's land, with their share.
        const share = cat ? landShares(cat, elevation, sea) : new Map<number, number>();
        legend.swatches(
          'Climate zones (Köppen)',
          zones
            .filter((z) => (share.get(z.id) ?? 0) >= 0.5)
            .map((z) => ({ id: z.id, name: `${z.code} · ${z.name}`, color: zoneColour(z), note: `${share.get(z.id)!.toFixed(1)}%`, pattern: keyGlyph(koppenPattern(z.code)) })),
        );
      };
      break;
    }
    case 'ice': {
      if (!climate || scrubbing) {
        missing = scrubbing ? frameOnly : 'Ice sheets appear once generation reaches the climate stage.';
        break;
      }
      mode = Mode.ice;
      dataURL = layerURL(climate, 'ice');
      dataInfo = { min: 0, max: 4000, log: false };
      uniforms.uRange.value.set(0, 3000);
      const icePct = (manifest(climate)?.stats as { icePct?: number } | undefined)?.icePct ?? 0;
      drawLegend = () => legend.ramp(`Ice sheets · ${icePct.toFixed(1)}% of the land`, ['#94c7ed', '#ffffff'], ['thin', tall(1.5), `${tall(3)} thick`]);
      break;
    }
    case 'realms': {
      // The realms: the stretches of the world that have beasts and plants of their own.
      if (!manifest('countries')?.countries || scrubbing) {
        missing = scrubbing ? frameOnly : 'Beasts and plants appear once the countries are drawn.';
        break;
      }
      const key = world.keys.countries;
      // A world has other kinds with monsters than without: the answer is kept under both.
      const held = key + fantasyTag();
      if (state.bestiary?.key !== held) {
        // Asked for once; the picture is drawn again when the answer is in.
        state.bestiary = { key: held, data: null };
        missing = 'Reading the beasts and plants…';
        api.wildlife(key).then(
          (data) => {
            if (state.bestiary?.key !== held) return;
            state.bestiary = { key: held, data };
            app.display.queueDisplay();
          },
          () => {
            if (state.bestiary?.key !== held) return;
            state.bestiary = { key: held, data: null, failed: true };
            app.display.queueDisplay();
          },
        );
        break;
      }
      const bestiary = state.bestiary.data;
      if (!bestiary) {
        missing = state.bestiary.failed ? 'The server could not tell of this world’s beasts and plants.' : 'Reading the beasts and plants…';
        break;
      }
      mode = Mode.category;
      catURL = api.wildlifeLayerURL(key, view.textureSize);
      palette = new Map(bestiary.realms.filter((r) => !r.sea).map((r) => [r.id, opaque(realmColor(r, safe)!)]));
      glyphs = new Map(bestiary.realms.filter((r) => !r.sea).map((r) => [r.id, cyclePattern(r.id)]));
      drawLegend = () =>
        legend.swatches(
          `Beasts and plants · ${bestiaryCount(bestiary.species)}, realm by realm`,
          realmLegend(bestiary.realms, safe).map((item) => ({ ...item, pattern: keyGlyph(cyclePattern(item.id)) })),
        );
      break;
    }
    case 'weather': {
      // The day's weather is made from the finished climate, month by month.
      if (manifest('climate')?.months !== MONTHS || scrubbing) {
        missing = scrubbing ? frameOnly : 'The weather of the day appears once generation reaches the final climate.';
        break;
      }
      mode = Mode.category;
      const day = Math.max(0, Math.round(view.clockDay));
      // The great storms follow the cyclone risk, so the picture is asked for again once the hazards are mapped.
      catURL = api.weatherLayerURL(world.keys.climate, day, view.textureSize, world.keys.nature && manifest('nature') ? world.keys.nature : '');
      const skies = SKIES.map((s) => ({ ...s, color: safe ? s.safe : s.color }));
      // A clear day and a fair one are left as the terrain.
      palette = new Map(skies.filter((s) => !OPEN_SKIES.has(s.id)).map((s) => [s.id, opaque(s.color)]));
      glyphs = new Map(skies.map((s) => [s.id, s.glyph]));
      drawLegend = () =>
        legend.swatches(
          `Weather · day ${day + 1} of the clock`,
          skies.filter((s) => !OPEN_SKIES.has(s.id)).map((s) => ({ id: s.id, name: s.name, color: s.color, pattern: keyGlyph(s.glyph) })),
        );
      break;
    }
    case 'swing': {
      if (!climate || !manifest(climate)?.layers.some((l) => l.name === 'temperatureSwing') || scrubbing) {
        missing = scrubbing ? frameOnly : 'The daily swing appears once generation reaches the climate stage.';
        break;
      }
      mode = Mode.sequential;
      dataURL = layerURL(climate, 'temperatureSwing');
      dataInfo = { min: 0, max: SWING_MAX, log: false };
      uniforms.uRange.value.set(0, 18);
      drawLegend = () =>
        legend.ramp(
          'Daily swing · from the cold before dawn to the warm afternoon',
          ['#fde8a3', '#f59e5c', '#c74d6e', '#6b2e85', '#1f174d'],
          ['0', tempSpanText(9), tempSpanText(18)],
          ['Steady at sea and on wet coasts, wide in dry air far inland and in the mountains'],
        );
      break;
    }
    case 'temperature':
    case 'precipitation': {
      if (!climate || scrubbing) {
        missing = scrubbing ? frameOnly : 'Climate appears once generation reaches the climate stage.';
        break;
      }
      const temp = view.layer === 'temperature';
      mode = temp ? Mode.temperature : Mode.precipitation;
      if (month !== null) {
        // One month. Its rain is in mm per month, drawn on the yearly colour scale.
        dataURL = layerURL(climate, monthLayer(temp ? 'temperature' : 'precipitation', month));
        dataInfo = temp ? { min: -80, max: 80, log: false } : { min: 0, max: 2000, log: false };
        uniforms.uDataScale.value = temp ? 1 : MONTH_RAIN_SCALE;
      } else {
        const suffix = season === 'annual' ? (temp ? 'Mean' : 'Annual') : season;
        dataURL = layerURL(climate, view.layer + suffix);
        dataInfo = temp ? { min: -80, max: 80, log: false } : { min: 0, max: 8000, log: false };
        uniforms.uDataScale.value = !temp && season !== 'annual' ? 2 : 1;
      }
      const inMonth = month === null ? '' : ` in month ${month + 1}`;
      drawLegend = temp
        ? () => legend.ramp(`Temperature${inMonth}`, RAMPS.temperature[view.palette], [tempText(-40), tempText(0), tempText(40)])
        : () =>
            legend.ramp(
              month === null ? 'Rain and snow, per year' : `Rain and snow${inMonth}`,
              RAMPS.precipitation[view.palette],
              month === null ? ['none', rainText(1000), rainText(4000)] : monthRainLabels(),
            );
      break;
    }
    case 'wind':
    case 'currents': {
      if (!climate || scrubbing) {
        missing = scrubbing ? frameOnly : 'Winds and currents appear once generation reaches the climate stage.';
        break;
      }
      mode = Mode.flow;
      drawLegend = () =>
        legend.ramp(view.layer === 'wind' ? 'Wind speed' : 'Current strength', ['#1a2138', '#265c94', '#4dadb3', '#eddb80', '#fafaf2'], ['calm', view.layer === 'wind' ? speedText(20) : 'strong']);
      break;
    }
    case 'age': {
      if (!tectonic || scrubbing) {
        missing = scrubbing ? frameOnly : 'Ocean floor age appears once the plates exist.';
        break;
      }
      mode = Mode.sequential;
      dataURL = layerURL(tectonic, 'age');
      dataInfo = { min: 0, max: 200, log: false };
      uniforms.uRange.value.set(0, 180);
      drawLegend = () => legend.ramp('Ocean floor age', ['#fde8a3', '#f59e5c', '#c74d6e', '#6b2e85', '#1f174d'], ['new', '90 Myr', '180 Myr']);
      break;
    }
    default: {
      // plate, crust, boundary, orogeny
      const layer = view.layer;
      const fromFrame = scrubbing && (layer === 'plate' || layer === 'crust');
      const stage = layer === 'crust' && !tectonic && manifest('supercontinent') ? 'supercontinent' : tectonic;
      if (!fromFrame && (!stage || scrubbing)) {
        missing = scrubbing ? frameOnly : 'This layer appears once the plates exist.';
        break;
      }
      mode = Mode.category;
      catURL = fromFrame ? api.frameURL(world.keys.drift, state.frameIndex!, layer) : layerURL(stage, layer);
      if (layer === 'plate') {
        palette = new Map(Array.from({ length: 256 }, (_, id) => [id, [...plateColor(id), 255] as RGBA]));
      } else {
        const def = CATEGORY[layer];
        const items = def.items.map((i) => ({ ...i, color: safe ? (CVD_CATEGORY[layer]?.[i.id] ?? i.color) : i.color, pattern: keyGlyph(cyclePattern(i.id)) }));
        palette = new Map(items.map((i) => [i.id, opaque(i.color)]));
        glyphs = new Map(items.map((i) => [i.id, cyclePattern(i.id)]));
        drawLegend = () => legend.swatches(def.title, items);
      }
    }
  }

  return { snow, mode, dataURL, dataInfo, catURL, palette, glyphs, missing, landOnly, drawLegend };
}
