import { Injectable, computed, inject } from '@angular/core';
import { InstanceInfo, Session, type MenuItem, type NavSection } from '@katalog/shared';

/** The www navigation (design.md Decision 5): the only app-specific shell code (Decision 0). */
@Injectable({ providedIn: 'root' })
export class Nav {
  private readonly session = inject(Session);
  private readonly info = inject(InstanceInfo);

  /** Side nav sections; empty while signed out. */
  readonly sections = computed<NavSection[]>(() => {
    const me = this.session.me();
    if (!me) return [];
    const admin = me.role === 'admin' ? this.info.instance()?.urls?.admin : undefined;
    return [
      {
        label: 'Learn',
        entries: [
          // exact: /katas/mine lies under /katas
          { label: 'Katas', icon: 'search', link: '/katas', exact: true },
          { label: 'Dashboard', icon: 'dashboard', link: '/dashboard' },
          { label: 'Attempts', icon: 'attempt', link: '/attempts' },
        ],
      },
      {
        label: 'Build',
        entries: [
          { label: 'My katas', icon: 'my-katas', link: '/katas/mine' },
          { label: 'Workspaces', icon: 'workspace', link: '/workspaces' },
        ],
      },
      {
        label: 'Account',
        entries: [
          { label: 'Profile', icon: 'user', link: `/${me.handle}` },
          { label: 'Account', icon: 'account', link: '/account' },
          ...(admin ? [{ label: 'Admin', icon: 'shield' as const, href: admin }] : []),
        ],
      },
    ];
  });

  readonly userMenu = computed<MenuItem[]>(() => {
    const me = this.session.me();
    if (!me) return [];
    return [
      { label: 'Profile', icon: 'user', link: `/${me.handle}` },
      { label: 'Account', icon: 'account', link: '/account' },
      { label: 'Sign out', icon: 'logout', run: () => void this.session.signOut() },
    ];
  });
}
