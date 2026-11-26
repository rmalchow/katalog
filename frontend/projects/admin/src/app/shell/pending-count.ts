import { Injectable, computed, inject, signal } from '@angular/core';
import { ApiClient, Events, type AdminUser } from '@katalog/shared';

/**
 * The number of users waiting for approval, for the "Approvals (n)" navigation badge. The header
 * refreshes it at start; pages call `refresh()` after each approve or reject.
 */
@Injectable({ providedIn: 'root' })
export class PendingCount {
  private readonly api = inject(ApiClient);

  /** null until loaded (the badge is then hidden). */
  readonly count = signal<number | null>(null);
  /** "", "3", or "99+" above 99. */
  readonly label = computed(() => {
    const n = this.count();
    return !n ? '' : n > 99 ? '99+' : String(n);
  });

  constructor() {
    // Lives as long as the app (root injector); a failed refresh keeps the shown number.
    inject(Events).on(['admin.users.changed'], () => true, () => this.refresh());
  }

  async refresh(): Promise<void> {
    try {
      const r = await this.api.get<{ users: AdminUser[] }>('/api/v1/admin/users', { status: 'pending', limit: 100 });
      this.count.set(r.users.length);
    } catch {
      // quiet: keep the last number (null stays null, badge hidden)
    }
  }
}
