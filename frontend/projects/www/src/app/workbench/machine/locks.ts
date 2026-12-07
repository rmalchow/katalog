// One machine per workspace per browser (design.md Decision 6): a Web Lock held while the machine runs, and a
// BroadcastChannel through which another tab asks the holder to focus or to hand the machine over.

export const CHANNEL = 'katalog-workbench';

export type ChannelMessage =
  /** Another tab wants the holder of `lock` to come to the front. */
  | { type: 'focus'; lock: string }
  /** Another tab wants to run here instead: the holder of `lock` (or of the data disk `disk`) stores files and stops. */
  | { type: 'release'; lock?: string; disk?: string }
  /** The holder stopped and released. */
  | { type: 'released'; lock?: string; disk?: string }
  /** /signin/done in a popup or another tab: the session is back (design.md Decision 8). */
  | { type: 'katalog-signed-in' };

export function lockName(userId: string, workspaceId: string): string {
  return `katalog-workbench:${userId}:${workspaceId}`;
}

/** A held lock; release() lets it go. */
export interface HeldLock {
  readonly name: string;
  release(): void;
}

/**
 * Take the lock if it is free (null when another tab holds it). With `wait`, wait for it (after asking the holder
 * to release, Run here instead).
 */
export async function acquire(name: string, wait = false, timeoutMs = 20_000): Promise<HeldLock | null> {
  const locks = navigator.locks;
  if (!locks) return { name, release: () => undefined }; // no Web Locks: nothing to coordinate with
  let release!: () => void;
  const held = new Promise<void>((r) => (release = r));
  const signal = wait ? AbortSignal.timeout(timeoutMs) : undefined;
  return new Promise<HeldLock | null>((resolve, reject) => {
    locks
      .request(name, wait ? { signal } : { ifAvailable: true }, (lock) => {
        if (!lock) {
          resolve(null);
          return undefined;
        }
        resolve({ name, release });
        return held;
      })
      .catch((e: unknown) => ((e as { name?: string }).name === 'TimeoutError' || (e as { name?: string }).name === 'AbortError' ? resolve(null) : reject(e)));
  });
}

/** Whether another tab holds the lock (without taking it). */
export async function isHeld(name: string): Promise<boolean> {
  const q = await navigator.locks?.query();
  return !!q?.held?.some((l) => l.name === name);
}

/** Post a message to the other tabs of this origin. */
export function broadcast(msg: ChannelMessage): void {
  if (typeof BroadcastChannel === 'undefined') return;
  const c = new BroadcastChannel(CHANNEL);
  c.postMessage(msg);
  c.close();
}

/** Wait for a message matching `match`, at most `timeoutMs`; resolves false on timeout. */
export function waitFor(match: (m: ChannelMessage) => boolean, timeoutMs: number): Promise<boolean> {
  if (typeof BroadcastChannel === 'undefined') return Promise.resolve(false);
  return new Promise((resolve) => {
    const c = new BroadcastChannel(CHANNEL);
    const done = (v: boolean) => {
      clearTimeout(t);
      c.close();
      resolve(v);
    };
    const t = setTimeout(() => done(false), timeoutMs);
    c.onmessage = (e: MessageEvent<ChannelMessage>) => match(e.data) && done(true);
  });
}
