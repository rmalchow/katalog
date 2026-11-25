import { Component } from '@angular/core';
import { RouterOutlet } from '@angular/router';
import { Page, Subnav } from '@katalog/shared';

/** Parent of /account/*: the one h1 and the sub-navigation; the child pages render sections under it. */
@Component({
  selector: 'kt-account-page',
  imports: [RouterOutlet, Page, Subnav],
  template: `
    <kt-page heading="Account">
      <kt-subnav label="Account" [links]="links" />
      <router-outlet />
    </kt-page>
  `,
})
export class AccountPage {
  protected readonly links = [
    { link: 'profile', label: 'Profile' },
    { link: 'security', label: 'Security' },
    { link: 'tokens', label: 'Tokens' },
    { link: 'applications', label: 'Applications' },
  ];
}
