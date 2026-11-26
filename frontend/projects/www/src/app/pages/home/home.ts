import { Component, ElementRef, computed, inject, viewChild } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Action, Card, CopyCommand, InstanceInfo } from '@katalog/shared';

// Signed-in visitors never get here: the route redirects them to /dashboard.
// Sign-in lives in the top bar only; the page offers browsing and, while sign-up is open, sign-up.
@Component({
  selector: 'kt-home-page',
  imports: [RouterLink, Action, Card, CopyCommand],
  template: `
    <section class="hero" aria-labelledby="home-title">
      <p class="eyebrow">{{ name() }}</p>
      <h1 id="home-title" tabindex="-1">Learn to code by doing, with your AI at your side.</h1>
      <p class="sub">
        Katalog is a self-learning platform for coding katas: small, hands-on lessons you work through
        with your AI coding tool. Take katas, write your own, and share them with others.
        Any language, any tool, beginners welcome.
      </p>
      <div class="ctas">
        <a ktAction tone="primary" icon="kata" routerLink="/katas">Browse katas</a>
        @if (signupOpen()) {
          <a ktAction icon="user" routerLink="/signup">Create an account</a>
        } @else {
          <a ktAction href="#how" (click)="toHow($event)">How it works</a>
        }
      </div>
    </section>

    <section class="how" aria-labelledby="how">
      <h2 id="how" #how tabindex="-1">How it works</h2>
      <ol class="steps">
        <li>
          <span class="num" aria-hidden="true">1</span>
          <h3>Pick a kata</h3>
          <p>Find a small, focused lesson in the catalogue: a language feature, a tool, a pattern.</p>
        </li>
        <li>
          <span class="num" aria-hidden="true">2</span>
          <h3>Work through it with your AI</h3>
          <p>Katalog generates a workspace for your attempt. Your AI coding tool works through it with you and explains as it goes.</p>
        </li>
        <li>
          <span class="num" aria-hidden="true">3</span>
          <h3>Submit and get feedback</h3>
          <p>Submit when you are done, get a review, and track your progress across katas.</p>
        </li>
      </ol>
    </section>

    <div class="kit-cards">
      <kt-card heading="Take a kata" icon="kata">
        <p>Start an attempt on any kata in the catalogue and learn by doing, at your own pace.</p>
      </kt-card>
      <kt-card heading="Write a kata" icon="my-katas">
        <p>Turn something you know into a kata and share it in the library for others to take.</p>
      </kt-card>
      <kt-card heading="Use the CLI" icon="terminal">
        <p>Take katas from your terminal. One command installs the CLI:</p>
        @if (cli(); as c) { <kt-copy-command [command]="c" /> }
      </kt-card>
    </div>
  `,
  styles: `
    :host { display: flex; flex-direction: column; gap: var(--space-6); }
    .hero {
      padding: 3rem clamp(var(--space-4), 5vw, 3.5rem);
      background: linear-gradient(135deg, var(--color-primary-subtle), var(--color-surface) 75%);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-m);
      box-shadow: var(--shadow-section);
    }
    .eyebrow {
      margin: 0 0 var(--space-3);
      font-size: var(--font-size-s);
      font-weight: 600;
      letter-spacing: 0.08em;
      text-transform: uppercase;
      color: var(--color-primary);
    }
    h1 {
      max-width: 22ch;
      margin: 0 0 var(--space-4);
      font-size: clamp(var(--font-size-2xl), 3vw + 1rem, 2.75rem);
      line-height: 1.15;
      overflow-wrap: anywhere;
    }
    .sub { max-width: 62ch; margin: 0 0 var(--space-5); font-size: var(--font-size-l); line-height: 1.6; color: var(--color-text-muted); }
    .ctas { display: flex; flex-wrap: wrap; gap: var(--space-3); }
    .how h2 { margin: 0 0 var(--space-4); }
    .steps {
      display: grid;
      grid-template-columns: repeat(auto-fit, minmax(min(14rem, 100%), 1fr));
      gap: var(--space-5);
      margin: 0;
      padding: 0;
      list-style: none;
    }
    .num {
      display: inline-grid;
      place-items: center;
      width: 2rem;
      height: 2rem;
      margin-bottom: var(--space-2);
      font-weight: 600;
      color: var(--color-primary);
      background: var(--color-primary-subtle);
      border-radius: var(--radius-pill);
    }
    h3 { margin: 0 0 var(--space-1); }
    .steps p { margin: 0; color: var(--color-text-muted); }
    @media (max-width: 40rem) {
      .hero { padding: var(--space-6) var(--space-4); }
    }
  `,
})
export class HomePage {
  private readonly info = inject(InstanceInfo);
  private readonly how = viewChild.required<ElementRef<HTMLElement>>('how');
  protected readonly name = computed(() => this.info.instance()?.name ?? 'Katalog');
  protected readonly cli = computed(() => this.info.instance()?.cliInstall || null);
  protected readonly signupOpen = computed(() => !!(this.info.instance()?.passwordAuth && this.info.instance()?.selfSignup));

  // ponytail: scroll in place instead of a router fragment (anchorScrolling is off app-wide and the
  // shell would move focus to the h1 after the navigation); focus follows for keyboard users.
  protected toHow(event: Event): void {
    event.preventDefault();
    const h = this.how().nativeElement;
    h.scrollIntoView({ block: 'start' });
    h.focus({ preventScroll: true });
  }
}
