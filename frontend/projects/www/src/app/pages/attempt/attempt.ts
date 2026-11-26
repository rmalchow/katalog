import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import {
  ATTEMPT_STATUS,
  Action,
  ApiClient,
  ApiError,
  Badge,
  CopyCommand,
  ErrorAlert,
  Events,
  Icon,
  Identifier,
  List,
  NotFound,
  Page,
  Progress,
  Props,
  Row,
  Section,
  Session,
  Status,
  Time,
  formatDate,
  formatRelative,
  type AttemptDetail,
  type BadgeTone,
  type Prop,
  type ReviewerKind,
  type Trust,
  type Verdict,
} from '@katalog/shared';
import { PageTitle } from '../../title-strategy';
import { ReviewForm } from './review-form';

const trust: Record<Trust, { label: string; tone: BadgeTone }> = {
  self_reported: { label: 'Self-reported', tone: 'neutral' },
  reviewer: { label: 'Reviewer', tone: 'info' },
  trusted: { label: 'Trusted', tone: 'ok' },
};
const kindLabels: Record<ReviewerKind, string> = { ai: 'AI review', human: 'Human review', server_ai: 'Server AI review' };
const verdict: Record<Verdict, { label: string; tone: BadgeTone }> = {
  passed: { label: 'Passed', tone: 'ok' },
  needs_work: { label: 'Needs work', tone: 'bad' },
};

/** `/attempts/:id`: design.md Decision 14. */
@Component({
  selector: 'kt-attempt-page',
  imports: [
    RouterLink, Action, Badge, CopyCommand, ErrorAlert, Icon, Identifier, List, NotFound, Page, Progress, Props, Row, Section,
    Status, Time, ReviewForm,
  ],
  changeDetection: ChangeDetectionStrategy.OnPush,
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
  protected readonly ATTEMPT_STATUS = ATTEMPT_STATUS;
  protected readonly trust = trust;
  protected readonly kindLabels = kindLabels;
  protected readonly verdict = verdict;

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
  protected readonly titles = computed(() => new Map((this.attempt()?.objectives ?? []).map((o) => [o.id, o.title])));
  protected readonly lede = computed(() => {
    const a = this.attempt();
    return a ? `Attempt by @${a.learner} · started ${formatRelative(new Date(a.startedAt), new Date())}` : '';
  });
  protected readonly props = computed<Prop[]>(() => {
    const a = this.attempt();
    if (!a) return [];
    return [
      { label: 'Kata', value: `${a.kata.owner}/${a.kata.name}`, mono: true },
      { label: 'Version', value: a.version, mono: true },
      { label: 'Progress', value: `${a.progress.met} of ${a.progress.total} objectives met` },
      { label: 'Submissions', value: a.submissionCount },
      { label: 'Started', value: formatDate(new Date(a.startedAt), true) },
      { label: 'Last activity', value: formatRelative(new Date(a.lastActivityAt), new Date()) },
    ];
  });

  constructor() {
    effect(() => void this.load(this.id()));
    inject(Events).on(
      ['attempt.updated', 'submission.created', 'review.posted'],
      (e) => e.attempt === this.id(),
      () => this.refresh(),
    );
  }

  /** Live refetch (design.md Decision 10): keeps what is shown, no error on failure. */
  async refresh(): Promise<void> {
    try {
      const a = await this.api.get<AttemptDetail>(`/api/v1/attempts/${encodeURIComponent(this.id())}`);
      this.attempt.set(a);
      this.notFound.set(false);
      this.title.set(`${a.name} · ${a.learner}`);
    } catch {
      // keep the shown attempt; the next event tries again
    }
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
