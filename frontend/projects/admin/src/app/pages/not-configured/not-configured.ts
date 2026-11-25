import { Component, inject } from '@angular/core';
import { Identifier, InstanceInfo, Notice, Section } from '@katalog/shared';

/**
 * Signed out while the api has no admin URL (adminGuard): the session cannot reach this host, so a
 * sign-in link would loop. Also shown when the api could not be reached at start.
 */
@Component({
  selector: 'kt-not-configured-page',
  imports: [Section, Identifier, Notice],
  template: `
    @if (info.instance()) {
      <kt-section heading="Admin app not configured">
        <p>
          The admin app needs <kt-identifier value="KATALOG_ADMIN_URL" label="variable" /> and
          <kt-identifier value="KATALOG_COOKIE_DOMAIN" label="variable" /> on the api; see the docs.
        </p>
      </kt-section>
    } @else {
      <kt-section heading="Service not reachable">
        <kt-notice tone="bad" icon="alert">The service is not reachable. Reload the page in a moment.</kt-notice>
      </kt-section>
    }
  `,
})
export class NotConfiguredPage {
  protected readonly info = inject(InstanceInfo);
}
