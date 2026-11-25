import { Component, computed, inject } from '@angular/core';
import { RouterLink } from '@angular/router';
import { InstanceInfo } from '@katalog/shared';

// Signed-in visitors never get here: the route redirects them to /dashboard.
@Component({
  selector: 'kt-home-page',
  imports: [RouterLink],
  template: `
    <section class="stack">
      <h1>{{ name() }}</h1>
      <p class="prose">Katas: small lessons you practise with your AI coding tool</p>
      <p class="cluster">
        <a class="button" routerLink="/katas">Browse katas</a>
        <a class="button secondary" routerLink="/signin">Sign in</a>
        @if (signupOpen()) {
          <a class="button secondary" routerLink="/signup">Sign up</a>
        }
      </p>
    </section>
  `,
})
export class HomePage {
  private readonly info = inject(InstanceInfo);
  protected readonly name = computed(() => this.info.instance()?.name ?? 'Katalog');
  protected readonly signupOpen = computed(() => !!(this.info.instance()?.passwordAuth && this.info.instance()?.selfSignup));
}
