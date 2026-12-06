// Reading a ZIP, as far as the engine writes them: files stored or deflated,
// no encryption, no ZIP64. Node has the inflating and no more.

import { inflateRawSync } from 'node:zlib';

const END = 0x06054b50; // end of central directory
const ENTRY = 0x02014b50; // central directory file header
const LOCAL = 0x04034b50; // local file header

/**
 * The files of a ZIP held in memory, in the order its directory lists them.
 * Folders are left out. A name that would land outside the folder the ZIP is
 * unpacked in is an error, as is anything this reader does not know.
 *
 * @param {Buffer} zip
 * @returns {{ name: string, data: Buffer }[]}
 */
export function unzip(zip) {
  // The directory's end is the last thing in the file, but for a comment.
  let end = -1;
  for (let i = zip.length - 22; i >= Math.max(0, zip.length - 22 - 0xffff); i--) {
    if (zip.readUInt32LE(i) === END) {
      end = i;
      break;
    }
  }
  if (end < 0) throw new Error('this is not a ZIP: it has no directory');
  const count = zip.readUInt16LE(end + 10);
  let at = zip.readUInt32LE(end + 16);
  const files = [];
  for (let n = 0; n < count; n++) {
    if (at + 46 > zip.length || zip.readUInt32LE(at) !== ENTRY) throw new Error('the directory of this ZIP is broken');
    const flags = zip.readUInt16LE(at + 8);
    const method = zip.readUInt16LE(at + 10);
    const packed = zip.readUInt32LE(at + 20);
    const size = zip.readUInt32LE(at + 24);
    const nameLength = zip.readUInt16LE(at + 28);
    const extraLength = zip.readUInt16LE(at + 30);
    const commentLength = zip.readUInt16LE(at + 32);
    const local = zip.readUInt32LE(at + 42);
    const name = zip.toString('utf8', at + 46, at + 46 + nameLength);
    at += 46 + nameLength + extraLength + commentLength;
    if (name.endsWith('/')) continue;
    if (flags & 1) throw new Error(`${name} is encrypted`);
    if (name.startsWith('/') || name.includes('\\') || name.includes(':') || name.split('/').includes('..')) {
      throw new Error(`the ZIP holds a file that would be written outside its folder: ${name}`);
    }
    if (local + 30 > zip.length || zip.readUInt32LE(local) !== LOCAL) throw new Error(`${name} is not where the directory says`);
    // The local header has a name and an extra field of its own lengths.
    const start = local + 30 + zip.readUInt16LE(local + 26) + zip.readUInt16LE(local + 28);
    const body = zip.subarray(start, start + packed);
    if (body.length !== packed) throw new Error(`${name} is cut short`);
    let data;
    if (method === 0) data = Buffer.from(body);
    else if (method === 8) data = inflateRawSync(body);
    else throw new Error(`${name} is packed in a way this reader does not know (${method})`);
    if (data.length !== size) throw new Error(`${name} is ${data.length} bytes, not the ${size} its ZIP says`);
    files.push({ name, data });
  }
  return files;
}
