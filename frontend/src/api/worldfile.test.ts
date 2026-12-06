import { describe, expect, it } from 'vitest';
import { planetInside } from './worldfile';

interface Made {
  name: string;
  data: Uint8Array;
}

function crc32(data: Uint8Array): number {
  let c = ~0;
  for (const b of data) {
    c ^= b;
    for (let k = 0; k < 8; k++) c = (c >>> 1) ^ (0xedb88320 & -(c & 1));
  }
  return ~c >>> 0;
}

/** A ZIP as Go's archive/zip streams one: stored entries whose sizes follow their data. */
function zip(entries: Made[]): Blob {
  const enc = new TextEncoder();
  const parts: Uint8Array[] = [];
  const central: Uint8Array[] = [];
  let offset = 0;
  for (const e of entries) {
    const name = enc.encode(e.name);
    const extra = new Uint8Array([0x55, 0x54, 1, 0, 9]); // something to step over
    const local = new Uint8Array(30 + name.length + extra.length);
    const lv = new DataView(local.buffer);
    lv.setUint32(0, 0x04034b50, true);
    lv.setUint16(4, 20, true);
    lv.setUint16(6, 0x0808, true);
    lv.setUint16(26, name.length, true);
    lv.setUint16(28, extra.length, true);
    local.set(name, 30);
    local.set(extra, 30 + name.length);
    const after = new Uint8Array(16);
    const av = new DataView(after.buffer);
    av.setUint32(0, 0x08074b50, true);
    av.setUint32(4, crc32(e.data), true);
    av.setUint32(8, e.data.length, true);
    av.setUint32(12, e.data.length, true);
    const row = new Uint8Array(46 + name.length);
    const rv = new DataView(row.buffer);
    rv.setUint32(0, 0x02014b50, true);
    rv.setUint16(4, 20, true);
    rv.setUint16(6, 20, true);
    rv.setUint16(8, 0x0808, true);
    rv.setUint32(16, crc32(e.data), true);
    rv.setUint32(20, e.data.length, true);
    rv.setUint32(24, e.data.length, true);
    rv.setUint16(28, name.length, true);
    rv.setUint32(42, offset, true);
    row.set(name, 46);
    parts.push(local, e.data, after);
    central.push(row);
    offset += local.length + e.data.length + after.length;
  }
  const size = central.reduce((n, r) => n + r.length, 0);
  const end = new Uint8Array(22);
  const ev = new DataView(end.buffer);
  ev.setUint32(0, 0x06054b50, true);
  ev.setUint16(8, entries.length, true);
  ev.setUint16(10, entries.length, true);
  ev.setUint32(12, size, true);
  ev.setUint32(16, offset, true);
  return new Blob([...parts, ...central, end] as BlobPart[]);
}

/** Reads a ZIP of stored entries back, checking every size, offset and checksum on the way. */
async function unzip(file: Blob): Promise<Made[]> {
  const buf = new Uint8Array(await file.arrayBuffer());
  const v = new DataView(buf.buffer);
  const end = buf.length - 22;
  expect(v.getUint32(end, true)).toBe(0x06054b50);
  const count = v.getUint16(end + 10, true);
  let at = v.getUint32(end + 16, true);
  expect(at + v.getUint32(end + 12, true)).toBe(end);
  const dec = new TextDecoder();
  const out: Made[] = [];
  for (let i = 0; i < count; i++) {
    expect(v.getUint32(at, true)).toBe(0x02014b50);
    const flags = v.getUint16(at + 8, true);
    const crc = v.getUint32(at + 16, true);
    const size = v.getUint32(at + 20, true);
    const nameLen = v.getUint16(at + 28, true);
    const name = dec.decode(buf.subarray(at + 46, at + 46 + nameLen));
    const local = v.getUint32(at + 42, true);
    expect(v.getUint32(local, true)).toBe(0x04034b50);
    // The sizes stand in the header now: nothing follows the data.
    expect(flags & 8).toBe(0);
    expect(v.getUint16(local + 6, true)).toBe(flags);
    expect(v.getUint32(local + 14, true)).toBe(crc);
    expect(v.getUint32(local + 18, true)).toBe(size);
    expect(v.getUint32(local + 22, true)).toBe(size);
    expect(dec.decode(buf.subarray(local + 30, local + 30 + v.getUint16(local + 26, true)))).toBe(name);
    const dataAt = local + 30 + v.getUint16(local + 26, true) + v.getUint16(local + 28, true);
    const data = buf.slice(dataAt, dataAt + size);
    expect(crc32(data)).toBe(crc);
    out.push({ name, data });
    at += 46 + nameLen + v.getUint16(at + 30, true) + v.getUint16(at + 32, true);
  }
  return out;
}

const fill = (n: number, seed: number) => Uint8Array.from({ length: n }, (_, i) => (i * 31 + seed) & 255);

const planet: Made[] = [
  { name: 'manifest.json', data: new TextEncoder().encode('{"format":"world"}') },
  { name: 'preview.png', data: fill(40, 1) },
  { name: 'drift/plate.bin', data: fill(64, 2) },
  { name: 'drift/crust.bin', data: fill(32, 3) },
  { name: 'drift/thickness.bin', data: fill(128, 4) },
  { name: 'drift/elevation.bin', data: fill(128, 5) },
  { name: 'drift/age.bin', data: fill(128, 6) },
  { name: 'drift/orogeny.bin', data: fill(32, 7) },
  { name: 'surface/elevation.bin', data: fill(512, 8) },
  { name: 'erosion/elevation.bin', data: fill(512, 9) },
  { name: 'frames/0000.bin', data: fill(160, 10) },
  { name: 'frames/0001.bin', data: fill(160, 11) },
];

const rest: Made[] = [
  { name: 'README.txt', data: fill(900, 12) },
  { name: 'drift/boundary.bin', data: fill(32, 13) },
  { name: 'drift/data.json', data: fill(300, 14) },
  { name: 'erosion/ocean.bin', data: fill(128, 15) },
  { name: 'climate/tempMonth.11.bin', data: fill(4096, 16) },
  { name: 'grid/8/lonlat.bin', data: fill(2048, 17) },
  { name: 'texts/gazetteer.md', data: fill(700, 18) },
  { name: 'flags/countries/001-Misen.svg', data: fill(200, 19) },
  { name: 'frames/00011.bin', data: fill(10, 20) },
];

describe('planetInside', () => {
  it('keeps the entries of a .planet, whole, and drops the rest', async () => {
    // As the file is written: the manifest first, then stage by stage.
    const mixed = [planet[0], rest[0], planet[1], ...planet.slice(2, 8), ...rest.slice(1, 3), planet[8], planet[9], ...rest.slice(3), planet[10], planet[11]];
    const world = zip(mixed);
    const slim = await planetInside(world);
    expect(slim).not.toBe(world);
    expect(slim.size).toBeLessThan(world.size / 3);
    const got = await unzip(slim);
    expect(got.map((e) => e.name).sort()).toEqual(planet.map((e) => e.name).sort());
    for (const e of got) expect(e.data).toEqual(planet.find((p) => p.name === e.name)?.data);
  });

  it('gives the same bytes for the same file', async () => {
    const world = zip([...planet, ...rest]);
    const a = new Uint8Array(await (await planetInside(world)).arrayBuffer());
    const b = new Uint8Array(await (await planetInside(world)).arrayBuffer());
    expect(a).toEqual(b);
  });

  it('leaves a .planet as it is', async () => {
    const file = zip(planet);
    expect(await planetInside(file)).toBe(file);
  });

  it('leaves alone what it cannot read', async () => {
    const recipe = new Blob(['{"format":"planet-recipe"}']);
    expect(await planetInside(recipe)).toBe(recipe);
    const empty = new Blob([]);
    expect(await planetInside(empty)).toBe(empty);
    // A ZIP cut short: the directory points past its end.
    const whole = new Uint8Array(await zip([...planet, ...rest]).arrayBuffer());
    const broken = new Blob([whole.subarray(0, 200), whole.subarray(whole.length - 22)]);
    expect(await planetInside(broken)).toBe(broken);
    // A ZIP with none of a .planet's entries in it.
    const other = zip(rest);
    expect(await planetInside(other)).toBe(other);
  });
});
