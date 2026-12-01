import { ChangeDetectionStrategy, Component, ElementRef, computed, inject, signal, viewChild } from '@angular/core';
import { RouterLink } from '@angular/router';
import {
  Action, ApiClient, CopyCommand, Illustration, InstanceInfo, KataCard,
  type FacetsResponse, type FacetValue, type KataListPage, type KataSummary,
} from '@katalog/shared';
import { ExampleAttempt } from './example-attempt';
import { LangChip } from './lang-chip';

/** How many newest katas and hero language chips the page shows. */
const NEWEST = 6;
const CHIPS = 6;

interface Figure {
  key: 'katas' | 'languages' | 'learners';
  value: number;
  label: string;
}

/**
 * The signed-out home page as one story (landing-story design.md): hero → how it works → newest katas →
 * numbers → closing band. Signed-in visitors never get here: the route sends them to /dashboard.
 * Nothing waits for the reads (Decision 7): the katas, the languages and each number appear when their read
 * answers and stay away when it fails or has nothing to show.
 */
@Component({
  selector: 'kt-home-page',
  imports: [RouterLink, Action, CopyCommand, ExampleAttempt, Illustration, KataCard, LangChip],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="screen">
      <section class="hero" aria-labelledby="home-title">
        <div class="pitch">
          <!-- Experiment: the pixel-art bust (logo/) as the hero's mascot. -->
          <img class="mascot" src="logo.svg" alt="" width="96" height="96" />
          <p class="eyebrow">Coding katas · with your AI</p>
          <h1 id="home-title" tabindex="-1">Learn to code by doing, with <em>your AI</em> at your side.</h1>
          <p class="sub">
            Small, hands-on lessons you work through with the AI coding tool you already use.
            It explains as you go; real tests tell you when you're done. Any language, beginners welcome.
          </p>
          <div class="ctas">
            <a ktAction tone="primary" icon="kata" routerLink="/katas">Browse katas</a>
            @if (signupOpen()) {
              <a ktAction icon="user" routerLink="/signup">Create an account</a>
            } @else {
              <a ktAction icon="user" routerLink="/signin">Sign in</a>
              <a ktAction kind="text" href="#how" (click)="toHow($event)">How it works</a>
            }
          </div>
          @if (chips().length) {
            <div class="langs">
              <span class="lbl">Katas in</span>
              @for (l of chips(); track l.value) {
                <a ktLangChip [value]="l.value" routerLink="/katas" [queryParams]="{ language: l.value }"></a>
              }
            </div>
          }
        </div>

        <kt-example-attempt class="live" />
      </section>

      <section class="how" aria-labelledby="how">
        <h2 id="how" #how tabindex="-1">How it works</h2>
        <p class="lede">Three steps, in your terminal and your editor. No new IDE, no browser sandbox.</p>
        <ol class="steps">
          @for (s of steps; track s.title; let i = $index) {
            <li>
              <span class="n" aria-hidden="true">{{ i + 1 }}</span>
              <h3>{{ s.title }}</h3>
              <p>{{ s.text }}</p>
              <div class="art"><kt-illustration [name]="s.art" /></div>
            </li>
          }
        </ol>
      </section>

      @if (newest().length) {
        <section class="strip" aria-labelledby="fresh">
          <div class="hd">
            <div>
              <h2 id="fresh">Fresh in the catalogue</h2>
              <p class="lede">Every kata is a small story with tests that decide when you're done.</p>
            </div>
            <a routerLink="/katas">All {{ total() }} katas <span aria-hidden="true">→</span></a>
          </div>
          <div class="grid">
            @for (k of newest(); track k.id) { <kt-kata-card [kata]="k" /> }
          </div>
        </section>
      }

      @if (figures().length) {
        <section class="numbers" aria-label="Katalog in numbers" [style.--cols]="figures().length">
          @for (f of figures(); track f.key) {
            <div [attr.data-key]="f.key"><b class="kit-num">{{ f.value.toLocaleString('en-US') }}</b><span>{{ f.label }}</span></div>
          }
        </section>
      }

      <section class="closing" aria-labelledby="closing-title">
        <div>
          <h2 id="closing-title">Your first kata is ten minutes away.</h2>
          <p>Install the CLI, sign in, and start an attempt. Your AI coding tool takes it from there, with whatever language you want to learn.</p>
          @if (cli(); as c) {
            <div class="cmd" data-theme-scope="dark"><kt-copy-command [command]="c" /></div>
          }
        </div>
        <div class="join">
          @if (signupOpen()) {
            <h3>Create your account</h3>
            <p>Free. Track attempts, keep a streak, get reviews.</p>
            <a ktAction tone="ember" routerLink="/signup">Create an account</a>
            <p class="alt">Already have an account? <a routerLink="/signin">Sign in</a></p>
          } @else {
            <h3>Sign in to start</h3>
            <p>Track attempts, keep a streak, get reviews.</p>
            <a ktAction tone="ember" routerLink="/signin">Sign in</a>
            <p class="alt">New here? <a href="#how" (click)="toHow($event)">See how it works</a></p>
          }
        </div>
      </section>
    </div>
  `,
  styles: `
    :host { display: block; }
    .screen {
      overflow: hidden;
      background: var(--color-bg);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-m);
      box-shadow: var(--shadow-1);
    }
    section { border-bottom: 1px solid var(--color-border); }
    section:last-child { border-bottom: 0; }
    h1, h2, h3, p { margin: 0; }
    h2 { font-size: 1.75rem; line-height: 1.15; letter-spacing: -0.01em; }
    .lede { margin-top: var(--space-2); max-width: 60ch; font-size: var(--font-size-l); color: var(--color-text-muted); }

    /* ---- hero ---- */
    .hero {
      display: grid;
      grid-template-columns: 1.05fr 1fr;
      gap: 3rem;
      align-items: center;
      padding: 4.5rem 3.5rem 4rem;
      background: radial-gradient(1100px 420px at 85% 10%, var(--color-primary-subtle), transparent 70%), var(--color-surface);
    }
    .mascot {
      display: block;
      width: 6rem;
      height: 6rem;
      margin-bottom: 1.25rem;
      image-rendering: pixelated;
      filter: drop-shadow(4px 4px 0 var(--color-primary-subtle));
    }
    .eyebrow {
      display: inline-flex;
      align-items: center;
      gap: var(--space-2);
      margin-bottom: 1.125rem;
      font-size: var(--font-size-s);
      font-weight: 600;
      letter-spacing: 0.08em;
      text-transform: uppercase;
      color: var(--color-ember);
    }
    .eyebrow::before { content: ''; width: 22px; height: 3px; border-radius: 2px; background: var(--color-ember); }
    h1 { max-width: 15ch; font-size: clamp(2.125rem, 4vw, 3.25rem); line-height: 1.15; letter-spacing: -0.015em; overflow-wrap: anywhere; }
    h1 em { font-style: normal; color: var(--color-primary); }
    .sub { margin: 1.25rem 0 1.75rem; max-width: 52ch; font-size: 1.125rem; line-height: 1.55; color: var(--color-text-muted); }
    .ctas { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-3); }
    .langs { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); margin-top: 1.75rem; }
    .lbl { margin-right: var(--space-1); font-size: var(--font-size-xs); color: var(--color-text-muted); }

    /* ---- how it works ---- */
    .how { padding: 3.5rem; background: var(--color-band-tinted); }
    .steps { position: relative; display: grid; grid-template-columns: repeat(3, 1fr); gap: var(--space-5); margin: 2.25rem 0 0; padding: 0; list-style: none; }
    .steps::before {
      content: '';
      position: absolute;
      top: 19px;
      left: 40px;
      right: 40px;
      height: 2px;
      background: repeating-linear-gradient(90deg, var(--color-border-strong) 0 6px, transparent 6px 12px);
      opacity: 0.5;
    }
    .steps li { position: relative; }
    .n {
      position: relative;
      display: grid;
      place-items: center;
      width: 40px;
      height: 40px;
      margin-bottom: var(--space-4);
      font-size: 1.0625rem;
      font-weight: 700;
      color: var(--color-primary);
      background: var(--color-surface);
      border: 2px solid var(--color-primary);
      border-radius: 50%;
    }
    .steps li:last-child .n { color: var(--tone-ok); border-color: var(--tone-ok); }
    .steps h3 { margin-bottom: 6px; font-size: 1.1875rem; }
    .steps p { max-width: 34ch; color: var(--color-text-muted); }
    .art {
      margin-top: var(--space-4);
      padding: 10px 8px 6px;
      background: var(--color-surface);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-m);
      box-shadow: var(--shadow-1);
    }
    .art kt-illustration { width: 200px; margin: 0 auto; }

    /* ---- newest katas ---- */
    .strip { padding: 3.5rem; background: var(--color-surface); }
    .hd { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: end; gap: var(--space-4); }
    .grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: var(--space-4); margin-top: 1.75rem; }

    /* ---- numbers ---- */
    .numbers { display: grid; grid-template-columns: repeat(var(--cols), minmax(0, 1fr)); background: var(--color-surface); }
    .numbers div { padding: 1.75rem var(--space-5); text-align: center; border-right: 1px solid var(--color-border); }
    .numbers div:last-child { border-right: 0; }
    .numbers b { display: block; font-size: 2.5rem; font-weight: 700; line-height: 1.2; letter-spacing: -0.02em; }
    .numbers span { font-size: var(--font-size-m); color: var(--color-text-muted); }
    [data-key='katas'] b { color: var(--color-primary); }
    [data-key='languages'] b { color: var(--tone-advanced); }
    [data-key='learners'] b { color: var(--color-ember); }

    /* ---- closing ---- */
    .closing {
      display: grid;
      grid-template-columns: 1.2fr 1fr;
      gap: 2.5rem;
      align-items: center;
      padding: 3.5rem;
      color: var(--color-promo-text);
      background: linear-gradient(120deg, var(--color-promo-start), var(--color-promo-mid) 60%, var(--color-promo-end));
    }
    .closing h2 { font-size: 2rem; }
    .closing > div > p { margin-top: 0.625rem; max-width: 48ch; font-size: var(--font-size-l); color: var(--color-promo-muted); }
    .cmd { margin-top: 1.375rem; max-width: 35rem; color: var(--color-text); background: transparent; }
    .join { padding: var(--space-5); color: var(--color-text); background: var(--color-surface); border-radius: var(--radius-m); box-shadow: var(--shadow-2); }
    .join h3 { font-size: 1.25rem; }
    .join p { margin: 6px 0 var(--space-4); color: var(--color-text-muted); }
    .join [ktAction] { width: 100%; justify-content: center; }
    .join .alt { margin: var(--space-3) 0 0; font-size: var(--font-size-s); text-align: center; }
    .join .alt a { font-weight: 600; }

    /* ---- narrower ---- */
    @media (max-width: 62.5rem) {
      .hero { grid-template-columns: minmax(0, 1fr); padding: 3rem 2rem; }
      .grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
      .closing { grid-template-columns: minmax(0, 1fr); }
    }
    @media (max-width: 45rem) {
      .hero { gap: 1.75rem; padding: 2.25rem var(--space-4) 2rem; }
      .mascot { width: 4rem; height: 4rem; }
      .sub { font-size: var(--font-size-l); }
      .how, .strip, .closing { padding: 2.25rem var(--space-4); }
      .steps { grid-template-columns: minmax(0, 1fr); gap: 1.75rem; }
      .steps::before {
        top: 20px;
        bottom: 20px;
        left: 19px;
        right: auto;
        width: 2px;
        height: auto;
        background: repeating-linear-gradient(180deg, var(--color-border-strong) 0 6px, transparent 6px 12px);
      }
      .steps li { padding-left: 3.5rem; }
      .n { position: absolute; left: 0; top: 0; }
      .grid { grid-template-columns: minmax(0, 1fr); }
      .numbers { grid-template-columns: minmax(0, 1fr); }
      .numbers div { border-right: 0; border-bottom: 1px solid var(--color-border); }
      .numbers div:last-child { border-bottom: 0; }
    }
    /* the shell's main pads 16px here: the frame bleeds to the screen edge instead of a box in a box */
    @media (max-width: 40rem) {
      :host { margin: calc(-1 * var(--space-4)) calc(-1 * var(--space-4)) 0; }
      .screen { border-width: 0 0 1px; border-radius: 0; box-shadow: none; }
    }
  `,
})
export class HomePage {
  private readonly info = inject(InstanceInfo);
  private readonly api = inject(ApiClient);
  private readonly how = viewChild.required<ElementRef<HTMLElement>>('how');

  protected readonly cli = computed(() => this.info.instance()?.cliInstall || null);
  protected readonly signupOpen = computed(() => !!(this.info.instance()?.passwordAuth && this.info.instance()?.selfSignup));

  protected readonly steps = [
    { title: 'Pick a kata', text: 'A small, focused lesson: a language feature, a tool, a pattern. Or write your own and share it.', art: 'pick' },
    { title: 'Work through it with your AI', text: 'Katalog sets up a workspace for your attempt; your AI coding tool guides you and explains as it goes.', art: 'work' },
    { title: 'Submit, get reviewed', text: 'Tests decide when you pass. An AI or a human reviews your code; your progress adds up.', art: 'pass' },
  ] as const;

  protected readonly newest = signal<KataSummary[]>([]);
  protected readonly total = signal(0);
  protected readonly languages = signal<FacetValue[]>([]);
  protected readonly chips = computed(() => this.languages().slice(0, CHIPS));

  /** Only figures that loaded and are above 0 (Decision 6); learners only when the api sends a count. */
  protected readonly figures = computed<Figure[]>(() => {
    const out: Figure[] = [];
    const katas = this.total();
    if (katas > 0) out.push({ key: 'katas', value: katas, label: katas === 1 ? 'kata' : 'katas' });
    const langs = this.languages().length;
    if (langs > 0) out.push({ key: 'languages', value: langs, label: langs === 1 ? 'language' : 'languages' });
    const learners = this.info.instance()?.stats?.learners;
    if (learners) out.push({ key: 'learners', value: learners, label: 'learners' });
    return out;
  });

  constructor() {
    void this.load();
  }

  /** Both reads at once; each fills its part on success and leaves it out on failure (Decision 7). */
  private async load(): Promise<void> {
    const [list, langs] = await Promise.allSettled([
      this.api.get<KataListPage>('/api/v1/katas', { offset: 0, limit: NEWEST }),
      this.api.get<FacetsResponse>('/api/v1/katas/facets', { field: 'language', limit: 50 }),
    ]);
    if (list.status === 'fulfilled') {
      const katas = list.value.katas.slice(0, NEWEST);
      this.newest.set(katas);
      this.total.set(katas.length ? (list.value.total ?? katas.length) : 0);
    }
    if (langs.status === 'fulfilled') this.languages.set(langs.value.values.filter((v) => v.count > 0));
  }

  // Scroll in place instead of a router fragment (anchorScrolling is off app-wide and the shell would move
  // focus to the h1 after a navigation); focus follows for keyboard users.
  protected toHow(event: Event): void {
    event.preventDefault();
    const h = this.how().nativeElement;
    h.scrollIntoView({ block: 'start' });
    h.focus({ preventScroll: true });
  }
}
