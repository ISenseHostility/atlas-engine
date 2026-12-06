import assert from 'node:assert/strict';
import { test } from 'node:test';
import { deflateRawSync } from 'node:zlib';

import { unzip } from '../src/unzip.js';

/** A ZIP of the files given, each stored or deflated, written the plain way. */
function zipOf(files) {
  const parts = [];
  const directory = [];
  let offset = 0;
  for (const f of files) {
    const name = Buffer.from(f.name);
    const raw = Buffer.from(f.data ?? '');
    const body = f.store ? raw : deflateRawSync(raw);
    const local = Buffer.alloc(30);
    local.writeUInt32LE(0x04034b50, 0);
    local.writeUInt16LE(f.flags ?? 0, 6);
    local.writeUInt16LE(f.method ?? (f.store ? 0 : 8), 8);
    local.writeUInt32LE(body.length, 18);
    local.writeUInt32LE(raw.length, 22);
    local.writeUInt16LE(name.length, 26);
    const entry = Buffer.alloc(46);
    entry.writeUInt32LE(0x02014b50, 0);
    entry.writeUInt16LE(f.flags ?? 0, 8);
    entry.writeUInt16LE(f.method ?? (f.store ? 0 : 8), 10);
    entry.writeUInt32LE(body.length, 20);
    entry.writeUInt32LE(raw.length, 24);
    entry.writeUInt16LE(name.length, 28);
    entry.writeUInt32LE(offset, 42);
    directory.push(entry, name);
    parts.push(local, name, body);
    offset += 30 + name.length + body.length;
  }
  const dir = Buffer.concat(directory);
  const end = Buffer.alloc(22);
  end.writeUInt32LE(0x06054b50, 0);
  end.writeUInt16LE(files.length, 8);
  end.writeUInt16LE(files.length, 10);
  end.writeUInt32LE(dir.length, 12);
  end.writeUInt32LE(offset, 16);
  return Buffer.concat([...parts, dir, end]);
}

test('unzip reads stored and deflated files and leaves folders out', () => {
  const text = 'A page of the site. '.repeat(200);
  const files = unzip(zipOf([
    { name: 'index.html', data: text },
    { name: 'maps/', data: '', store: true },
    { name: 'maps/world.png', data: Buffer.from([0x89, 0x50, 0x4e, 0x47]), store: true },
    { name: 'countries/\u00e1kova.html', data: '' },
  ]));
  assert.deepEqual(files.map((f) => f.name), ['index.html', 'maps/world.png', 'countries/\u00e1kova.html']);
  assert.equal(files[0].data.toString(), text);
  assert.deepEqual([...files[1].data], [0x89, 0x50, 0x4e, 0x47]);
  assert.equal(files[2].data.length, 0);
});

test('unzip refuses what it should not write or cannot read', () => {
  assert.throws(() => unzip(Buffer.from('not a zip at all, only some text')), /not a ZIP/);
  for (const name of ['../outside.txt', 'a/../../b', '/etc/passwd', 'C:/x', 'a\\b']) {
    assert.throws(() => unzip(zipOf([{ name, data: 'x' }])), /outside its folder/, name);
  }
  assert.throws(() => unzip(zipOf([{ name: 'a', data: 'x', flags: 1 }])), /encrypted/);
  assert.throws(() => unzip(zipOf([{ name: 'a', data: 'x', store: true, method: 12 }])), /does not know/);
  const cut = zipOf([{ name: 'a', data: 'x'.repeat(50), store: true }]);
  cut.writeUInt32LE(40, 30 + 1 + 50 + 24); // the directory claims fewer bytes than are stored
  assert.throws(() => unzip(cut), /not the 40/);
});
