import { Injectable, computed, inject, signal } from '@angular/core';
import { ApiClient, type AdminUser } from '@katalog/shared';

/**
 * The number of users waiting for approval, for the "Approvals (n)" navigation badge. The header
 * refreshes it at start; pages call `refresh()` after each approve or reject.
 */
@Injectable({ providedIn: 'root' })
export class PendingCount {
  private readonly api = inject(ApiClient);

  /** null until loaded, and after a failed request (the badge is then hidden). */
  readonly count = signal<number | null>(null);
  /** "", "3", or "99+" above 99. */
  readonly label = computed(() => {
    const n = this.count();
    return !n ? '' : n > 99 ? '99+' : String(n);
  });

  async refresh(): Promise<void> {
    try {
      const r = await this.api.get<{ users: AdminUser[] }>('/api/v1/admin/users', { status: 'pending', limit: 100 });
      this.count.set(r.users.length);
    } catch {
      this.count.set(null);
    }
  }
}
