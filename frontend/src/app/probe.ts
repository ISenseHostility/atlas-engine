import { api, fantasyTag, type Forecast, type WildlifeAt } from '../api/client';
import { wildlifeRows } from '../wildlife';
import { lairBrief, lairNear, pastRows } from '../lairs';
import { raceOf, withRace } from '../races';
import { bestiaryNow, peoplesNow } from './folk';
import { dayText, forecastCaption, forecastSVG, skyName } from '../weather';
import { chartCaption, chartSpot, climateChartSVG, swingText, type ClimateChart } from '../climatechart';
import { countryReadout, formatPeople, placeNear, sightNear } from '../countries';
import { eraReadout, eraRows, eraTowns } from '../history';
import { MONTHS } from '../months';
import { HAZARD_KEYS, hazardReadout } from '../nature';
import { depositNear, RESOURCE_KEYS, resourceReadout } from '../resources';
import { sampleCategory, sampleScalar, type Layer } from '../textures';
import { townTradeNear, wealthText } from '../trade';
import { dialectReadout } from '../tongues';
import { tideText } from '../calendar';
import { relicNear, townPastLine, townPastNear } from '../chronicle';
import { localTime, localTimeText } from '../daytime';
import { moonAltitude, skyText } from '../moons';
import { moonShade, moonShadeText, shadowNow, starCover, starCoverText } from '../eclipses';
import { diplomacyReadout } from '../diplomacy';
import { eraDiplomacyReadout, eraTongueReadout } from '../erastate';
import { noteNear } from '../notes';
import { Probe } from '../ui/probe';
import { densityText, heightText, rainText, tempText, unitSystem } from '../units';
import type { App } from './app';
import { LIMITS, RAD, UNSCORED } from './constants';
import { el } from './dom';

/** The width of the layers the readout samples. */
export const PROBE_SIZE = 1024; // plenty for a readout, and small to download
/** The layers the readout samples, each loaded on its own after the picture. */
export type ProbeData = {
  temp: Layer | null;
  rain: Layer | null;
  rainScale: number;
  /** 'mm/yr', or 'mm/month' when a month is read. */
  rainUnit: string;
  biome: Layer | null;
  zone: Layer | null;
  ice: Layer | null;
  people: Layer | null;
  /** The wealth index; only loaded on the Wealth layer. */
  wealth: Layer | null;
  /** The tidal range in metres; only loaded on the Tides and the ecosystems layers. */
  tide: Layer | null;
  /** The daily swing of the temperature, °C; missing on a climate that does not know it. */
  swing: Layer | null;
  /** The sky of the clock's day, by id; only loaded on the Weather layer. */
  sky: Layer | null;
  culture: Layer | null;
  score: Layer | null;
  limit: Layer | null;
  /** How much of each resource there is, 0 to 1; only loaded on the Resources layer. */
  ore: Layer | null;
  coal: Layer | null;
  salt: Layer | null;
  soil: Layer | null;
  faith: Layer | null;
  /** Who speaks what; only loaded on the Languages layer. */
  dialect: Layer | null;
  /** Countries and disputed land; only loaded on the Diplomacy layer. */
  diplomacy: Layer | null;
  volcano: Layer | null;
  earthquake: Layer | null;
  cyclone: Layer | null;
  flood: Layer | null;
  eco: Layer | null;
  country: Layer | null;
  plate: Layer | null;
  plateStage: string;
  climateStage: string;
};

export interface ProbeReadout {
  /** Reads the spot under the pointer, or at the pin, before the next frame. */
  queueProbe(): void;
  /** The chart of the final climate at a place, degrees; null where there is none. */
  loadChart(lonDeg: number, latDeg: number): Promise<ClimateChart | null>;
}

/** The readout under the pointer or at the pin: what the layers say of one spot, and the year's climate there. */
export function createProbe(app: App): ProbeReadout {
  const { view, world, shown, state, manifest, historyNow, eraShown, atPresent, dropPin } = app;
  const { canvas } = app.scene;

  const probe = new Probe(el('probe'));
  let pointer: { x: number; y: number } | null = null;

  // ---- climate charts: the year at a place, asked of the server one place at a time ----
  const charts = new Map<string, ClimateChart | null>();
  const chartLoads = new Map<string, Promise<ClimateChart | null>>();
  /** The chart of the final climate at a place, degrees; null where there is none (no months, or the server could not say). */
  function loadChart(lonDeg: number, latDeg: number): Promise<ClimateChart | null> {
    const key = world.keys.climate;
    if (!key || manifest('climate')?.months !== MONTHS) return Promise.resolve(null);
    const spot = `${key}/${chartSpot(lonDeg, latDeg)}`;
    if (charts.has(spot)) return Promise.resolve(charts.get(spot)!);
    let load = chartLoads.get(spot);
    if (!load) {
      load = api.climate(key, lonDeg, latDeg).then(
        (c) => c,
        () => null,
      );
      chartLoads.set(spot, load);
      void load.then((c) => {
        chartLoads.delete(spot);
        // A few hundred charts are plenty to keep: the oldest go first.
        if (charts.size > 500) charts.delete(charts.keys().next().value!);
        charts.set(spot, c);
      });
    }
    return load;
  }
  let chartTimer: number | undefined;
  let chartWanted = '';
  /** The chart for the readout: at once when it is known, else asked for once the pointer rests (undefined meanwhile). */
  function probeChart(lonDeg: number, latDeg: number): ClimateChart | null | undefined {
    const key = world.keys.climate;
    if (!key || manifest('climate')?.months !== MONTHS) return null;
    const spot = `${key}/${chartSpot(lonDeg, latDeg)}`;
    if (charts.has(spot)) return charts.get(spot)!;
    if (chartWanted !== spot) {
      chartWanted = spot;
      window.clearTimeout(chartTimer);
      chartTimer = window.setTimeout(() => {
        if (chartWanted === spot) void loadChart(lonDeg, latDeg).then(() => queueProbe());
      }, 140);
    }
    return undefined;
  }

  // ---- the weather of the clock's day and the week after it, asked for like the charts ----
  /** The days of weather the readout shows from the clock's day on. */
  const FORECAST_DAYS = 7;
  const forecasts = new Map<string, Forecast | null>();
  let forecastTimer: number | undefined;
  let forecastWanted = '';
  /** The forecast for the readout: at once when it is known, else asked for once the pointer rests (undefined meanwhile); null where there is no weather. */
  function probeForecast(lonDeg: number, latDeg: number): Forecast | null | undefined {
    const key = world.keys.climate;
    if (!key || manifest('climate')?.months !== MONTHS) return null;
    const day = Math.max(0, Math.round(view.clockDay));
    // The great storms need the hazards: a forecast from before they were mapped is asked for again.
    const spot = `${key}/${manifest('nature') ? world.keys.nature : ''}/${day}/${chartSpot(lonDeg, latDeg)}`;
    if (forecasts.has(spot)) return forecasts.get(spot)!;
    if (forecastWanted !== spot) {
      forecastWanted = spot;
      window.clearTimeout(forecastTimer);
      forecastTimer = window.setTimeout(() => {
        if (forecastWanted !== spot) return;
        api.weather(key, lonDeg, latDeg, day, FORECAST_DAYS).then(
          (f) => f,
          () => null,
        ).then((f) => {
          if (forecasts.size > 500) forecasts.delete(forecasts.keys().next().value!);
          forecasts.set(spot, f);
          queueProbe();
        });
      }, 140);
    }
    return undefined;
  }

  // ---- what lives at the spot, asked for like the charts ----
  const livings = new Map<string, WildlifeAt>();
  let livingTimer: number | undefined;
  let livingWanted = '';
  /** The beasts and plants for the readout: at once when known, else asked for once the pointer rests (undefined meanwhile). */
  function probeWildlife(lonDeg: number, latDeg: number): WildlifeAt | undefined {
    const key = world.keys.countries;
    if (!key || !manifest('countries')?.countries) return { species: [] };
    const spot = `${key}${fantasyTag()}/${chartSpot(lonDeg, latDeg)}`;
    if (livings.has(spot)) return livings.get(spot)!;
    if (livingWanted !== spot) {
      livingWanted = spot;
      window.clearTimeout(livingTimer);
      livingTimer = window.setTimeout(() => {
        if (livingWanted !== spot) return;
        api.wildlifeAt(key, lonDeg, latDeg).then(
          (at) => at,
          (): WildlifeAt => ({ species: [] }),
        ).then((list) => {
          if (livings.size > 500) livings.delete(livings.keys().next().value!);
          livings.set(spot, list);
          queueProbe();
        });
      }, 140);
    }
    return undefined;
  }

  function readProbe(): void {
    const { elevation, sea } = shown;
    const hovered = pointer ? app.scene.pick(pointer.x, pointer.y) : null;
    const at = hovered ?? state.pin;
    if (!at || !elevation) return probe.hide();
    const [lon, lat] = at;
    const rows: [string, string][] = [];
    const height = sampleScalar(elevation, lon, lat) - sea;
    rows.push([height >= 0 ? 'Height' : 'Depth', heightText(Math.abs(height))]);
    if (state.probeData.temp) rows.push(['Temperature', tempText(sampleScalar(state.probeData.temp, lon, lat))]);
    // Warm afternoons and cold nights: how far a day swings about that mean.
    if (state.probeData.temp && state.probeData.swing) {
      const swing = sampleScalar(state.probeData.swing, lon, lat);
      // With the night side on there is an hour of the day at the place, and a temperature that goes with it.
      const hour = view.night && state.frameIndex === null ? localTime(app.scene.sunLonNow(), lon) : null;
      if (swing >= 0.25) rows.push(['Day and night', swingText(sampleScalar(state.probeData.temp, lon, lat), swing, hour)]);
    }
    // The weather of the clock's day, while the clock is out: with the night side on, or on the Weather layer.
    const clockOut = state.frameIndex === null && (view.night || view.layer === 'weather');
    const forecast = clockOut ? probeForecast(lon / RAD, lat / RAD) : null;
    if (forecast?.days.length) {
      rows.push(['Weather', dayText(forecast.days[0], view.night ? localTime(app.scene.sunLonNow(), lon) : null)]);
    } else if (clockOut && state.probeData.sky) {
      const sky = skyName(sampleCategory(state.probeData.sky, lon, lat));
      if (sky) rows.push(['Weather', sky]);
    }
    if (state.probeData.rain) rows.push(['Rain', `${rainText(Math.max(0, sampleScalar(state.probeData.rain, lon, lat)) * state.probeData.rainScale)}${state.probeData.rainUnit.replace('mm', '')}`]);
    if (state.probeData.biome) {
      const id = sampleCategory(state.probeData.biome, lon, lat);
      const biome = world.manifests.get('biomes')?.biomes?.find((b) => b.id === id);
      if (biome) rows.push(['Biome', biome.name]);
    }
    // What lives there, on the layers that are about it.
    if ((view.layer === 'realms' || view.layer === 'biomes') && state.frameIndex === null && atPresent()) {
      const living = probeWildlife(lon / RAD, lat / RAD);
      for (const row of wildlifeRows(living?.species ?? [])) rows.push(row);
      // What people keep there, what they hunted out, and the lair they speak of.
      for (const row of pastRows(living)) rows.push(row);
    }
    if (state.probeData.zone && height >= 0) {
      const id = sampleCategory(state.probeData.zone, lon, lat);
      const zone = world.manifests.get(state.probeData.climateStage)?.koppen?.find((k) => k.id === id);
      if (zone) rows.push(['Climate', `${zone.code} · ${zone.name}`]);
    }
    if (state.probeData.ice && height >= 0) {
      const ice = sampleScalar(state.probeData.ice, lon, lat);
      if (ice > 1) rows.push(['Ice', `${heightText(ice)} thick`]);
    }
    if (state.probeData.score && state.probeData.limit && height >= 0) {
      const id = sampleCategory(state.probeData.limit, lon, lat);
      const factor = LIMITS.find((l) => l.id === id);
      if (factor) {
        const score = Math.min(1, Math.max(0, sampleScalar(state.probeData.score, lon, lat)));
        rows.push(['Habitability', `${score.toFixed(2)} · limited by ${factor.name.toLowerCase()}`]);
      } else if (id === UNSCORED.id) {
        rows.push(['Habitability', 'not scored']);
      }
    }
    if (height >= 0 && RESOURCE_KEYS.every((key) => state.probeData[key])) {
      const amounts = Object.fromEntries(RESOURCE_KEYS.map((key) => [key, sampleScalar(state.probeData[key]!, lon, lat)]));
      rows.push(['Resources', resourceReadout(amounts)]);
    }
    if (HAZARD_KEYS.every((key) => state.probeData[key])) {
      const risk = Object.fromEntries(HAZARD_KEYS.map((key) => [key, sampleScalar(state.probeData[key]!, lon, lat)]));
      rows.push(['Hazards', hazardReadout(risk)]);
    }
    if (state.probeData.faith && height >= 0) {
      const id = sampleCategory(state.probeData.faith, lon, lat);
      const faith = world.manifests.get('faiths')?.faiths?.faiths[id - 1];
      if (faith && id > 0 && id < 255) rows.push(['Faith', faith.name]);
    }
    if (state.probeData.dialect && height >= 0) {
      const tongues = world.manifests.get('chronicle')?.chronicle?.tongues;
      const line = tongues ? dialectReadout(tongues, sampleCategory(state.probeData.dialect, lon, lat)) : null;
      if (line) rows.push(['Language', line]);
    }
    if (state.probeData.diplomacy && height >= 0) {
      const diplomacy = world.manifests.get('chronicle')?.chronicle?.diplomacy;
      const countries = world.manifests.get('countries')?.countries;
      const line = diplomacy && countries ? diplomacyReadout(diplomacy, sampleCategory(state.probeData.diplomacy, lon, lat), countries, app.places.card.country) : null;
      if (line) rows.push(['Diplomacy', line]);
    }
    if (state.probeData.eco) {
      const id = sampleCategory(state.probeData.eco, lon, lat);
      const eco = world.manifests.get('nature')?.ecosystems?.find((d) => d.id === id);
      if (eco) rows.push(['Ecosystem', eco.name]);
    }
    const era = eraShown();
    const past = era !== null ? historyNow() : undefined;
    if (state.probeData.country && height >= 0 && past) {
      // The layer read is that of the era: its states, and their seats.
      const stateId = sampleCategory(state.probeData.country, lon, lat);
      const text = eraReadout(past, era!, stateId);
      if (text) rows.push(['State', text]);
      // On the Diplomacy layer: how the state stood then, or how it stood to the one on the card.
      const stood = view.layer === 'diplomacy' ? eraDiplomacyReadout(past, era!, stateId, app.places.card.polity) : null;
      if (stood) rows.push(['Diplomacy', stood]);
      // The seat or the town of the time, at its size then.
      const place = placeNear((lon * 180) / Math.PI, (lat * 180) / Math.PI, eraRows(past, era!), eraTowns(past, era!));
      if (place) rows.push(place.includes(' · capital of ') ? ['Seat', place.replace(/ · capital of /, ' · seat of ')] : ['Town', place]);
    } else if (state.probeData.country && height >= 0) {
      const political = world.manifests.get('countries');
      const text = countryReadout(sampleCategory(state.probeData.country, lon, lat), political?.countries ?? []);
      if (text) rows.push(['Country', text]);
      const place = placeNear((lon * 180) / Math.PI, (lat * 180) / Math.PI, political?.countries ?? [], political?.cities ?? []);
      if (place) rows.push(['City', place]);
      // What the town has been through, where the chronicle tells it.
      const townPast = place ? townPastNear(world.manifests.get('chronicle')?.chronicle, (lon * 180) / Math.PI, (lat * 180) / Math.PI) : null;
      if (townPast) rows.push(['Past', townPastLine(townPast)]);
    }
    if (state.probeData.culture && height >= 0 && view.layer === 'languages' && past) {
      // The tongue the people of this land spoke in the era shown.
      const line = eraTongueReadout(world.manifests.get('countries')?.cultures ?? [], sampleCategory(state.probeData.culture, lon, lat), past.eras[era!].yearsAgo);
      if (line) rows.push(['Language', line]);
    } else if (state.probeData.culture && height >= 0) {
      const id = sampleCategory(state.probeData.culture, lon, lat);
      const culture = world.manifests.get('countries')?.cultures?.find((c) => c.id === id);
      rows.push(['Culture', culture ? `${withRace(culture.name, raceOf(peoplesNow(app), culture.id))} · ${formatPeople(culture.speakers)} speakers` : 'none']);
    }
    if (view.sights && state.frameIndex === null) {
      const sight = sightNear((lon * 180) / Math.PI, (lat * 180) / Math.PI, world.manifests.get('countries')?.sights ?? []);
      if (sight) rows.push(['Sight', sight]);
      // A lair is marked with the sights of the world as it is today.
      const lair = atPresent() ? lairNear(bestiaryNow(app)?.lairs, (lon * 180) / Math.PI, (lat * 180) / Math.PI) : undefined;
      if (lair) rows.push(['Lair', lairBrief(lair)]);
    }
    {
      const pins = app.tools.notesNow();
      const hit = pins[noteNear(pins, (lon * 180) / Math.PI, (lat * 180) / Math.PI, 0.8)];
      if (hit && state.frameIndex === null) rows.push(['Note', hit.text ? `${hit.title} · ${hit.text.replace(/\n+/g, ' ')}` : hit.title]);
    }
    if (atPresent() && (view.sights || view.layer === 'religion')) {
      const relic = relicNear(world.manifests.get('chronicle')?.chronicle, (lon * 180) / Math.PI, (lat * 180) / Math.PI, view.layer === 'religion');
      if (relic && (relic[0] !== 'Ruin' || view.sights)) rows.push(relic);
    }
    if (view.deposits && atPresent()) {
      const political = world.manifests.get('countries');
      const deposit = depositNear((lon * 180) / Math.PI, (lat * 180) / Math.PI, political?.deposits ?? [], political?.countries ?? []);
      if (deposit) rows.push(['Deposit', deposit]);
    }
    if (state.probeData.people && height >= 0) {
      const density = Math.max(0, sampleScalar(state.probeData.people, lon, lat));
      rows.push(['People', densityText(density)]);
    }
    if (view.night && state.frameIndex === null) {
      rows.push(['Local time', localTimeText(app.scene.sunLonNow(), app.scene.globe.declination, lon, lat, Number(app.params.dayLength) || 24)]);
      // Which moons stand over the place, and in what phase.
      const moons = app.scene.moonsNow();
      const sky = skyText(moons, lon, lat);
      if (sky) rows.push(['Sky', sky]);
      // An eclipse as the place sees it: the star behind a moon, or a moon that is up in the planet's shadow.
      const calendar = app.manifest('nature')?.calendar;
      const time = app.scene.timeNow();
      const cover = starCover(shadowNow(calendar, time), app.scene.sunLonNow(), app.scene.globe.declination, lon, lat);
      if (cover) rows.push(['Eclipse', starCoverText(cover, moons.length)]);
      for (const m of moons) {
        const dark = moonAltitude(m, lon, lat) > 0 ? moonShadeText(moonShade(calendar, m.k, time), moons.length, m.k) : '';
        if (dark) rows.push(['Eclipse', dark]);
      }
    }
    if (state.probeData.tide) {
      const range = sampleScalar(state.probeData.tide, lon, lat);
      if (range >= 0.15) rows.push(['Tide', `${tideText(range)} from low water to high`]);
    }
    if (state.probeData.wealth && height >= 0) {
      const trade = app.tradeNow();
      const index = sampleScalar(state.probeData.wealth, lon, lat);
      if (index >= 1) rows.push(['Wealth', `${wealthText(index)} · the world’s mean is 100`]);
      const town = townTradeNear((lon * 180) / Math.PI, (lat * 180) / Math.PI, trade?.trade?.towns, trade?.goods ?? []);
      if (town) rows.push(['Market', town]);
    }
    if (state.probeData.plate) {
      const id = sampleCategory(state.probeData.plate, lon, lat);
      const plate = world.manifests.get(state.probeData.plateStage)?.plates?.find((p) => p.id === id);
      rows.push(['Plate', plate ? `${id} · ${plate.continental ? 'continental' : 'oceanic'}` : String(id)]);
    }
    probe.show(lon, lat, rows, !hovered);
    if (forecast?.days.length) probe.setForecast(`${unitSystem()}/${forecast.lon},${forecast.lat}/${forecast.days[0].day}`, forecastSVG(forecast.days), `The week from day ${forecast.days[0].day + 1} · ${forecastCaption(forecast.days)}`);
    else probe.setForecast('', null);
    // The year at this place, while the world on screen is the finished one.
    const chart = state.frameIndex === null ? probeChart(lon / RAD, lat / RAD) : null;
    if (chart === null) probe.setChart('', null);
    else if (chart) probe.setChart(`${unitSystem()}/${chart.lon},${chart.lat}`, climateChartSVG(chart), chartCaption(chart));
  }

  let probeQueued = false;
  const queueProbe = () => {
    if (probeQueued) return;
    probeQueued = true;
    requestAnimationFrame(() => {
      probeQueued = false;
      readProbe();
    });
  };
  canvas.addEventListener('pointermove', (e) => {
    pointer = e.pointerType === 'touch' ? null : { x: e.offsetX, y: e.offsetY };
    queueProbe();
  });
  canvas.addEventListener('pointerleave', () => {
    pointer = null;
    queueProbe();
  });
  el('probe').addEventListener('click', () => {
    dropPin();
    queueProbe();
  });

  return { queueProbe, loadChart };
}
