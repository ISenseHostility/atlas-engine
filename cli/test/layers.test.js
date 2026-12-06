import assert from 'node:assert/strict';
import { test } from 'node:test';

import { layerRows, selectLayers } from '../src/layers.js';
import { parseZoom, findPlace, zoomFolder } from '../src/zoom.js';
import { fileStem, formatBytes, formatSeconds, slug } from '../src/util.js';

const layer = (name, more = {}) => ({ name, format: 'gray16', min: 0, max: 1, level: 8, ...more });
const stages = [
  { stage: 'drift', key: 'k-drift', layers: [layer('elevation'), layer('plate', { categorical: true })] },
  { stage: 'climate1', key: 'k-climate1', layers: [layer('temperatureMean'), layer('ice')] },
  { stage: 'erosion', key: 'k-erosion', layers: [layer('elevation', { min: -12000, max: 12000, unit: 'm' })] },
  { stage: 'climate', key: 'k-climate', layers: [layer('temperatureMean'), layer('ice'), layer('temperature01'), layer('temperature02'), layer('temperature03')] },
  { stage: 'biomes', key: 'k-biomes', layers: [layer('biome', { categorical: true, format: 'gray8' })] },
];
const names = (picked) => picked.map((p) => `${p.stage}.${p.layer}`);

test('a name means the last stage that has the layer', () => {
  assert.deepEqual(names(selectLayers(stages, ['elevation', 'ice'])), ['erosion.elevation', 'climate.ice']);
  assert.equal(selectLayers(stages, ['elevation'])[0].key, 'k-erosion');
});

test('a stage can be named, and * stands for anything', () => {
  assert.deepEqual(names(selectLayers(stages, ['drift.elevation'])), ['drift.elevation']);
  assert.deepEqual(names(selectLayers(stages, ['climate1:ice'])), ['climate1.ice']);
  assert.deepEqual(names(selectLayers(stages, ['climate.*'])).length, 5);
  assert.deepEqual(names(selectLayers(stages, ['temperature0*'])), ['climate.temperature01', 'climate.temperature02', 'climate.temperature03']);
  assert.deepEqual(names(selectLayers(stages, ['*.elevation'])), ['drift.elevation', 'erosion.elevation']);
});

test('all is every layer, each once, in pipeline order', () => {
  assert.equal(selectLayers(stages, ['all']).length, 11);
  assert.deepEqual(names(selectLayers(stages, ['biome', 'elevation', 'biome'])), ['erosion.elevation', 'biomes.biome']);
});

test('a name no layer has says so', () => {
  assert.throws(() => selectLayers(stages, ['biomes']), /No layer of this world is called "biomes"\. Did you mean biome\?/);
  assert.throws(() => selectLayers(stages, ['trade.wealth']), /No layer of this world is called "trade.wealth"/);
});

test('the listing folds numbered layers into one row', () => {
  const rows = layerRows(stages);
  assert.deepEqual(rows.find((r) => r[1].startsWith('temperature01')), ['climate', 'temperature01 … temperature03', 'numbers', '0 to 1']);
  assert.deepEqual(rows.find((r) => r[1] === 'biome'), ['biomes', 'biome', 'classes', '']);
  assert.deepEqual(rows.find((r) => r[0] === 'erosion'), ['erosion', 'elevation', 'numbers', '-12000 to 12000 m']);
});

test('a zoom is a point or a name, then km and pixels', () => {
  assert.deepEqual(parseZoom('12.5,-33.25'), { lon: 12.5, lat: -33.25 });
  assert.deepEqual(parseZoom('12.5, -33.25, 600, 1024'), { lon: 12.5, lat: -33.25, sizeKm: 600, size: 1024 });
  assert.deepEqual(parseZoom('Monora'), { name: 'Monora' });
  assert.deepEqual(parseZoom('Mount Stetheg,300'), { name: 'Mount Stetheg', sizeKm: 300 });
  assert.throws(() => parseZoom('12.5'), /takes "lon,lat,km" or the name of a place/);
  assert.throws(() => parseZoom('12,95'), /latitude from -90 to 90/);
  assert.throws(() => parseZoom('12,10,600,700'), /512, 768, 1024 pixels a side/);
  assert.throws(() => parseZoom('Monora,wide'), /"wide" is not a number of km/);
  assert.throws(() => parseZoom('1,2,3,512,9'), /too many parts/);
});

test('a place is found by name, towns first, whatever its accents', () => {
  const manifest = {
    countries: [{ name: 'Monora', capital: 'Ysá', lon: 10, lat: 20 }],
    cities: [{ name: 'Tor', lon: 1, lat: 2 }],
    sights: [{ name: 'Mount Tor', lon: 3, lat: 4 }],
    features: [{ name: 'Monora', lon: 50, lat: 60 }],
  };
  assert.deepEqual(findPlace(manifest, 'ysa'), { lon: 10, lat: 20, name: 'Ysá', what: 'capital' });
  assert.deepEqual(findPlace(manifest, 'TOR'), { lon: 1, lat: 2, name: 'Tor', what: 'city' });
  assert.equal(findPlace(manifest, 'mount tor').what, 'sight');
  // The sea of a name comes before the country of the same name.
  assert.equal(findPlace(manifest, 'Monora').what, 'place');
  assert.equal(findPlace(manifest, 'Nowhere'), undefined);
  assert.equal(findPlace({}, 'Tor'), undefined);
});

test('a region gets a folder of its own', () => {
  assert.equal(zoomFolder({ name: 'Ysá Môr' }, { sizeKm: 300 }), 'ysa-mor-300km');
  assert.equal(zoomFolder({ lon: 20, lat: -10 }, { lon: 20, lat: -10, sizeKm: 600 }), '10.00S-20.00E-600km');
});

test('names for files and numbers in words', () => {
  assert.equal(fileStem('terra'), 'terra');
  assert.equal(fileStem('a b/c:d'), 'a-b-c-d');
  assert.equal(fileStem('***'), 'world');
  assert.equal(fileStem('x'.repeat(60)).length, 40);
  assert.equal(slug('Ysá Môr'), 'ysa-mor');
  assert.equal(slug('…', 'town'), 'town');
  assert.equal(formatBytes(999), '999 B');
  assert.equal(formatBytes(5599093), '5.6 MB');
  assert.equal(formatBytes(47182805), '47 MB');
  assert.equal(formatSeconds(3933), '3.9 s');
  assert.equal(formatSeconds(125000), '2 min 5 s');
});
