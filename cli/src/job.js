// A run of the pipeline: started over HTTP, followed over the WebSocket the
// web app listens on.

/** Thrown when a run was cancelled, here or on the server. */
export class Cancelled extends Error {
  constructor() {
    super('The run was cancelled.');
  }
}

/**
 * @typedef {object} JobEvent
 * @property {'queued' | 'started' | 'cached' | 'progress' | 'frame' | 'done' | 'error' | 'cancelled' | 'finished'} type
 * @property {string} [stage]
 * @property {string} [key]
 * @property {number} frac
 * @property {string} [msg]
 * @property {string} [error]
 */

const wait = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

/**
 * Listens to a job until it ends. The server sends everything so far to
 * whoever connects, then the rest as it happens, so a connection that drops
 * is simply opened again.
 * @param {import('./client.js').Client} client
 * @param {string} jobId
 * @param {(e: JobEvent) => void} onEvent
 */
export async function followJob(client, jobId, onEvent) {
  if (typeof WebSocket === 'undefined') {
    throw new Error('This Node has no WebSocket to follow the run with. Atlas Engine needs Node 22.4 or newer.');
  }
  const url = client.wsUrl(`/api/jobs/${jobId}/events`);
  for (let attempt = 0; ; attempt++) {
    const end = await new Promise((resolve) => {
      const ws = new WebSocket(url);
      let ended = false;
      const finish = (result) => {
        if (ended) return;
        ended = true;
        try {
          ws.close();
        } catch {
          // already closed
        }
        resolve(result);
      };
      ws.onmessage = (m) => {
        /** @type {JobEvent} */
        let e;
        try {
          e = JSON.parse(String(m.data));
        } catch {
          return;
        }
        if (e.type === 'finished') return finish({ ok: true });
        if (e.type === 'error') return finish({ error: new Error(e.error || 'The run failed.') });
        if (e.type === 'cancelled') return finish({ error: new Cancelled() });
        onEvent(e);
      };
      ws.onclose = () => finish({ dropped: true });
      ws.onerror = () => finish({ dropped: true });
    });
    if (end.ok) return;
    if (end.error) throw end.error;
    if (attempt >= 5) throw new Error('Lost the connection to the engine while the world was being generated.');
    await wait(300 * (attempt + 1));
  }
}

/**
 * Starts a run through a stage and waits for it to end.
 * @param {import('./client.js').Client} client
 * @param {Record<string, any>} params  the recipe
 * @param {string} through  the last stage to run
 * @param {{ onStart?: (job: { jobId: string }) => void, onEvent?: (e: JobEvent) => void }} [on]
 * @returns {Promise<{ jobId: string, keys: Record<string, string>, params: Record<string, any>, through: string }>}
 */
export async function runJob(client, params, through, on = {}) {
  const job = await client.post('/api/jobs', { ...params, through });
  on.onStart?.(job);
  await followJob(client, job.jobId, on.onEvent ?? (() => {}));
  return job;
}
