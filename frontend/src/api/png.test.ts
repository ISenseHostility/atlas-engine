import { describe, expect, it } from 'vitest';
import { decodePNG } from './png';

// Fixtures written by Go's image/png encoder, which picks row filters adaptively.
const GRAY16 =
  'iVBORw0KGgoAAAANSUhEUgAAABAAAAAIEAAAAACFjfwIAAAAeklEQVR4nHzGMQ6CQBBAUQgfZhkVQWd3LGmIxkIbSzsP6Dm9gxoLAyYW5BX/k2VtMYfiDiUVQqBGWbBkRcOalo6OvLluyjl5L9tqDruHiUkU+zOIPe1lb3qJIYWoMfwcp4uBw5DqtE/16Dzdt5xurqPLdK6urq6unwEAKQgSOR1tSNcAAAAASUVORK5CYII=';
const RGB8 =
  'iVBORw0KGgoAAAANSUhEUgAAAAgAAAAECAIAAAA8r+mnAAAAcUlEQVR4nABkAJv/BAD/AAf7AQf7Awf7BQf7Bwf7CQf7Cwf7DQQ42EAH+xEH+xMH+xUH+xcH+xkH+xsH+x0EONjAB/shB/sjB/sFB/sXB/sQB/sgB/stBDjYQAf7MQf7Mwf7NQf7Nwf7OQf7Owf7sAMA8O4lO8gCx4MAAAAASUVORK5CYII=';
const GRAY8 =
  'iVBORw0KGgoAAAANSUhEUgAAAAgAAAAECAAAAACWpiEsAAAAMUlEQVR4nAAkANv/BAADAwMDAwMDBBgDAwMDAwMDBBgDAwMDAwMDBBgDAwMDAwMDAwAMEgCtAYtI7gAAAABJRU5ErkJggg==';

function bytes(b64: string): ArrayBuffer {
  const bin = atob(b64);
  const out = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) out[i] = bin.charCodeAt(i);
  return out.buffer;
}

describe('decodePNG', () => {
  it('keeps all 16 bits of a gray image', async () => {
    const img = await decodePNG(bytes(GRAY16));
    expect([img.width, img.height, img.channels, img.depth]).toEqual([16, 8, 1, 16]);
    expect(img.data).toBeInstanceOf(Uint16Array);
    for (let y = 0; y < 8; y++) {
      for (let x = 0; x < 16; x++) {
        expect(img.data[y * 16 + x]).toBe((x * 4099 + y * 257 * x + y * y * 911) % 65536);
      }
    }
  });

  it('decodes 8-bit RGB', async () => {
    const img = await decodePNG(bytes(RGB8));
    expect([img.width, img.height, img.channels, img.depth]).toEqual([8, 4, 3, 8]);
    for (let i = 0; i < 32; i++) {
      expect([img.data[3 * i], img.data[3 * i + 1], img.data[3 * i + 2]]).toEqual([(i * 7) & 255, (255 - i * 5) & 255, (i * i) & 255]);
    }
  });

  it('decodes 8-bit gray', async () => {
    const img = await decodePNG(bytes(GRAY8));
    expect([img.width, img.height, img.channels, img.depth]).toEqual([8, 4, 1, 8]);
    expect(Array.from(img.data)).toEqual(Array.from({ length: 32 }, (_, i) => i * 3));
  });

  it('rejects data that is not a PNG', async () => {
    await expect(decodePNG(new Uint8Array([1, 2, 3, 4, 5, 6, 7, 8, 9]).buffer)).rejects.toThrow(/PNG/);
  });
});
