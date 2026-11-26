import { Component, inject } from '@angular/core';
import { Action, Page, Session } from '@katalog/shared';

/**
 * Signed in, but not an admin (adminGuard). Calls no admin endpoint. The way back to the public
 * site is the shell's top-bar link; the page does not repeat it.
 */
@Component({
  selector: 'kt-forbidden-page',
  imports: [Page, Action],
  template: `
    <kt-page heading="Not an admin">
      @if (session.me(); as me) {
        <p>Signed in as {{ '@' + me.handle }}, who is not an admin.</p>
        <div class="kit-form-actions">
          <button ktAction tone="primary" type="button" (click)="session.signOut()">Sign out</button>
        </div>
      } @else {
        <p>You are signed out.</p>
      }
    </kt-page>
  `,
})
export class ForbiddenPage {
  protected readonly session = inject(Session);
}
