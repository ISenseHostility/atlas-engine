// A .world file holds everything generated for a world, a hundred megabytes
// and more of it, and the server opens one by reading only the .planet inside:
// the terrain and the drift frames. So only that part is sent. Both files are
// ZIP archives, and the entries are copied across as they lie, still packed.

/** The entries a .planet file has: what the server reads from either kind of file. */
const PLANET_ENTRY =
  /^(manifest\.json|preview\.png|frames\/\d{4}\.bin|drift\/(plate|crust|thickness|elevation|age|orogeny)\.bin|(surface|erosion)\/elevation\.bin)$/;

const LOCAL = 0x04034b50;
const CENTRAL = 0x02014b50;
const END = 0x06054b50;
/** The longest the end record can be: itself and the longest comment. */
const END_MOST = 22 + 0xffff;
/** Bit 3 of an entry's flags: its sizes follow its data instead of standing in its header. */
const SIZES_FOLLOW = 0x0008;

interface Entry {
  name: Uint8Array<ArrayBuffer>;
  made: number;
  needs: number;
  flags: number;
  method: number;
  time: number;
  date: number;
  crc: number;
  packed: number;
  size: number;
  attrs: number;
  at: number;
}

/**
 * The .planet inside a .world file, as a ZIP of its own. A file that is not a .world (a .planet, a recipe, anything
 * else), or one laid out in a way this does not read, comes back as it is: the server then says what it makes of it.
 */
export async function planetInside(file: Blob): Promise<Blob> {
  try {
    const tail = new DataView(await file.slice(Math.max(0, file.size - END_MOST)).arrayBuffer());
    let end = -1;
    for (let i = tail.byteLength - 22; i >= 0; i--) {
      if (tail.getUint32(i, true) === END) {
        end = i;
        break;
      }
    }
    if (end < 0) return file;
    const count = tail.getUint16(end + 10, true);
    const dirSize = tail.getUint32(end + 12, true);
    const dirAt = tail.getUint32(end + 16, true);
    // Sizes too large for these fields are written elsewhere (ZIP64): past 4 GB, which no world reaches.
    if (count === 0xffff || dirSize === 0xffffffff || dirAt === 0xffffffff || dirAt + dirSize > file.size) return file;

    const dir = new DataView(await file.slice(dirAt, dirAt + dirSize).arrayBuffer());
    const decoder = new TextDecoder();
    const kept: Entry[] = [];
    let at = 0;
    for (let i = 0; i < count; i++) {
      if (at + 46 > dir.byteLength || dir.getUint32(at, true) !== CENTRAL) return file;
      const nameLen = dir.getUint16(at + 28, true);
      const name = new Uint8Array(dir.buffer, at + 46, nameLen).slice();
      const entry: Entry = {
        name,
        made: dir.getUint16(at + 4, true),
        needs: dir.getUint16(at + 6, true),
        flags: dir.getUint16(at + 8, true),
        method: dir.getUint16(at + 10, true),
        time: dir.getUint16(at + 12, true),
        date: dir.getUint16(at + 14, true),
        crc: dir.getUint32(at + 16, true),
        packed: dir.getUint32(at + 20, true),
        size: dir.getUint32(at + 24, true),
        attrs: dir.getUint32(at + 38, true),
        at: dir.getUint32(at + 42, true),
      };
      if (entry.packed === 0xffffffff || entry.size === 0xffffffff || entry.at === 0xffffffff) return file;
      if (PLANET_ENTRY.test(decoder.decode(name))) kept.push(entry);
      at += 46 + nameLen + dir.getUint16(at + 30, true) + dir.getUint16(at + 32, true);
    }
    // Nothing else in it: a .planet already.
    if (kept.length === count || kept.length === 0) return file;

    const parts: BlobPart[] = [];
    const central: Uint8Array<ArrayBuffer>[] = [];
    let offset = 0;
    for (const e of kept) {
      // Where the entry's data starts is only known from its own header.
      const head = new DataView(await file.slice(e.at, e.at + 30).arrayBuffer());
      if (head.byteLength < 30 || head.getUint32(0, true) !== LOCAL) return file;
      const dataAt = e.at + 30 + head.getUint16(26, true) + head.getUint16(28, true);
      if (dataAt + e.packed > file.size) return file;
      const flags = e.flags & ~SIZES_FOLLOW;

      const local = new Uint8Array(30 + e.name.length);
      const lv = new DataView(local.buffer);
      lv.setUint32(0, LOCAL, true);
      lv.setUint16(4, e.needs, true);
      lv.setUint16(6, flags, true);
      lv.setUint16(8, e.method, true);
      lv.setUint16(10, e.time, true);
      lv.setUint16(12, e.date, true);
      lv.setUint32(14, e.crc, true);
      lv.setUint32(18, e.packed, true);
      lv.setUint32(22, e.size, true);
      lv.setUint16(26, e.name.length, true);
      local.set(e.name, 30);

      const row = new Uint8Array(46 + e.name.length);
      const rv = new DataView(row.buffer);
      rv.setUint32(0, CENTRAL, true);
      rv.setUint16(4, e.made, true);
      rv.setUint16(6, e.needs, true);
      rv.setUint16(8, flags, true);
      rv.setUint16(10, e.method, true);
      rv.setUint16(12, e.time, true);
      rv.setUint16(14, e.date, true);
      rv.setUint32(16, e.crc, true);
      rv.setUint32(20, e.packed, true);
      rv.setUint32(24, e.size, true);
      rv.setUint16(28, e.name.length, true);
      rv.setUint32(38, e.attrs, true);
      rv.setUint32(42, offset, true);
      row.set(e.name, 46);

      parts.push(local, file.slice(dataAt, dataAt + e.packed));
      central.push(row);
      offset += local.length + e.packed;
    }
    const centralSize = central.reduce((n, row) => n + row.length, 0);
    const last = new Uint8Array(22);
    const ev = new DataView(last.buffer);
    ev.setUint32(0, END, true);
    ev.setUint16(8, kept.length, true);
    ev.setUint16(10, kept.length, true);
    ev.setUint32(12, centralSize, true);
    ev.setUint32(16, offset, true);
    return new Blob([...parts, ...central, last], { type: 'application/zip' });
  } catch {
    return file;
  }
}
