import { Component, computed, inject } from '@angular/core';
import { InstanceInfo, Session } from '@katalog/shared';

/** Signed in, but not an admin (adminGuard). Calls no admin endpoint. */
@Component({
  selector: 'kt-forbidden-page',
  template: `
    <section class="prose stack">
      <h1>Not an admin</h1>
      @if (session.me(); as me) {
        <p>Signed in as {{ '@' + me.handle }}, who is not an admin.</p>
        <p class="cluster">
          <button type="button" class="secondary" (click)="session.signOut()">Sign out</button>
          @if (publicUrl(); as url) { <a [href]="url">Public site</a> }
        </p>
      } @else {
        <p>You are signed out.</p>
        @if (publicUrl(); as url) { <p><a [href]="url">Public site</a></p> }
      }
    </section>
  `,
})
export class ForbiddenPage {
  protected readonly session = inject(Session);
  private readonly info = inject(InstanceInfo);
  protected readonly publicUrl = computed(() => this.info.instance()?.urls?.public ?? null);
}
