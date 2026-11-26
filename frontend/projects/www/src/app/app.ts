import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { toSignal } from '@angular/core/rxjs-interop';
import { NavigationEnd, Router, RouterLink, RouterOutlet } from '@angular/router';
import { filter, map } from 'rxjs';
import { Action, InstanceInfo, Session, Shell, routeLayout, type ShellLayout } from '@katalog/shared';
import { Nav } from './shell/nav';

@Component({
  selector: 'kt-root',
  imports: [RouterOutlet, RouterLink, Shell, Action],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kt-shell [brand]="brand()" [nav]="nav.sections()" [userMenu]="nav.userMenu()" [layout]="layout()"
              [footerLinks]="footerLinks">
      <ng-container topbar>
        @if (!session.me()) {
          <a ktAction kind="text" routerLink="/katas">Katas</a>
          <!-- Not on the page they lead to. -->
          @if (path() !== '/signin') { <a ktAction kind="text" routerLink="/signin">Sign in</a> }
          @if (signupOpen() && path() !== '/signup') { <a ktAction tone="primary" routerLink="/signup">Sign up</a> }
        }
      </ng-container>
      <router-outlet />
    </kt-shell>
  `,
})
export class App {
  protected readonly session = inject(Session);
  protected readonly nav = inject(Nav);
  private readonly info = inject(InstanceInfo);

  protected readonly footerLinks = [{ label: 'Logo credits', link: '/legal/logos' }];
  protected readonly brand = computed(() => this.info.instance()?.name ?? 'Katalog');
  protected readonly signupOpen = computed(() => !!(this.info.instance()?.passwordAuth && this.info.instance()?.selfSignup));

  private readonly router = inject(Router);
  /** The current path, without query or fragment. */
  protected readonly path = toSignal(
    this.router.events.pipe(
      filter((e) => e instanceof NavigationEnd),
      map((e) => e.urlAfterRedirects.split(/[?#]/)[0]),
    ),
  );

  private readonly routeLayout = routeLayout();
  protected readonly layout = computed<ShellLayout>(() => this.routeLayout() ?? (this.session.me() ? 'app' : 'public'));
}
