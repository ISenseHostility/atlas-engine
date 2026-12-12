import type * as THREE from 'three';
import { api, type Manifest } from '../api/client';
import { SWING_MAX } from '../climatechart';
import { bordersVisible } from '../countries';
import { faithLayer, faithStep } from '../faiths';
import { eraAt, eraLayer } from '../history';
import { stateOf } from '../erastate';
import { lampFactor } from '../daytime';
import { lightsTexture } from '../lights';
import { monthLayer, MONTHS, monthSeason } from '../months';
import { HAZARD_KEYS } from '../nature';
import { RESOURCE_KEYS } from '../resources';
import { paletteTexture, patternMapTexture } from '../shading';
import type { Layer } from '../textures';
import type { App } from './app';
import { ELEVATION } from './constants';
import { chooseLayer } from './layers';
import { PROBE_SIZE, type ProbeData } from './probe';

export interface Display {
  /** Draws the world again before the next frame: the terrain, the layer over it, its key and the overlays. */
  queueDisplay(): void;
  /** Resolves once the picture shows what was last asked of it: nothing queued, nothing still loading. */
  settled(): Promise<void>;
}

/** What is on screen: loads the textures the view asks for and hands them to the shader. */
export function createDisplay(app: App): Display {
  const { params, view, world, shown, state, manifest, layerURL, historyNow, radiusKm, monthNow } = app;
  const { setStatus, statusEl } = app.status;
  const { uniforms, store, legend } = app.scene;

  const noLights = uniforms.uLights.value as THREE.Texture;
  let lamps: { key: string; roads: boolean; texture: THREE.Texture } | null = null;
  /** The lamplight of this world's night side, drawn once per world, and again when its trade is known: the better off a country, the brighter it burns. */
  function lamplight(political: Manifest, people: Layer, owner: Layer | null): THREE.Texture {
    const withRoads = state.roads?.key === political.key;
    const trade = owner ? app.tradeNow() : undefined;
    const key = `${political.key}/${trade?.trade ? trade.key : ''}`;
    if (lamps?.key !== key || lamps.roads !== withRoads) {
      lamps?.texture.dispose();
      const peak = Math.max(((political.stats ?? {}) as { peakDensity?: number }).peakDensity ?? 0, 1);
      const bright = new Map<number, number>();
      for (const c of trade?.trade?.countries ?? []) if (c.wealth) bright.set(c.id, lampFactor(c.wealth));
      const texture = lightsTexture({
        people,
        peakDensity: peak,
        countries: political.countries ?? [],
        cities: political.cities ?? [],
        roads: withRoads ? state.roads!.data : [],
        bright,
        owner: owner ?? undefined,
      });
      lamps = { key, roads: withRoads, texture };
    }
    return lamps.texture;
  }

  /** Sea level for a live drift frame the server sent no level with: the height that leaves the target land share above water. */
  function estimateSea(layer: Layer): number {
    const bins = new Float64Array(700);
    let total = 0;
    const values = layer.values!;
    for (let y = 0; y < layer.height; y++) {
      const weight = Math.cos(((y + 0.5) / layer.height - 0.5) * Math.PI);
      for (let x = 0; x < layer.width; x += 2) {
        const b = Math.max(0, Math.min(699, Math.floor((values[y * layer.width + x] + 8000) / 20)));
        bins[b] += weight;
        total += weight;
      }
    }
    let acc = 0;
    const target = total * (1 - Number(params.landPct) / 100);
    for (let b = 0; b < bins.length; b++) {
      if ((acc += bins[b]) >= target) return -8000 + (b + 1) * 20;
    }
    return 0;
  }

  let displayGeneration = 0;
  let notice = ''; // the "this layer is not available" line currently shown, if any

  async function updateDisplay(): Promise<void> {
    const generation = ++displayGeneration;
    // The month scrubber is there while this world's final climate has months, and the star follows the month.
    app.controls.toolbar.setMonths(manifest('climate')?.months === MONTHS);
    app.scene.applySun();
    const radius = radiusKm();
    const driftFrames = manifest('drift')?.frames;
    const frameCount = driftFrames ? driftFrames.count : world.liveMyr.length;
    const scrubbing = state.frameIndex !== null && world.keys.drift !== undefined && state.frameIndex < frameCount;
    // The history on the timeline: an era of the past is drawn from its own layer, and today in the history's colours.
    const history = state.timelineMode === 'history' && !scrubbing ? historyNow() : undefined;
    const era = history ? eraAt(history, state.eraIndex) : null;
    const eraURL = history && era !== null ? layerURL('history', eraLayer(era)) : null;

    let source = '';
    let elevationURL: string;
    let normalURL: string | null = null;
    let maskURL: string | null = null;
    let sea = Number.NaN;
    if (scrubbing) {
      source = 'frame';
      elevationURL = api.frameURL(world.keys.drift, state.frameIndex!, 'elevation');
      if (driftFrames) sea = driftFrames.seaLevel[state.frameIndex!];
      else sea = world.liveSea[state.frameIndex!] ?? Number.NaN;
    } else {
      source = ['erosion', 'surface', 'drift', 'plates', 'supercontinent'].find((s) => manifest(s)) ?? '';
      if (!source) return;
      elevationURL = layerURL(source, 'elevation');
      normalURL = layerURL(source, 'normals');
      if (source === 'erosion') sea = manifest('erosion')!.seaLevel ?? 0;
      else if (source === 'surface') sea = manifest('sealevel')?.seaLevel ?? manifest('drift')?.seaLevel ?? Number.NaN;
      else if (source === 'drift') sea = manifest('drift')!.seaLevel ?? Number.NaN;
      if (source === 'erosion' && manifest('hydrology')) maskURL = layerURL('hydrology', 'mask');
    }

    // The layer drawn on top of the terrain.
    const climate = manifest('climate') ? 'climate' : manifest('climate1') ? 'climate1' : '';
    const tectonic = manifest('drift') ? 'drift' : manifest('plates') ? 'plates' : '';
    const season = view.season;
    // A drift frame has no climate, and so no months.
    const month = scrubbing ? null : monthNow();
    const { snow, mode, dataURL, dataInfo, catURL, palette, glyphs, missing, landOnly, drawLegend } = chooseLayer(app, { scrubbing, source, month, history, era, eraURL, climate, tectonic });
    let windURL: string | null = null;
    let currentURL: string | null = null;

    // Moving air and water: the flow layers shade by one of them, and the Wind and Currents switches draw them over any layer.
    if (climate && !scrubbing) {
      if (view.flow || view.layer === 'wind') windURL = layerURL(climate, season === 'B' ? 'windB' : 'windA');
      if (view.currents || view.layer === 'currents') currentURL = layerURL(climate, 'current');
    }

    // Very large textures take a few seconds to render, download and decode.
    const loading = `Loading ${view.textureSize} × ${view.textureSize / 2} textures…`;
    const slow = window.setTimeout(() => {
      if (!state.job && generation === displayGeneration) setStatus(loading);
    }, 600);
    const loaded = () => {
      window.clearTimeout(slow);
      if (statusEl.textContent === loading) setStatus('');
    };
    try {
      // Country borders, on the Countries layer and wherever the Borders switch is on.
      const political = manifest('countries');
      const borders = bordersVisible(view.borders, view.layer, !!political?.countries, scrubbing);
      // The same layer outlines the country whose card is open. In an era of the past the borders are the era's.
      const outlined = app.places.card.country !== null && !scrubbing && !eraURL && !!political?.countries;
      // In an era of the past the state on the card is outlined from the era's own layer.
      const pickedState = history && era !== null && eraURL && app.places.card.polity !== null ? stateOf(history, era, app.places.card.polity) : undefined;
      const borderURL = borders || outlined || pickedState ? (eraURL ?? layerURL('countries', 'country')) : null;
      // The night side is lit from where the people live, which is where they live today.
      const lit = view.night && !scrubbing && !eraURL && !!political?.layers.some((l) => l.name === 'population');
      const peopleURL = lit ? api.layerURL(world.keys.countries, 'population', 2048) : null;
      // Whose land each lamp stands on, so a rich country can burn brighter than a poor one.
      const ownerURL = lit && app.tradeNow()?.trade ? api.layerURL(world.keys.countries, 'country', 2048) : null;
      // Clouds: the rain of the month picked (or the year's), and the wind of its half-year.
      const cloudy = view.clouds && !!climate && !scrubbing;
      const cloudMonth = month;
      const cloudHalf = cloudMonth !== null ? monthSeason(cloudMonth) : season === 'B' ? 'B' : 'A';
      const cloudRainURL = cloudy ? api.layerURL(world.keys[climate], cloudMonth !== null ? monthLayer('precipitation', cloudMonth) : 'precipitationAnnual', 1024) : null;
      const cloudWindURL = cloudy ? api.layerURL(world.keys[climate], `wind${cloudHalf}`, 1024) : null;
      const [cloudRain, cloudWind] = await Promise.all([
        cloudRainURL ? store.load(cloudRainURL, { min: 0, max: cloudMonth !== null ? 2000 : 8000 }).catch(() => null) : null,
        cloudWindURL ? store.load(cloudWindURL, { min: -1, max: 1 }).catch(() => null) : null,
      ]);
      const [elevation, normal, mask, data, cat, wind, current, border, people, owner] = await Promise.all([
        store.load(elevationURL, ELEVATION),
        normalURL ? store.load(normalURL, { min: -1, max: 1 }) : null,
        maskURL ? store.load(maskURL, { min: 0, max: 255 }) : null,
        dataURL ? store.load(dataURL, dataInfo) : null,
        catURL ? store.load(catURL, { min: 0, max: 255 }) : null,
        windURL ? store.load(windURL, { min: -1, max: 1 }) : null,
        currentURL ? store.load(currentURL, { min: -1, max: 1 }) : null,
        borderURL ? store.load(borderURL, { min: 0, max: 255 }) : null,
        peopleURL ? store.load(peopleURL, { min: 0, max: 4, log: true }) : null,
        ownerURL ? store.load(ownerURL, { min: 0, max: 255 }).catch(() => null) : null,
      ]);
      loaded();
      if (generation !== displayGeneration) return; // a newer request won
      if (Number.isNaN(sea)) sea = estimateSea(elevation);
      uniforms.uElev.value = elevation.texture;
      uniforms.uElevTexel.value = 1 / elevation.width;
      uniforms.uSeaLevel.value = sea;
      uniforms.uRadius.value = radius * 1000;
      uniforms.uHasNormal.value = normal ? 1 : 0;
      if (normal) uniforms.uNormal.value = normal.texture;
      uniforms.uHasMask.value = mask ? 1 : 0;
      if (mask) uniforms.uMask.value = mask.texture;
      if (data) uniforms.uData.value = data.texture;
      if (cat) uniforms.uCat.value = cat.texture;
      const shadeBy = view.layer === 'currents' ? current : wind;
      if (shadeBy) uniforms.uVec.value = shadeBy.texture;
      if (palette) {
        (uniforms.uPalette.value as THREE.Texture).dispose();
        uniforms.uPalette.value = paletteTexture(palette);
      }
      (uniforms.uPatternMap.value as THREE.Texture).dispose();
      uniforms.uPatternMap.value = patternMapTexture(glyphs ?? new Map());
      uniforms.uMode.value = mode;
      uniforms.uSnow.value = snow && data ? 1 : 0;
      uniforms.uLandOnly.value = landOnly ? 1 : 0;
      if (border) uniforms.uBorder.value = border.texture;
      uniforms.uBorders.value = border && borders ? 1 : 0;
      uniforms.uSelected.value = border && outlined ? app.places.card.country : border && pickedState ? pickedState.id : -1;
      uniforms.uLights.value = people && political ? lamplight(political, people, owner) : noLights;
      state.cloudsReady = !!cloudRain;
      if (cloudRain) {
        uniforms.uCloudRain.value = cloudRain.texture;
        // A month's rain is per month: ×12 reads it on the yearly scale.
        uniforms.uCloudRainScale.value = cloudMonth !== null ? 12 : 1;
      }
      uniforms.uCloudHasWind.value = cloudWind ? 1 : 0;
      if (cloudWind) uniforms.uCloudWind.value = cloudWind.texture;
      uniforms.uClouds.value = view.clouds && state.cloudsReady ? 1 : 0;
      Object.assign(shown, { elevation, sea, radiusKm: radius, wind, current, source, borders: borders && border !== null, countryLayer: border !== null });
      if (missing) {
        legend.hide();
        if (!state.job) setStatus((notice = missing));
      } else {
        drawLegend(cat, elevation, sea);
        if (notice && statusEl.textContent === notice) setStatus('');
        notice = '';
      }
      app.scene.rebuildOverlays();

      // What the readout under the pointer can report here. These load on their own, after the picture.
      const next: ProbeData = {
        temp: null,
        rain: null,
        rainScale: month !== null || season === 'annual' ? 1 : 2,
        rainUnit: month !== null ? 'mm/month' : 'mm/yr',
        biome: null,
        zone: null,
        ice: null,
        people: null,
        wealth: null,
        tide: null,
        swing: null,
        sky: null,
        culture: null,
        score: null,
        limit: null,
        ore: null,
        coal: null,
        salt: null,
        soil: null,
        faith: null,
        diplomacy: null,
        dialect: null,
        volcano: null,
        earthquake: null,
        cyclone: null,
        flood: null,
        eco: null,
        country: null,
        plate: null,
        plateStage: tectonic,
        climateStage: climate,
      };
      state.probeData = next;
      type Slot =
        | 'temp'
        | 'rain'
        | 'biome'
        | 'zone'
        | 'ice'
        | 'people'
        | 'wealth'
        | 'tide'
        | 'swing'
        | 'sky'
        | 'culture'
        | 'score'
        | 'limit'
        | 'ore'
        | 'coal'
        | 'salt'
        | 'soil'
        | 'faith'
        | 'diplomacy'
        | 'dialect'
        | 'volcano'
        | 'earthquake'
        | 'cyclone'
        | 'flood'
        | 'eco'
        | 'country'
        | 'plate';
      const want = (slot: Slot, stage: string, layer: string, info: { min: number; max: number; log?: boolean }) => {
        store.load(api.layerURL(world.keys[stage], layer, PROBE_SIZE), info).then(
          (loadedLayer) => {
            next[slot] = loadedLayer;
            if (state.probeData === next) app.probe.queueProbe();
          },
          () => undefined,
        );
      };
      if (!scrubbing) {
        // The sky of the clock's day, read out at once while the forecast for the spot is on its way.
        if (view.layer === 'weather' && catURL && !missing) {
          store.load(api.weatherLayerURL(world.keys.climate, Math.round(view.clockDay), PROBE_SIZE, world.keys.nature && manifest('nature') ? world.keys.nature : ''), { min: 0, max: 255 }).then(
            (loadedLayer) => {
              next.sky = loadedLayer;
              if (state.probeData === next) app.probe.queueProbe();
            },
            () => undefined,
          );
        }
        if (climate) {
          if (month !== null) {
            want('temp', climate, monthLayer('temperature', month), { min: -80, max: 80 });
            want('rain', climate, monthLayer('precipitation', month), { min: 0, max: 2000 });
          } else {
            want('temp', climate, `temperature${season === 'annual' ? 'Mean' : season}`, { min: -80, max: 80 });
            want('rain', climate, `precipitation${season === 'annual' ? 'Annual' : season}`, { min: 0, max: 8000 });
          }
          // How far a day swings about the mean, where the climate knows it.
          if (manifest(climate)?.layers.some((l) => l.name === 'temperatureSwing')) want('swing', climate, 'temperatureSwing', { min: 0, max: SWING_MAX });
          // These two only matter on their own layers; the others are read out everywhere.
          if (view.layer === 'koppen' && manifest(climate)?.koppen) want('zone', climate, 'koppen', { min: 0, max: 255 });
          if (view.layer === 'ice') want('ice', climate, 'ice', { min: 0, max: 4000 });
        }
        if (manifest('biomes')?.biomes) want('biome', 'biomes', 'biome', { min: 0, max: 255 });
        if (manifest('habitability')) {
          want('score', 'habitability', 'habitability', { min: 0, max: 1 });
          want('limit', 'habitability', 'limit', { min: 0, max: 255 });
        }
        // What lies under the pointer is only read out on the Resources layer.
        if (view.layer === 'resources' && manifest('resources')?.resources) {
          for (const key of RESOURCE_KEYS) want(key, 'resources', key, { min: 0, max: 1 });
        }
        const faiths = manifest('faiths')?.faiths;
        if (faiths?.steps.length) want('faith', 'faiths', faithLayer(faithStep(faiths, era)), { min: 0, max: 255 });
        if (view.layer === 'languages' && era === null && manifest('chronicle')?.layers.some((l) => l.name === 'dialect')) want('dialect', 'chronicle', 'dialect', { min: 0, max: 255 });
        // Who stands where is read out on the Diplomacy layer, which is of today.
        if (view.layer === 'diplomacy' && era === null && manifest('chronicle')?.layers.some((l) => l.name === 'diplomacy')) want('diplomacy', 'chronicle', 'diplomacy', { min: 0, max: 255 });
        // The dangers are read out on the Hazards layer; a reef, kelp, mangroves or permafrost everywhere.
        if (manifest('nature')?.hazards) {
          if (view.layer === 'hazards') for (const key of HAZARD_KEYS) want(key, 'nature', key, { min: 0, max: 1 });
          want('eco', 'nature', 'ecosystem', { min: 0, max: 255 });
        }
        if (era !== null) want('country', 'history', eraLayer(era), { min: 0, max: 255 });
        else if (manifest('countries')?.countries) want('country', 'countries', 'country', { min: 0, max: 255 });
        // The peoples are read out on their own layer, and on the Languages layer in an era of the past, which is drawn from them.
        if ((view.layer === 'culture' || (view.layer === 'languages' && era !== null)) && manifest('countries')?.cultures?.length) want('culture', 'countries', 'culture', { min: 0, max: 255 });
        if (view.layer === 'population' && manifest('countries')?.layers.some((l) => l.name === 'population')) {
          want('people', 'countries', 'population', { min: 0, max: 4, log: true });
        }
        if ((view.layer === 'tides' || view.layer === 'ecosystems') && manifest('nature')?.layers.some((l) => l.name === 'tide')) want('tide', 'nature', 'tide', { min: 0, max: 16 });
        if (view.layer === 'wealth' && app.tradeNow()?.layers.some((l) => l.name === 'wealth')) want('wealth', app.tradeStage(), 'wealth', { min: 0, max: 600 });
        if (tectonic) want('plate', tectonic, 'plate', { min: 0, max: 255 });
      }
      app.probe.queueProbe();
    } catch (err) {
      loaded();
      if (generation === displayGeneration) setStatus((err as Error).message, 'error');
    }
  }

  let displayQueued = false;
  let drawing = 0; // updates under way: the newest, and older ones that have not yet seen they lost
  let waiting: (() => void)[] = [];
  const settle = () => {
    if (displayQueued || drawing > 0) return;
    const done = waiting;
    waiting = [];
    for (const resolve of done) resolve();
  };
  const queueDisplay = () => {
    if (displayQueued) return;
    displayQueued = true;
    requestAnimationFrame(() => {
      displayQueued = false;
      drawing++;
      void updateDisplay().finally(() => {
        drawing--;
        settle();
      });
    });
  };
  const settled = () =>
    new Promise<void>((resolve) => {
      waiting.push(resolve);
      settle();
    });

  return { queueDisplay, settled };
}
