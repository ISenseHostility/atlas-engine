import assert from 'node:assert/strict';
import { test } from 'node:test';

import { parseSky, skyFile, skyTown } from '../src/sky.js';

test('--sky reads a town, and a day and an hour if they are given', () => {
  assert.deepEqual(parseSky('Monora'), { name: 'Monora', day: 0, hour: 0 });
  assert.deepEqual(parseSky('Ysá Môr, 120, 22.5'), { name: 'Ysá Môr', day: 120, hour: 22.5 });
  assert.throws(() => parseSky('12,40'), /takes the name of a town/);
  assert.throws(() => parseSky(''), /takes the name of a town/);
  assert.throws(() => parseSky('Monora,soon'), /"soon" is not a day/);
  assert.throws(() => parseSky('Monora,3,25'), /the hour runs from 0 to 24/);
  assert.throws(() => parseSky('Monora,3,4,5'), /too many parts/);
});

test('a town is found with its latitude and the people whose sky it is', () => {
  const manifest = {
    countries: [
      { id: 1, name: 'Monora', capital: 'Ysá Môr', lon: 10, lat: 42.5, culture: 3 },
      { id: 2, name: 'Senar', capital: 'Kel', lon: -20, lat: -8, culture: 5 },
    ],
    cities: [
      { name: 'Arv', lon: 1, lat: 2, country: 2 },
      { name: 'Lone', lon: 1, lat: 70, country: 0 },
    ],
  };
  assert.deepEqual(skyTown(manifest, 'ysa mor'), { name: 'Ysá Môr', lat: 42.5, culture: 3 });
  assert.deepEqual(skyTown(manifest, 'Arv'), { name: 'Arv', lat: 2, culture: 5 });
  // A town in no country has a sky, and no one to name it.
  assert.deepEqual(skyTown(manifest, 'Lone'), { name: 'Lone', lat: 70, culture: 0 });
  assert.equal(skyTown(manifest, 'Monora'), undefined);
  assert.equal(skyTown({}, 'Kel'), undefined);
});

test('a chart is named after its town, and its day and hour when they are not the usual', () => {
  assert.equal(skyFile({ name: 'Ysá Môr', day: 0, hour: 0 }), 'sky/ysa-mor.svg');
  assert.equal(skyFile({ name: 'Kel', day: 120, hour: 22.5 }), 'sky/kel-day120-22_5h.svg');
});
