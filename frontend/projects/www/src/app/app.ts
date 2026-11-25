import { Component, Injector, afterNextRender, inject } from '@angular/core';
import { NavigationEnd, Router, RouterOutlet } from '@angular/router';
import { Footer } from './shell/footer';
import { Header } from './shell/header';

@Component({
  selector: 'kt-root',
  imports: [RouterOutlet, Header, Footer],
  template: `
    <a class="skip-link" href="#main" (click)="skip($event)">Skip to content</a>
    <kt-header />
    <main id="main" tabindex="-1"><router-outlet /></main>
    <kt-footer />
  `,
  styles: `
    :host { display: flex; flex-direction: column; min-height: 100dvh; }
    main { flex: 1; width: 100%; max-width: 72rem; margin: 0 auto; padding: var(--kt-space-5) var(--kt-space-4); }
    main:focus { outline: none; }
  `,
})
export class App {
  private readonly injector = inject(Injector);

  constructor() {
    // After each navigation (not the first page load) move focus to the new page's <h1>, so
    // screen readers announce it; the page's main area when it has none yet.
    inject(Router).events.subscribe((e) => {
      if (e instanceof NavigationEnd && e.id > 1) afterNextRender(() => focusHeading(), { injector: this.injector });
    });
  }

  // The base href turns a plain "#main" link into a navigation to "/#main"; focus instead.
  protected skip(event: Event): void {
    event.preventDefault();
    focusHeading();
  }
}

function focusHeading(): void {
  const target = document.querySelector<HTMLElement>('main h1') ?? document.querySelector<HTMLElement>('main');
  if (!target) return;
  if (!target.hasAttribute('tabindex')) target.setAttribute('tabindex', '-1');
  target.focus({ preventScroll: true });
}
