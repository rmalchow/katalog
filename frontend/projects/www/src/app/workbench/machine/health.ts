// Health of the workbench's connections (design.md Decision 8): offline, relay down, Katalog down, signed out.
import type { Health } from './types';

/** Measures GET /relay/v1/ping: the round trip in ms, or null when the relay cannot be reached. */
export async function pingRelay(timeoutMs = 5000): Promise<number | null> {
  const t0 = performance.now();
  try {
    const r = await fetch('/relay/v1/ping', { cache: 'no-store', signal: AbortSignal.timeout(timeoutMs) });
    return r.status === 204 || r.ok ? Math.round(performance.now() - t0) : null;
  } catch {
    return null;
  }
}

/** GET /api/v1/me with the session cookie: up, signed-out (401), or down (network error, 5xx). */
export async function probeKatalog(timeoutMs = 10_000): Promise<{ state: Health['katalog']; userId: string | null }> {
  try {
    const r = await fetch('/api/v1/me', { cache: 'no-store', credentials: 'same-origin', signal: AbortSignal.timeout(timeoutMs) });
    if (r.status === 401) return { state: 'signed-out', userId: null };
    if (!r.ok) return { state: 'down', userId: null };
    const me = (await r.json()) as { id?: string };
    return { state: 'up', userId: me.id ?? null };
  } catch {
    return { state: 'down', userId: null };
  }
}

/**
 * Re-attach a running machine's tunnel to the new session after sign-in (workbench-relay design.md Decision 7):
 * `ok` (204), `other-user` (409: the page then stops the machine), `unknown` (404: the tunnel is gone), `error`.
 */
export async function reattachTunnel(tunnel: string): Promise<'ok' | 'other-user' | 'unknown' | 'error'> {
  try {
    const r = await fetch(`/relay/v1/tunnels/${encodeURIComponent(tunnel)}/session`, { method: 'POST', credentials: 'same-origin' });
    if (r.status === 204) return 'ok';
    if (r.status === 409) return 'other-user';
    if (r.status === 404) return 'unknown';
    return 'error';
  } catch {
    return 'error';
  }
}

/** A log line of unkernel's Wisp backend that means the relay is not reachable. */
export function relayDownLine(line: string): boolean {
  // unkernel: "[net] wisp server wss://… unavailable; guest network offline", "[net] wisp connection closed".
  return /\bwisp (servers? .*unavailable|connection closed)/i.test(line);
}

/** A log line of unkernel's Wisp backend that means the relay connected (again). */
export function relayUpLine(line: string): boolean {
  // unkernel: "[net] wisp connected: wss://… (handshake 38 ms, buffer 128 packets)".
  return /\bwisp connected\b/i.test(line);
}

/**
 * Keeps `Health` current while a machine runs: `navigator.onLine` and its events; the relay pinged every 30 s while
 * down; Katalog probed every 60 s (and on demand, e.g. after the bridged CLI said `session_expired`).
 */
export class HealthMonitor {
  private timers: ReturnType<typeof setInterval>[] = [];
  private readonly onlineChange = () => this.update({ online: navigator.onLine });
  private current: Health = { online: true, relay: 'unknown', katalog: 'up' };

  constructor(private readonly publish: (h: Health) => void) {}

  get health(): Health {
    return this.current;
  }

  start(): void {
    this.stop();
    this.update({ online: navigator.onLine });
    addEventListener('online', this.onlineChange);
    addEventListener('offline', this.onlineChange);
    this.timers.push(setInterval(() => void this.checkKatalog(), 60_000));
    this.timers.push(
      setInterval(() => {
        if (this.current.relay !== 'up') void this.checkRelay();
      }, 30_000),
    );
  }

  stop(): void {
    for (const t of this.timers) clearInterval(t);
    this.timers = [];
    removeEventListener('online', this.onlineChange);
    removeEventListener('offline', this.onlineChange);
  }

  update(patch: Partial<Health>): void {
    const next = { ...this.current, ...patch };
    if (next.online === this.current.online && next.relay === this.current.relay && next.katalog === this.current.katalog) return;
    this.current = next;
    this.publish(next);
  }

  async checkRelay(): Promise<void> {
    const ms = await pingRelay();
    this.update({ relay: ms === null ? 'down' : 'up', ...(ms === null ? {} : { online: true }) });
  }

  async checkKatalog(): Promise<Health['katalog']> {
    const r = await probeKatalog();
    this.update({ katalog: r.state, ...(r.state === 'down' ? { online: navigator.onLine } : { online: true }) });
    return r.state;
  }
}
