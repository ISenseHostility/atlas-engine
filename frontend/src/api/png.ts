// A small PNG decoder. Browsers decode PNGs to 8 bits per channel, which
// would throw away half of the 16-bit elevation and climate layers, so the
// layers are fetched as bytes and decoded here instead.

export interface DecodedPNG {
  width: number;
  height: number;
  channels: number; // 1 gray, 3 RGB, 4 RGBA
  depth: 8 | 16;
  data: Uint8Array | Uint16Array; // row-major, channels interleaved
}

const SIGNATURE = [137, 80, 78, 71, 13, 10, 26, 10];
const CHANNELS: Record<number, number> = { 0: 1, 2: 3, 4: 2, 6: 4 };

async function inflate(data: Uint8Array): Promise<Uint8Array> {
  const stream = new Blob([data as BlobPart]).stream().pipeThrough(new DecompressionStream('deflate'));
  return new Uint8Array(await new Response(stream).arrayBuffer());
}

export async function decodePNG(buffer: ArrayBuffer): Promise<DecodedPNG> {
  const bytes = new Uint8Array(buffer);
  if (bytes.length < 8 || SIGNATURE.some((b, i) => bytes[i] !== b)) {
    throw new Error('not a PNG file');
  }
  const view = new DataView(buffer);
  let width = 0;
  let height = 0;
  let depth = 8;
  let colorType = 0;
  const idat: Uint8Array[] = [];
  for (let pos = 8; pos + 8 <= bytes.length; ) {
    const length = view.getUint32(pos);
    const type = String.fromCharCode(bytes[pos + 4], bytes[pos + 5], bytes[pos + 6], bytes[pos + 7]);
    const start = pos + 8;
    if (type === 'IHDR') {
      width = view.getUint32(start);
      height = view.getUint32(start + 4);
      depth = bytes[start + 8];
      colorType = bytes[start + 9];
      if (bytes[start + 12] !== 0) throw new Error('interlaced PNG files are not supported');
    } else if (type === 'IDAT') {
      idat.push(bytes.subarray(start, start + length));
    } else if (type === 'IEND') {
      break;
    }
    pos = start + length + 4; // skip the CRC
  }
  const channels = CHANNELS[colorType];
  if (!width || !height || !channels || (depth !== 8 && depth !== 16)) {
    throw new Error('unsupported PNG format');
  }

  const packed = new Uint8Array(idat.reduce((n, c) => n + c.length, 0));
  let offset = 0;
  for (const chunk of idat) {
    packed.set(chunk, offset);
    offset += chunk.length;
  }
  const raw = await inflate(packed);

  const bpp = (channels * depth) / 8; // bytes per pixel
  const stride = width * bpp;
  if (raw.length < (stride + 1) * height) throw new Error('PNG data is truncated');
  const out = new Uint8Array(stride * height);
  for (let y = 0; y < height; y++) {
    const filter = raw[y * (stride + 1)];
    const src = y * (stride + 1) + 1;
    const dst = y * stride;
    for (let x = 0; x < stride; x++) {
      const left = x >= bpp ? out[dst + x - bpp] : 0;
      const up = y > 0 ? out[dst + x - stride] : 0;
      const upLeft = y > 0 && x >= bpp ? out[dst + x - stride - bpp] : 0;
      let predicted = 0;
      if (filter === 1) predicted = left;
      else if (filter === 2) predicted = up;
      else if (filter === 3) predicted = (left + up) >> 1;
      else if (filter === 4) {
        const p = left + up - upLeft;
        const pa = Math.abs(p - left);
        const pb = Math.abs(p - up);
        const pc = Math.abs(p - upLeft);
        predicted = pa <= pb && pa <= pc ? left : pb <= pc ? up : upLeft;
      }
      out[dst + x] = (raw[src + x] + predicted) & 255;
    }
  }

  if (depth === 8) return { width, height, channels, depth: 8, data: out };
  const wide = new Uint16Array(width * height * channels);
  for (let i = 0; i < wide.length; i++) wide[i] = (out[2 * i] << 8) | out[2 * i + 1];
  return { width, height, channels, depth: 16, data: wide };
}
