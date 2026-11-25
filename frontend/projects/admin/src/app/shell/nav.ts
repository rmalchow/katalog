import { Injectable, computed, effect, inject, untracked } from '@angular/core';
import { InstanceInfo, Session, type MenuItem, type NavSection } from '@katalog/shared';
import { PendingCount } from './pending-count';

/** Everything admin-specific about the shell (design.md Decision 0, 5): the navigation and the user menu. */
@Injectable({ providedIn: 'root' })
export class AdminNav {
  private readonly session = inject(Session);
  private readonly info = inject(InstanceInfo);
  private readonly pending = inject(PendingCount);

  readonly isAdmin = computed(() => this.session.me()?.role === 'admin');
  readonly publicUrl = computed(() => this.info.instance()?.urls?.public ?? null);
  readonly instanceName = computed(() => this.info.instance()?.name ?? null);

  readonly sections = computed<NavSection[]>(() =>
    !this.isAdmin()
      ? []
      : [
          {
            label: 'People',
            entries: [
              { label: 'Users', link: '/users', icon: 'users' },
              { label: 'Approvals', link: '/approvals', icon: 'approvals', badge: this.pending.label(), badgeLabel: 'waiting' },
            ],
          },
          {
            label: 'Content',
            entries: [
              { label: 'Personas', link: '/personas', icon: 'persona' },
              { label: 'Agents', link: '/agents', icon: 'agent' },
              { label: 'Repositories', link: '/repositories', icon: 'repository' },
            ],
          },
          {
            label: 'Instance',
            entries: [
              { label: 'Settings', link: '/settings', icon: 'settings' },
              { label: 'OIDC providers', link: '/oidc', icon: 'oidc' },
            ],
          },
        ],
  );

  readonly userMenu = computed<MenuItem[]>(() => {
    const me = this.session.me();
    const url = this.publicUrl();
    return [
      ...(me && url ? [{ label: 'Public profile', icon: 'user' as const, href: `${url}/${me.handle}` }] : []),
      { label: 'Sign out', icon: 'logout' as const, run: () => this.session.signOut() },
    ];
  });

  constructor() {
    // Only admins: the forbidden page must not call an admin endpoint.
    effect(() => {
      if (this.isAdmin()) untracked(() => this.pending.refresh());
    });
  }
}
