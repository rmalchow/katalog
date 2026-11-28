import { DestroyRef, inject } from '@angular/core';
import { Events } from '@katalog/shared';

/** Refreshes on `ai.job.updated` and `kata.version.updated`, debounced 1 s (kata-checks Decision 20). Call in a constructor. */
export function onAiActivity(refresh: () => unknown): void {
  let timer: ReturnType<typeof setTimeout> | undefined;
  inject(Events).on(['ai.job.updated', 'kata.version.updated'], () => true, () => {
    clearTimeout(timer);
    timer = setTimeout(() => void refresh(), 1000);
  });
  inject(DestroyRef).onDestroy(() => clearTimeout(timer));
}
