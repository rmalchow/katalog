import { Component, computed, inject } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Action, Card, CopyCommand, InstanceInfo, Page } from '@katalog/shared';

// Signed-in visitors never get here: the route redirects them to /dashboard.
@Component({
  selector: 'kt-home-page',
  imports: [RouterLink, Action, Card, CopyCommand, Page],
  template: `
    <kt-page [heading]="name()" lede="Katas: small lessons you practise with your AI coding tool">
      <p actions>
        <a ktAction tone="primary" routerLink="/katas">Browse katas</a>
        <a ktAction routerLink="/signin">Sign in</a>
        @if (signupOpen()) {
          <a ktAction routerLink="/signup">Sign up</a>
        }
      </p>
      <div class="kit-cards">
        <kt-card heading="Take a kata" icon="kata">
          <p>Pick a kata, start an attempt and work through it with your AI coding tool in a generated workspace.</p>
        </kt-card>
        <kt-card heading="Write a kata" icon="my-katas">
          <p>Contribute a lesson to the shared library: any language, any tool, beginners included.</p>
        </kt-card>
        <kt-card heading="Use the CLI" icon="terminal">
          <p>Take katas from your terminal.</p>
          @if (cli(); as c) { <kt-copy-command [command]="c" /> }
        </kt-card>
      </div>
    </kt-page>
  `,
})
export class HomePage {
  private readonly info = inject(InstanceInfo);
  protected readonly name = computed(() => this.info.instance()?.name ?? 'Katalog');
  protected readonly cli = computed(() => this.info.instance()?.cliInstall || null);
  protected readonly signupOpen = computed(() => !!(this.info.instance()?.passwordAuth && this.info.instance()?.selfSignup));
}
