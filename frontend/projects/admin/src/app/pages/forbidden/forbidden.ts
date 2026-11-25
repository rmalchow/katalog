import { Component, computed, inject } from '@angular/core';
import { Action, InstanceInfo, Section, Session } from '@katalog/shared';

/** Signed in, but not an admin (adminGuard). Calls no admin endpoint. */
@Component({
  selector: 'kt-forbidden-page',
  imports: [Section, Action],
  template: `
    <kt-section heading="Not an admin">
      @if (session.me(); as me) {
        <p>Signed in as {{ '@' + me.handle }}, who is not an admin.</p>
        <div class="kit-form-actions">
          @if (publicUrl(); as url) { <a ktAction [href]="url">Public site</a> }
          <button ktAction tone="primary" type="button" (click)="session.signOut()">Sign out</button>
        </div>
      } @else {
        <p>You are signed out.</p>
        @if (publicUrl(); as url) { <p><a [href]="url">Public site</a></p> }
      }
    </kt-section>
  `,
})
export class ForbiddenPage {
  protected readonly session = inject(Session);
  private readonly info = inject(InstanceInfo);
  protected readonly publicUrl = computed(() => this.info.instance()?.urls?.public ?? null);
}
