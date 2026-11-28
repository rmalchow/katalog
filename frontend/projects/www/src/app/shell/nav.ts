import { Injectable, computed, inject } from '@angular/core';
import { Session, type MenuItem } from '@katalog/shared';
import { FollowAgent } from './follow-agent';
import { NotificationsService } from './notifications';

/** The www part of the shell (top-bar design.md Decisions 2, 5): no side nav; the user menu's own links. */
@Injectable({ providedIn: 'root' })
export class Nav {
  private readonly session = inject(Session);
  /** The unread count for the top-bar inbox icon. */
  readonly unread = inject(NotificationsService).unread;
  private readonly follow = inject(FollowAgent);

  /**
   * Profile, Account, for admins Admin, and Follow your agent (follow-agent design.md Decision 1); the shared user menu adds the Theme choices and Sign
   * out. Admin is an `href`, not a router link: /admin is the other application (admin-path).
   */
  readonly userMenu = computed<MenuItem[]>(() => {
    const me = this.session.me();
    if (!me) return [];
    return [
      { label: 'Profile', icon: 'user', link: `/${me.handle}` },
      { label: 'Account', icon: 'settings', link: `/${me.handle}/settings` },
      ...(me.role === 'admin' ? [{ label: 'Admin', icon: 'shield', href: '/admin' } satisfies MenuItem] : []),
      {
        label: this.follow.following() ? 'Stop following your agent' : 'Follow your agent',
        icon: 'agent',
        run: () => this.follow.toggle(),
      },
    ];
  });
}
