import { Component } from '@angular/core';
import { RouterLink, RouterLinkActive, RouterOutlet } from '@angular/router';

/** Parent of /account/*: the sub-navigation; each child page renders its own <h1>. */
@Component({
  selector: 'kt-account-page',
  imports: [RouterLink, RouterLinkActive, RouterOutlet],
  template: `
    <nav class="cluster" aria-label="Account">
      @for (l of links; track l.path) {
        <a [routerLink]="l.path" routerLinkActive="active" ariaCurrentWhenActive="page">{{ l.label }}</a>
      }
    </nav>
    <router-outlet />
  `,
  styles: `nav { margin-bottom: var(--kt-space-4); } .active { font-weight: 600; }`,
})
export class AccountPage {
  protected readonly links = [
    { path: 'profile', label: 'Profile' },
    { path: 'security', label: 'Security' },
    { path: 'tokens', label: 'Tokens' },
    { path: 'applications', label: 'Applications' },
  ];
}
