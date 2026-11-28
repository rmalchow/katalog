import { Component, computed, inject, input, linkedSignal, signal } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Action, ApiClient, Badge, Card, Difficulty, ErrorAlert, Icon, Session, TechPill, type Kata, type StarState } from '@katalog/shared';

/**
 * The kata page's sidebar (kata-page-layout design.md Decisions 2, 3, 6): a Stats card and an About card,
 * the same on every tab (the clone command is on the Overview, kata-settings-tab design.md Decision 4), from the kata detail (the latest version's metadata, whatever version is selected).
 */
@Component({
  selector: 'kt-kata-sidebar',
  imports: [RouterLink, Action, Badge, Card, Difficulty, ErrorAlert, Icon, TechPill],
  template: `
    <kt-card heading="Stats" icon="users">
      <p class="stats" data-testid="stats">
        <span><span class="kit-num">{{ started() }}</span> {{ started() === 1 ? 'attempt' : 'attempts' }}</span>
        · <span><span class="kit-num">{{ passed() }}</span> passed</span>
        @if (rate() !== null) { · <span><span class="kit-num">{{ rate() }} %</span> pass rate</span> }
      </p>
      <p data-testid="open-reviews">
        <a [routerLink]="['/katas', kata().owner, kata().name, 'reviews']"><span class="kit-num">{{ openReviews() }}</span> open review {{ openReviews() === 1 ? 'request' : 'requests' }}</a>
      </p>
      <p class="star" data-testid="star">
        @if (session.me()) {
          <button ktAction type="button" icon="star" [busy]="starBusy()" [attr.aria-pressed]="star().starred" (click)="toggleStar()">
            Star · <span class="kit-num">{{ star().stars }}</span>
          </button>
        } @else {
          <span><span aria-hidden="true">★ </span><span class="kit-num">{{ star().stars }}</span><span class="visually-hidden"> {{ star().stars === 1 ? 'star' : 'stars' }}</span></span>
          <a routerLink="/signin" [queryParams]="{ returnTo: router.url }">Sign in to star</a>
        }
      </p>
      <kt-error-alert [error]="starError()" />
    </kt-card>
    <kt-card heading="About" icon="info">
      <p>by <a [routerLink]="['/', kata().owner]">&#64;{{ kata().owner }}</a>
        @for (a of kata().authors ?? []; track $index) {
          · @if (a.url) { <a [href]="a.url" rel="noopener noreferrer">{{ a.name }}</a> } @else { {{ a.name }} }
        }
      </p>
      @if (kata().license; as l) { <p>{{ l }}</p> }
      @if (kata().languages?.length || kata().tools?.length || kata().topics?.length) {
        <p class="row">
          @for (x of kata().languages ?? []; track x) { <kt-tech [value]="x" /> }
          @for (x of kata().tools ?? []; track x) { <kt-tech [value]="x" /> }
          @for (x of kata().topics ?? []; track x) { <kt-badge>#{{ x }}</kt-badge> }
        </p>
      }
      @if (kata().difficulty || kata().estimatedMinutes) {
        <p class="row">
          @if (kata().difficulty; as d) { <kt-difficulty [value]="d" /> }
          @if (kata().estimatedMinutes; as min) { <kt-badge icon="clock"><span class="kit-num">~{{ min }} min</span></kt-badge> }
        </p>
      }
      @if (kata().checked) {
        <!-- kata-checks Decision 11: neutral, never an outcome or findings. -->
        <p class="checked" data-testid="checked"><kt-icon name="check" /> <span><strong>Checked</strong> <span class="muted">The instance's automated kata check reviewed this version.</span></span></p>
      }
      <p class="short">
        <a class="kit-num" data-testid="short-url" [href]="kata().shortUrl">k/{{ kata().shortId }}</a>
        <button ktAction type="button" kind="icon" [icon]="copied() ? 'check' : 'copy'" [aria-label]="copied() ? 'Copied' : 'Copy short link'" (click)="copyShort()">
          <span class="visually-hidden" aria-live="polite">{{ copied() ? 'Copied' : '' }}</span>
        </button>
      </p>
    </kt-card>
  `,
  styles: `
    :host { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(16rem, 100%), 1fr)); align-items: start; gap: var(--space-4); min-width: 0; } /* side by side when inline above the content, stacked beside the column */
    p { margin: 0; overflow-wrap: anywhere; }
    .row { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); }
    .star { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); margin-top: var(--space-2); }
    /* Your own star: filled yellow while starred, the plain outline again once unstarred. */
    .star button[aria-pressed='true'] ::ng-deep kt-icon svg { fill: var(--color-star); stroke: var(--color-star-line); }
    .checked { display: flex; align-items: baseline; gap: var(--space-2); }
    .checked .muted { display: block; color: var(--color-text-muted); font-size: var(--font-size-s); }
    .short { display: flex; align-items: center; gap: var(--space-1); color: var(--color-text-muted); }
  `,
})
export class KataSidebar {
  readonly kata = input.required<Kata>();

  protected readonly started = computed(() => this.kata().stats?.attemptsStarted ?? 0);
  protected readonly openReviews = computed(() => this.kata().stats?.openReviewRequests ?? 0);
  protected readonly passed = computed(() => this.kata().stats?.attemptsPassed ?? 0);
  /** From 5 attempts on: below that a rate is noise ("1 of 1" is not "100 %"). */
  protected readonly rate = computed(() => (this.started() >= 5 ? Math.round((100 * this.passed()) / this.started()) : null));
  protected readonly copied = signal(false);

  protected readonly session = inject(Session);
  protected readonly router = inject(Router);
  private readonly api = inject(ApiClient);
  /** Reset whenever the kata (re)loads; otherwise set only from the api's answer, never optimistically. */
  protected readonly star = linkedSignal<StarState>(() => ({ stars: this.kata().stars ?? 0, starred: !!this.kata().starred }));
  protected readonly starBusy = signal(false);
  protected readonly starError = signal<unknown>(null);

  protected async toggleStar(): Promise<void> {
    if (this.starBusy()) return;
    const k = this.kata();
    const url = `/api/v1/katas/${encodeURIComponent(k.owner)}/${encodeURIComponent(k.name)}/star`;
    this.starBusy.set(true);
    this.starError.set(null);
    try {
      this.star.set(await (this.star().starred ? this.api.delete<StarState>(url) : this.api.put<StarState>(url)));
    } catch (e) {
      this.starError.set(e); // toggle and count stay as they were
    } finally {
      this.starBusy.set(false);
    }
  }

  protected async copyShort(): Promise<void> {
    try {
      await navigator.clipboard.writeText(this.kata().shortUrl);
      this.copied.set(true);
      setTimeout(() => this.copied.set(false), 2000);
    } catch {
      // No clipboard (insecure context, denied): the URL stays visible to select by hand.
    }
  }
}
