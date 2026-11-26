import { Component, computed, inject } from '@angular/core';
import { RouterOutlet } from '@angular/router';
import { Action, Shell, routeLayout, type ShellLayout } from '@katalog/shared';
import { AdminNav } from './shell/nav';

@Component({
  selector: 'kt-root',
  imports: [RouterOutlet, Shell, Action],
  template: `
    <kt-shell brand="Katalog admin" [brandSub]="nav.instanceName()" [nav]="nav.sections()" [userMenu]="nav.userMenu()" [layout]="layout()">
      <ng-container topbar>
        @if (nav.publicUrl(); as url) {
          <a ktAction kind="text" icon="external" [href]="url"><span class="public-label">Public site</span></a>
        }
      </ng-container>
      <router-outlet />
    </kt-shell>
  `,
  // Phones: the link keeps its icon (and its name for screen readers), so the brand fits.
  styles: `
    @media (max-width: 30rem) {
      .public-label { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
    }
  `,
})
export class App {
  protected readonly nav = inject(AdminNav);
  private readonly routeLayout = routeLayout();
  protected readonly layout = computed<ShellLayout>(() => (this.routeLayout() === 'auth' ? 'auth' : 'app'));
}
