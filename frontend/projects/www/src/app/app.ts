import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { NavigationEnd, Router, RouterLink, RouterOutlet } from '@angular/router';
import { filter, map } from 'rxjs';
import { Action, FollowPill, Icon, InstanceInfo, Session, Shell, routeLayout, type ShellLayout } from '@katalog/shared';
import { FollowAgent } from './shell/follow-agent';
import { MachinePresence } from './shell/machine-presence';
import { FollowNotice } from './shell/follow-notice';
import { GlobalSearch } from './shell/global-search';
import { Nav } from './shell/nav';
import { QuestionnaireToasts } from './shell/questionnaire-toasts';
import { SessionPill } from './shell/session-pill';

@Component({
  selector: 'kt-root',
  imports: [RouterOutlet, RouterLink, Shell, Action, Icon, GlobalSearch, FollowPill, FollowNotice, SessionPill],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kt-shell [brand]="brand()" [brandLink]="session.me() ? '/dashboard' : '/'" [userMenu]="nav.userMenu()" [layout]="layout()"
              [footerLinks]="footerLinks">
      <ng-container topbar>
        <!-- Deferred: combobox and CDK overlay stay out of the initial bundle (budget). -->
        @defer (on idle) { <kt-global-search /> }
        @if (session.me(); as me) {
          <!-- follow-agent design.md Decision 9: between the search box and the inbox. -->
          @if (follow.following()) { <kt-follow-pill (stop)="follow.set(false)" /> }
          <!-- workbench-machine: the machine of this tab; lazy, so the machine code stays out of the initial bundle. -->
          @if (machine.active()) { @defer { <kt-session-pill /> } }
          <a class="inbox" [routerLink]="['/', me.handle, 'inbox']" [attr.aria-label]="inboxLabel()">
            <kt-icon name="inbox" />
            <span class="badge" [class.muted]="!unread()" aria-hidden="true">{{ unread() > 99 ? '99+' : unread() }}</span>
          </a>
        } @else {
          <!-- Not on the page it leads to; sign-up is offered on the sign-in page. -->
          @if (path() !== '/signin') { <a ktAction kind="text" routerLink="/signin">Sign in</a> }
        }
      </ng-container>
      <kt-follow-notice />
      <router-outlet />
    </kt-shell>
  `,
  styles: `
    .inbox {
      display: inline-flex; align-items: center; gap: 4px; padding: 0 var(--space-2); min-height: 2.25rem;
      color: inherit; text-decoration: none; border-radius: var(--radius-pill);
    }
    .inbox:focus-visible { outline: 2px solid currentColor; outline-offset: 2px; }
    .badge {
      min-width: 1.25rem; padding: 0 6px; font-size: var(--font-size-xs); font-weight: 600; line-height: 1.25rem;
      text-align: center; color: var(--color-text-inverse); background: var(--color-danger); border-radius: var(--radius-pill);
    }
    .badge.muted { color: var(--color-text-muted); background: var(--color-border); }
  `,
})
export class App {
  protected readonly session = inject(Session);
  protected readonly nav = inject(Nav);
  private readonly info = inject(InstanceInfo);
  // Instantiated for its subscription to questionnaire.created.
  private readonly questionnaireToasts = inject(QuestionnaireToasts);
  // Follow your agent (follow-agent design.md Decision 6): restores the tab's choice, listens to navigate.
  protected readonly follow = inject(FollowAgent);
  protected readonly machine = inject(MachinePresence);
  protected readonly unread = this.nav.unread;
  protected readonly inboxLabel = computed(() => `Inbox, ${this.unread() ? `${this.unread()} unread` : 'no unread'}`);

  protected readonly footerLinks = [
    // docs-site: the documentation is static pages beside the app, not a route of it.
    { label: 'Documentation', link: '/docs/', external: true },
    { label: 'Logo credits', link: '/legal/logos' },
    { label: 'AI on this instance', link: '/legal/ai' },
    { label: 'Browser workbench software', link: '/legal/workbench' },
  ];
  protected readonly brand = computed(() => this.info.instance()?.name ?? 'Katalog');

  private readonly router = inject(Router);
  /** The current path, without query or fragment. */
  protected readonly path = toSignal(
    this.router.events.pipe(
      filter((e) => e instanceof NavigationEnd),
      map((e) => e.urlAfterRedirects.split(/[?#]/)[0]),
    ),
  );

  private readonly routeLayout = routeLayout();
  protected readonly layout = computed<ShellLayout>(() => {
    const route = this.routeLayout();
    if (this.session.me()) return route ?? 'app';
    // Signed out, every page uses the public column; a page with an aside keeps it, around that column.
    return route === 'aside' ? 'aside-public' : (route ?? 'public');
  });
}
