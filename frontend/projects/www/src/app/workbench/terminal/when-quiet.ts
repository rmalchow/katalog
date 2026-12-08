import type { MachineTerminal } from '../machine/types';

/**
 * Resolves once `t` has printed something and then printed nothing for `quietMs` (or after `timeoutMs` anyway).
 * Output replayed from its history counts as printed just now.
 */
export function whenQuiet(t: Pick<MachineTerminal, 'history' | 'subscribe' | 'ended'>, quietMs: number, timeoutMs = 180_000): Promise<void> {
  return new Promise((resolve) => {
    let last = t.history().length ? Date.now() : 0;
    const off = t.subscribe(() => (last = Date.now()));
    const start = Date.now();
    const timer = setInterval(() => {
      const now = Date.now();
      if ((last && now - last >= quietMs) || now - start > timeoutMs || t.ended) {
        clearInterval(timer);
        off();
        resolve();
      }
    }, 100);
  });
}
