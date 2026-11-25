import { Component, inject } from '@angular/core';
import { InstanceInfo } from '@katalog/shared';

/**
 * Signed out while the api has no admin URL (adminGuard): the session cannot reach this host, so a
 * sign-in link would loop. Also shown when the api could not be reached at start.
 */
@Component({
  selector: 'kt-not-configured-page',
  template: `
    <section class="prose stack">
      @if (info.instance()) {
        <h1>Admin app not configured</h1>
        <p>
          The admin app needs <code>KATALOG_ADMIN_URL</code> and <code>KATALOG_COOKIE_DOMAIN</code> on the api;
          see the docs.
        </p>
      } @else {
        <h1>Service not reachable</h1>
        <p role="alert">The service is not reachable. Reload the page in a moment.</p>
      }
    </section>
  `,
})
export class NotConfiguredPage {
  protected readonly info = inject(InstanceInfo);
}
