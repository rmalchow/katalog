import { DestroyRef, Injectable, inject } from '@angular/core';

/**
 * Pages declare here whether they hold unsaved input, so a following tab does not navigate away
 * from it (follow-agent design.md Decision 6). Declared, not guessed from the DOM.
 */
@Injectable({ providedIn: 'root' })
export class UnsavedInput {
  private readonly checks = new Set<() => boolean>();

  /**
   * Registers `fn` until the calling injection context (or `opts.destroyRef`) is destroyed; the
   * returned function ends it earlier.
   */
  track(fn: () => boolean, opts?: { destroyRef?: DestroyRef }): () => void {
    this.checks.add(fn);
    const off = () => this.checks.delete(fn);
    const unregister = (opts?.destroyRef ?? inject(DestroyRef)).onDestroy(off);
    return () => {
      unregister();
      off();
    };
  }

  /** True when any registered page reports unsaved input; a throwing check counts as none. */
  has(): boolean {
    for (const fn of this.checks) {
      try {
        if (fn()) return true;
      } catch {
        // the page's bug; it must not block following
      }
    }
    return false;
  }
}
