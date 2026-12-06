// The engine's HTTP API, as the web app uses it: the same endpoints, nothing
// of its own.

import { createWriteStream } from 'node:fs';
import { mkdir, readFile, rename, rm } from 'node:fs/promises';
import { basename, dirname } from 'node:path';
import { Readable } from 'node:stream';
import { pipeline } from 'node:stream/promises';

/** An answer from the engine that says no. message is the engine's own words. */
export class ApiError extends Error {
  constructor(message, status) {
    super(message);
    this.status = status;
  }
}

export class Client {
  /** @param {string} base  where the engine listens, such as http://127.0.0.1:8080 */
  constructor(base) {
    this.base = base.replace(/\/+$/, '');
  }

  url(path) {
    return this.base + path;
  }

  /** The address of the WebSocket beside an HTTP path. */
  wsUrl(path) {
    return this.base.replace(/^http/, 'ws') + path;
  }

  /** Asks, and throws an ApiError with the engine's message for any answer but a good one. */
  async request(path, init) {
    let resp;
    try {
      resp = await fetch(this.url(path), init);
    } catch (err) {
      const why = err?.cause?.code ?? err?.cause?.message ?? err.message;
      throw new Error(`Cannot reach the engine at ${this.base} (${why}).`);
    }
    if (!resp.ok) {
      let message = `The engine answered ${resp.status} for ${path.split('?')[0]}.`;
      try {
        const body = await resp.json();
        if (body?.error) message = body.error;
      } catch {
        // not JSON: keep the status message
      }
      throw new ApiError(message, resp.status);
    }
    return resp;
  }

  async json(path) {
    return (await this.request(path)).json();
  }

  async post(path, body) {
    const resp = await this.request(path, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) });
    return resp.json();
  }

  async delete(path) {
    await this.request(path, { method: 'DELETE' });
  }

  /** Uploads a file as the web app's Open… does. */
  async upload(path, file) {
    const form = new FormData();
    form.append('file', new Blob([await readFile(file)]), basename(file));
    return (await this.request(path, { method: 'POST', body: form })).json();
  }

  /**
   * Downloads to a file and returns its size in bytes. The file appears under
   * its name only once it is whole: a download that breaks off leaves nothing.
   */
  async save(path, file) {
    const resp = await this.request(path);
    await mkdir(dirname(file), { recursive: true });
    const part = `${file}.part`;
    const out = createWriteStream(part);
    try {
      await pipeline(Readable.fromWeb(resp.body), out);
      await rename(part, file);
    } catch (err) {
      await rm(part, { force: true });
      throw err;
    }
    return out.bytesWritten;
  }
}

/** Runs a job over each item, a few at a time, in order of starting. */
export async function eachLimit(items, limit, job) {
  let next = 0;
  const worker = async () => {
    while (next < items.length) {
      const i = next++;
      await job(items[i], i);
    }
  };
  await Promise.all(Array.from({ length: Math.min(limit, items.length) }, worker));
}
