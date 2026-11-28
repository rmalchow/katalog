import { Injectable, computed, effect, inject, signal, untracked } from '@angular/core';
import { ApiClient, Events, Session, type NotificationPage } from '@katalog/shared';

/**
 * The signed-in user's unread inbox count (notifications design.md Decision 9): loaded on sign-in
 * and on `notification.created` / `notification.read`; pages that get a fresh count from the api
 * (list, PATCH answers) set it directly.
 */
@Injectable({ providedIn: 'root' })
export class NotificationsService {
  private readonly api = inject(ApiClient);
  private readonly session = inject(Session);
  readonly unread = signal(0);
  private seq = 0;

  constructor() {
    const signedInNow = computed(() => !!this.session.me()); // not every change of `me` (a profile edit) reloads
    effect(() => {
      const signedIn = signedInNow();
      untracked(() => (signedIn ? void this.load() : (this.seq++, this.unread.set(0))));
    });
    inject(Events).on(['notification.created', 'notification.read'], () => true, () => this.load());
  }

  /** Refetches the count; a failure keeps the shown one. */
  async load(): Promise<void> {
    const n = ++this.seq;
    try {
      const r = await this.api.get<NotificationPage>('/api/v1/me/notifications', { state: 'unread', limit: 1 });
      if (n === this.seq) this.unread.set(r.unread);
    } catch {
      // keep the shown count; the next event or sign-in tries again
    }
  }

  /** A count the api just answered with (list, PATCH); wins over a refetch still running. */
  set(unread: number): void {
    this.seq++;
    this.unread.set(unread);
  }
}
