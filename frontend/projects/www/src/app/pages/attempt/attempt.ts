import { DatePipe } from '@angular/common';
import { Component, computed, effect, inject, input, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { ApiClient, ApiError, Session, type AttemptDetail, type ReviewerKind, type Trust, type Verdict } from '@katalog/shared';
import { PageTitle } from '../../title-strategy';
import { CopyCommand } from '../../ui/copy-command';
import { ErrorAlert } from '../../ui/error-alert';
import { RelativeTime } from '../../ui/relative-time';
import { StatusBadge } from '../../ui/status-badge';
import { NotFoundPage } from '../not-found/not-found';
import { ReviewForm } from './review-form';

const trustLabels: Record<Trust, string> = { self_reported: 'self-reported', reviewer: 'reviewer', trusted: 'trusted' };
const kindLabels: Record<ReviewerKind, string> = { ai: 'AI review', human: 'Human review', server_ai: 'Server AI review' };
const verdictLabels: Record<Verdict, string> = { passed: 'passed', needs_work: 'needs work' };

/** `/attempts/:id`, design.md Decision 8. */
@Component({
  selector: 'kt-attempt-page',
  imports: [DatePipe, RouterLink, CopyCommand, ErrorAlert, RelativeTime, StatusBadge, NotFoundPage, ReviewForm],
  templateUrl: './attempt.html',
  styleUrl: './attempt.scss',
})
export class AttemptPage {
  readonly id = input.required<string>();

  private readonly api = inject(ApiClient);
  private readonly session = inject(Session);
  private readonly title = inject(PageTitle);

  protected readonly attempt = signal<AttemptDetail | null>(null);
  protected readonly error = signal<unknown>(null);
  protected readonly notFound = signal(false);
  protected readonly trustLabels = trustLabels;
  protected readonly kindLabels = kindLabels;
  protected readonly verdictLabels = verdictLabels;

  protected readonly isLearner = computed(() => this.attempt()?.learner === this.session.me()?.handle);
  /** A guess at "may write the kata" (repos.CanWrite); the api decides and answers `forbidden`. */
  protected readonly mayReview = computed(() => {
    const a = this.attempt();
    const me = this.session.me();
    if (!a || !me || a.learner === me.handle) return false;
    return a.kata.owner === me.handle || (a.kata.owner === 'katalog' && me.role === 'admin');
  });
  protected readonly cloneUrl = computed(() => {
    const a = this.attempt();
    return a ? a.cloneUrl || `${location.origin}/git/${a.learner}/${a.name}.git` : '';
  });
  protected readonly titles = computed(
    () => new Map((this.attempt()?.objectives ?? []).map((o) => [o.id, o.title])),
  );

  constructor() {
    effect(() => void this.load(this.id()));
  }

  async load(id = this.id()): Promise<void> {
    this.error.set(null);
    try {
      const a = await this.api.get<AttemptDetail>(`/api/v1/attempts/${encodeURIComponent(id)}`);
      this.attempt.set(a);
      this.notFound.set(false);
      this.title.set(`${a.name} · ${a.learner}`);
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) this.notFound.set(true);
      else this.error.set(e);
    }
  }
}
