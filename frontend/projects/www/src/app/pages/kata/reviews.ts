import { Component, effect, inject, signal, untracked } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Action, ApiClient, ErrorAlert, Events, List, Row, Section, Time, type ReviewRequest } from '@katalog/shared';
import { KataPage } from './kata';

interface Page {
  items: ReviewRequest[];
  next: string | null;
}

/** `/katas/:owner/:name/reviews`: the Reviews tab (review-requests design.md Decision 8): open, then answered. */
@Component({
  selector: 'kt-kata-reviews',
  imports: [RouterLink, Action, ErrorAlert, List, Row, Section, Time],
  template: `
    @if (!page.signedIn()) {
      <kt-section heading="Sign in to see review requests" icon="lock">
        <p class="muted">Review requests are shown to signed-in users.</p>
        <p><a ktAction tone="primary" routerLink="/signin" [queryParams]="{ returnTo: page.returnTo() }">Sign in</a></p>
      </kt-section>
    } @else {
      <kt-error-alert [error]="error()" />
      @if (loaded() && !open().items.length && !answered().items.length) {
        <kt-section heading="Review requests" icon="agent" empty>
          <p data-testid="reviews-empty">No review requests yet. Learners can ask for a human review once the kata is published.</p>
        </kt-section>
      } @else {
        @if (open().items.length) {
          <kt-section heading="Open" icon="agent">
            <kt-list label="Open review requests" [count]="open().items.length">
              @for (r of open().items; track r.id) {
                <li ktRow [link]="['/attempts', r.attempt.id]">
                  &#64;{{ r.learner }} · {{ r.attempt.name }} · submission {{ r.submission.number }}
                  @if (r.message) { <span secondary class="msg">{{ r.message }}</span> }
                  <kt-time end [value]="r.createdAt" />
                </li>
              }
              @if (open().next) {
                <div foot><button ktAction type="button" [busy]="busy()" (click)="more('open')">Load more</button></div>
              }
            </kt-list>
          </kt-section>
        }
        @if (answered().items.length) {
          <kt-section heading="Answered" icon="ok">
            <kt-list label="Answered review requests" [count]="answered().items.length">
              @for (r of answered().items; track r.id) {
                <li ktRow [link]="['/attempts', r.attempt.id]">
                  &#64;{{ r.learner }} · {{ r.attempt.name }} · submission {{ r.submission.number }}
                  <kt-time end [value]="r.closedAt ?? r.createdAt" />
                </li>
              }
              @if (answered().next) {
                <div foot><button ktAction type="button" [busy]="busy()" (click)="more('answered')">Load more</button></div>
              }
            </kt-list>
          </kt-section>
        }
      }
    }
  `,
  styles: `
    :host { display: contents; }
    p { margin: 0; }
    .msg { white-space: normal; overflow-wrap: anywhere; }
  `,
})
export class KataReviewsPage {
  protected readonly page = inject(KataPage);
  private readonly api = inject(ApiClient);
  protected readonly open = signal<Page>({ items: [], next: null });
  protected readonly answered = signal<Page>({ items: [], next: null });
  protected readonly loaded = signal(false);
  protected readonly busy = signal(false);
  protected readonly error = signal<unknown>(null);
  private seq = 0;

  constructor() {
    this.page.tab.set('reviews');
    effect(() => {
      const [signedIn] = [this.page.signedIn(), this.page.owner(), this.page.name()];
      untracked(() => (signedIn ? void this.load() : this.loaded.set(false)));
    });
    inject(Events).on(
      ['review.requested', 'review.request.withdrawn', 'review.posted'],
      (e) => this.page.isThis(e.kata),
      () => this.load(true),
    );
  }

  private url(state: string, after?: string | null): string {
    const q = new URLSearchParams({ state, limit: '20' });
    if (after) q.set('after', after);
    return `/api/v1/katas/${encodeURIComponent(this.page.owner())}/${encodeURIComponent(this.page.name())}/review-requests?${q}`;
  }

  /** `quiet`: a live refresh keeps what is shown and ignores failures. */
  private async load(quiet = false): Promise<void> {
    const n = ++this.seq;
    try {
      const [o, a] = await Promise.all([this.api.get<Page>(this.url('open')), this.api.get<Page>(this.url('answered'))]);
      if (n !== this.seq) return;
      this.open.set(o);
      this.answered.set(a);
      this.error.set(null);
      this.loaded.set(true);
    } catch (e) {
      if (n === this.seq && !quiet) this.error.set(e);
    }
  }

  protected async more(which: 'open' | 'answered'): Promise<void> {
    const sig = which === 'open' ? this.open : this.answered;
    this.busy.set(true);
    try {
      const p = await this.api.get<Page>(this.url(which, sig().next));
      sig.set({ items: [...sig().items, ...p.items], next: p.next });
    } catch (e) {
      this.error.set(e);
    } finally {
      this.busy.set(false);
    }
  }
}
