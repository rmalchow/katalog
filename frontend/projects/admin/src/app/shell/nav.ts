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
  /** The public app on this origin (admin-path): outside the base href, so plain hrefs, not router links. */
  readonly publicUrl = '/';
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
              // ai-provider design.md Decision 20: the kit has no `sparkle`, so the settings icon.
              { label: 'AI', link: '/ai', icon: 'settings' },
              { label: 'OIDC providers', link: '/oidc', icon: 'oidc' },
            ],
          },
        ],
  );

  /** The shared user menu adds the Theme choices and Sign out (top-bar design.md Decision 2). */
  readonly userMenu = computed<MenuItem[]>(() => {
    const me = this.session.me();
    return me ? [{ label: 'Public profile', icon: 'user', href: `/${me.handle}` }] : [];
  });

  constructor() {
    // Only admins: the forbidden page must not call an admin endpoint.
    effect(() => {
      if (this.isAdmin()) untracked(() => this.pending.refresh());
    });
  }
}
