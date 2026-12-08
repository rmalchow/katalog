import { ChangeDetectionStrategy, Component, DestroyRef, ElementRef, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import {
  ATTEMPT_STATUS,
  Action,
  ApiClient,
  ApiError,
  Badge,
  Confirm,
  CopyCommand,
  DangerOp,
  DangerZone,
  Field,
  ErrorAlert,
  Events,
  Icon,
  Identifier,
  InstanceInfo,
  List,
  Notice,
  NotFound,
  Page,
  Passed,
  Row,
  Section,
  Session,
  Status,
  Time,
  Toasts,
  leadTech,
  messageFor,
  type AttemptDetail,
  type KataSummary,
  type PassedStreak,
  type QueryParams,
  type SearchResponse,
  type SharedActivity,
  type QuestionnairePage,
  type Review,
  type Questionnaire,
  type Submission,
  UnsavedInput,
} from '@katalog/shared';
import { PageTitle } from '../../title-strategy';
import { attemptCrumbs } from '../crumbs';
import { QUESTIONNAIRE_STATUS } from '../questionnaire/status';
import { AttemptQuizzes } from './attempt-quizzes';
import { OpenInBrowser } from '../../workbench/open-in-browser';
import { AttemptSummary } from './attempt-summary';
import { markPassedSeen, onDay, passedSeen } from './passed-moment';
import { PlatformReview } from './platform-review';
import { ReviewForm } from './review-form';
import { ReviewWaiting, type ReviewStrip } from './review-waiting';
import { kindLabels, trust, verdict } from './review-labels';

/**
 * Refusals of POST …/ai-review (platform-reviews Decision 4). The api's message carries the numbers and
 * times ("the next one is possible after 15:42 UTC"); these stand in when it has none.
 */
const AI_REFUSALS: Record<string, string> = {
  ai_off: 'Platform AI reviews are not enabled on this instance.',
  ai_budget_exhausted: "The instance's AI budget (daily or monthly cap) is used up; platform reviews are paused until it resets or an admin raises it.",
  ai_quota_daily: 'You have used your platform reviews of the last 24 hours; try again later.',
  ai_quota_submission: 'This submission already has its platform review; submit again for a new one.',
  submission_too_large: 'The changed files of this submission are too large for a platform review. Submit fewer or smaller changed files.',
  not_latest_submission: 'Only the latest submission can get a platform review.',
};

/** A review queued or running this long counts as failed on the page (review-on-submit Decision 7). */
const REVIEW_TIMEOUT_MS = 10 * 60 * 1000;
/** While a review is pending the page refetches this often, besides the live events. */
const REVIEW_POLL_MS = 15 * 1000;

/** `/attempts/:id`: design.md Decision 14. */
@Component({
  selector: 'kt-attempt-page',
  imports: [
    OpenInBrowser,
    RouterLink, Action, AttemptQuizzes, AttemptSummary, Badge, Confirm, CopyCommand, DangerOp, DangerZone, Field, ErrorAlert, Icon, Identifier, List, NotFound, Notice, Page, Passed, Row, Section,
    Status, Time, ReviewForm, PlatformReview, ReviewWaiting,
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
  private readonly instance = inject(InstanceInfo).instance;

  protected readonly attempt = signal<AttemptDetail | null>(null);
  protected readonly error = signal<unknown>(null);
  protected readonly notFound = signal(false);
  /** Set by attempt.deleted for this attempt, confirmed by a 404 (attempt-abandon design.md Decision 4). */
  protected readonly deleted = signal(false);
  /** An abandon, delete or restore request is running. */
  protected readonly abandoning = signal(false);
  private readonly router = inject(Router);
  private readonly toasts = inject(Toasts);
  protected readonly ATTEMPT_STATUS = ATTEMPT_STATUS;
  protected readonly trust = trust;
  protected readonly kindLabels = kindLabels;
  protected readonly verdict = verdict;
  protected readonly QUESTIONNAIRE_STATUS = QUESTIONNAIRE_STATUS;
  /** The learner's questionnaires linked to this attempt; never requested for other viewers. */
  protected readonly questionnaires = signal<Questionnaire[]>([]);

  protected readonly isLearner = computed(() => this.attempt()?.learner === this.session.me()?.handle);
  /** A guess at "may write the kata" (repos.CanWrite); the api decides and answers `forbidden`. */
  protected readonly mayReview = computed(() => {
    const a = this.attempt();
    const me = this.session.me();
    if (!a || !me || a.learner === me.handle) return false;
    return a.kata.owner === me.handle || (a.kata.owner === 'katalog' && me.role === 'admin');
  });
  protected readonly message = signal('');
  protected readonly requesting = signal(false);
  protected readonly requestError = signal<unknown>(null);
  /** Only the latest submission, with no open request and no human review, for a kata with another writer. */
  protected canRequest(s: Submission): boolean {
    const a = this.attempt();
    if (!a || !this.isLearner() || a.kata.humanReviewers === false) return false;
    if (s.number !== Math.max(...a.submissions.map((x) => x.number))) return false;
    return s.reviewRequest?.state !== 'open' && !s.reviews.some((r) => r.reviewerKind === 'human');
  }

  // Platform reviews (platform-reviews design.md Decision 18).
  /** The instance's AI block; an older api or an unreachable one counts as off. */
  protected readonly ai = computed(() => this.instance()?.ai ?? null);
  protected readonly aiOff = computed(() => (this.ai()?.reviews ?? 'off') === 'off');
  /** The server's disclosure line (Decision 16), without its URL: the page links "Details" to /legal/ai. */
  protected readonly disclosure = computed(() => {
    const ai = this.ai();
    if (!ai || this.aiOff()) return '';
    const model = ai.models?.review;
    if (ai.local) return `Submissions are reviewed by a language model on this instance's own infrastructure${model ? ` (${model})` : ''}.`;
    const who = model && ai.provider ? `${model} via ${ai.provider}` : (model ?? ai.provider);
    return `Submissions are reviewed by an AI provider${who ? ` (${who})` : ''}.`;
  });
  protected readonly aiRequesting = signal(false);
  /** The refusal text of the last request, by error code. */
  protected readonly aiRefusal = signal<string | null>(null);
  /** The learner's latest submission. */
  protected isLatest(s: Submission): boolean {
    return this.latest()?.id === s.id;
  }
  /** The request button is shown to the learner on the latest submission while reviews are on. */
  protected showAiRequest(s: Submission): boolean {
    return this.isLearner() && this.isLatest(s) && !this.aiOff();
  }
  /**
   * Whether the button is enabled: the api's `aiReviewAvailability` (review-on-submit Decision 3); an older
   * api: nothing queued or running, and no platform review yet unless the last job failed.
   */
  protected canRequestAi(s: Submission): boolean {
    if (!this.showAiRequest(s)) return false;
    const st = s.aiReview?.state;
    if (st === 'queued' || st === 'running') return false;
    if (s.aiReviewAvailability) return s.aiReviewAvailability.canRequest;
    return st === 'failed' || !s.reviews.some((r) => r.reviewerKind === 'server_ai');
  }
  /** Why the button is disabled, shown next to it up front; null when it is enabled. */
  protected aiRequestReason(s: Submission): string | null {
    if (this.canRequestAi(s)) return null;
    const st = s.aiReview?.state;
    if (st === 'queued') return 'Review queued… — see the indicator above.';
    if (st === 'running') return 'Review running… — see the indicator above.';
    const r = s.aiReviewAvailability?.reason;
    if (r?.code === 'ai_quota_submission' || (!r && s.reviews.some((x) => x.reviewerKind === 'server_ai'))) {
      return 'Reviewed by the platform · submit again for a new review.';
    }
    return r?.message || 'A platform review cannot be requested now.';
  }
  /** Who wrote a review row: the learner's own agent review is labelled as self-reported (review-on-submit Decision 8). */
  protected reviewerLabel(r: Review): string {
    if (r.reviewerKind === 'ai') {
      return r.reviewer === this.session.me()?.handle ? "Your agent's review (self-reported)" : `@${r.reviewer}'s agent review (self-reported)`;
    }
    return `${this.kindLabels[r.reviewerKind]} by @${r.reviewer}`;
  }

  // The waiting strip (review-on-submit Decision 7).
  /** Ticks every second while a review is pending, for the elapsed time. */
  private readonly now = signal(Date.now());
  /** Job id → when this page first saw it pending (an api without `createdAt`). */
  private readonly firstSeen = new Map<string, number>();
  /** The job this page saw pending, so its end shows as "done" instead of nothing. */
  private readonly watched = signal<string | null>(null);
  private readonly latestAi = computed(() => this.latest()?.aiReview ?? null);
  protected readonly strip = computed<ReviewStrip | null>(() => {
    const ai = this.latestAi();
    const sub = this.latest();
    if (!ai || !sub) return null;
    if (ai.state === 'queued' || ai.state === 'running') {
      const since = ai.createdAt ? Date.parse(ai.createdAt) : (this.firstSeen.get(ai.jobId) ?? this.now());
      const ms = this.now() - since;
      if (ms >= REVIEW_TIMEOUT_MS) {
        return { kind: 'failed', message: 'The review is taking far longer than expected.', canRequest: this.isLearner() };
      }
      return { kind: ai.state, seconds: ms / 1000 };
    }
    if (ai.state === 'failed') {
      if (!this.isLearner()) return null;
      return {
        kind: 'failed',
        message: ai.error?.message || 'The platform reviewer is unavailable right now. This request was not counted against your quota.',
        canRequest: this.canRequestAi(sub),
      };
    }
    if (ai.state === 'done' && this.watched() === ai.jobId) {
      const r = [...sub.reviews].reverse().find((x) => x.reviewerKind === 'server_ai'); // the newest
      if (!r) return null;
      return { kind: 'done', verdict: this.verdict[r.verdict].label, met: r.met, total: r.total };
    }
    return null;
  });

  /** The submission with the highest number, the only one a review can be requested on. */
  protected readonly latest = computed(() => {
    const subs = this.attempt()?.submissions ?? [];
    return subs.length ? subs.reduce((x, y) => (y.number > x.number ? y : x)) : null;
  });

  // The passed moment (passed-moment design.md): for the learner of a passed attempt.
  protected readonly passedShown = computed(() => this.attempt()?.status === 'passed' && this.isLearner());
  /** Expanded the first time per attempt and browser (Decision 2), then collapsed. */
  protected readonly passedExpanded = signal(true);
  /** Announce only when it opens expanded on its own, not when the learner reopens it. */
  protected readonly passedAnnounce = signal(false);
  protected readonly streak = signal<PassedStreak | null>(null);
  /** undefined while loading; null: none found, the catalogue link stands in. */
  protected readonly nextKata = signal<KataSummary | null | undefined>(undefined);
  protected readonly canRequestLatest = computed(() => {
    const l = this.latest();
    return !!l && this.canRequest(l);
  });
  protected readonly lead = computed(() => leadTech(this.attempt()?.kata));
  private passedFor: string | null = null;
  private extrasFor: string | null = null;
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef);

  protected readonly cloneUrl = computed(() => {
    const a = this.attempt();
    return a ? a.cloneUrl || `${location.origin}/git/${a.learner}/${a.name}.git` : '';
  });
  protected readonly titles = computed(() => new Map((this.attempt()?.objectives ?? []).map((o) => [o.id, o.title])));
  /** page-breadcrumbs: `@bob / Workspaces / go-practice / go-worker-pool / Your attempt`; empty until loaded. */
  protected readonly crumbs = computed(() => {
    const a = this.attempt();
    return a ? attemptCrumbs(a, this.session.me()?.handle) : [];
  });
  /** The page heading names whose attempt it is; the kata's title heads the summary card (attempt-summary Decision 1). */
  protected readonly heading = computed(() => {
    const a = this.attempt();
    if (!a) return 'Attempt';
    return this.isLearner() ? 'Your attempt' : `Attempt by @${a.learner}`;
  });

  constructor() {
    effect(() => void this.load(this.id()));
    effect(() => {
      const learner = !!this.attempt() && this.isLearner();
      const id = this.id();
      untracked(() => (learner ? void this.loadQuestionnaires(id) : this.questionnaires.set([])));
    });
    // Set up once per attempt when it is (or becomes, live) passed: expanded unless seen in this browser.
    effect(() => {
      const id = this.id();
      if (!this.passedShown() || this.passedFor === id) return;
      untracked(() => {
        this.passedFor = id;
        this.extrasFor = null;
        this.streak.set(null);
        this.nextKata.set(undefined);
        const seen = passedSeen(id);
        this.passedExpanded.set(!seen);
        this.passedAnnounce.set(!seen);
        if (!seen) markPassedSeen(id);
      });
    });
    // The streak and the next kata are read only once the moment is expanded, once per attempt.
    effect(() => {
      const a = this.attempt();
      const id = this.id();
      if (!a || !this.passedShown() || !this.passedExpanded() || this.extrasFor === id) return;
      untracked(() => {
        this.extrasFor = id;
        void this.loadStreak(a);
        void this.loadNextKata(a);
      });
    });
    inject(Events).on(
      ['questionnaire.created', 'questionnaire.answered', 'questionnaire.submitted', 'questionnaire.declined', 'questionnaire.cancelled', 'questionnaire.expired'],
      (e) => e.attempt === this.id() && !!this.attempt() && this.isLearner(),
      () => this.loadQuestionnaires(this.id()),
    );
    inject(Events).on(
      ['attempt.updated', 'submission.created', 'review.posted', 'review.requested', 'review.request.withdrawn'],
      (e) => e.attempt === this.id(),
      () => this.refresh(),
    );
    // on() also runs the callback after a stream reconnect, so only a 404 counts as deleted (as for workspaces).
    inject(Events).on(['attempt.deleted'], (e) => e.attempt === this.id(), () => this.confirmDeleted());
    // A platform review's job moving queued → running → done/failed (ai-provider's event; `attempt` from the payload).
    inject(Events).on(['ai.job.updated'], (e) => e.attempt === this.id(), () => this.refresh());
    // While the latest submission's review is pending: tick the elapsed time and refetch now and then, in case
    // a live event is missed; it stops at done, failed or the page's timeout (review-on-submit Decision 7).
    const destroyRef = inject(DestroyRef);
    let timer: ReturnType<typeof setInterval> | null = null;
    const stopTimer = () => {
      if (timer) clearInterval(timer);
      timer = null;
    };
    destroyRef.onDestroy(stopTimer);
    effect(() => {
      const ai = this.latestAi();
      const pending = !!ai && (ai.state === 'queued' || ai.state === 'running');
      untracked(() => {
        if (!pending || !ai) return stopTimer();
        if (!this.firstSeen.has(ai.jobId)) this.firstSeen.set(ai.jobId, Date.now());
        this.watched.set(ai.jobId);
        if (timer) return;
        let ticks = 0;
        this.now.set(Date.now());
        timer = setInterval(() => {
          this.now.set(Date.now());
          if (++ticks % (REVIEW_POLL_MS / 1000) === 0) void this.refresh();
          const s = this.strip();
          if (s?.kind === 'failed') stopTimer();
        }, 1000);
      });
    });
    // A typed review-request message is unsaved input (follow-agent design.md Decision 6).
    inject(UnsavedInput).track(() => !!this.message().trim() && !this.requesting());
  }

  /**
   * The learner's current streak from the shared activity read (own activity is always readable), in the
   * browser's zone; left out when it fails or is 0 (Decision 5).
   */
  private async loadStreak(a: AttemptDetail): Promise<void> {
    const url = `/api/v1/users/${encodeURIComponent(a.learner)}/activity`;
    const tz = Intl.DateTimeFormat().resolvedOptions().timeZone;
    let act: SharedActivity;
    try {
      // Encoded by hand: HttpParams leaves the "/" of "Europe/Berlin" bare.
      act = await this.api.get<SharedActivity>(tz ? `${url}?tz=${encodeURIComponent(tz)}` : url).catch((e: unknown) => {
        // A zone the server's tzdata does not know yet: fall back to UTC, as the dashboard does.
        if (tz && e instanceof ApiError && e.status === 400) return this.api.get<SharedActivity>(url);
        throw e;
      });
    } catch {
      return;
    }
    if (this.extrasFor !== this.id() || act.streaks.current < 1) return;
    const today = !!a.passedAt && onDay(a.passedAt, act.to, act.timeZone);
    this.streak.set({ days: act.streaks.current, today });
  }

  /**
   * A next kata: the most popular one in the same lead technology that the learner has not passed (the
   * catalogue's own `forMe` filter), one filter-only search request (Decision 6). null: the catalogue link.
   */
  private async loadNextKata(a: AttemptDetail): Promise<void> {
    const q: QueryParams = { forMe: true, sort: 'popular', limit: 3 };
    if (a.kata.languages?.[0]) q['language'] = a.kata.languages[0];
    else if (a.kata.tools?.[0]) q['tool'] = a.kata.tools[0];
    let next: KataSummary | null = null;
    try {
      const r = await this.api.get<SearchResponse>('/api/v1/search/katas', q);
      next = r.results.map((x) => x.kata).find((k) => !(k.owner === a.kata.owner && k.name === a.kata.name)) ?? null;
    } catch {
      // the catalogue link stands in
    }
    if (this.extrasFor === this.id()) this.nextKata.set(next);
  }

  /** "Request a review" in the passed moment opens the latest submission's request control and focuses its message. */
  protected openRequest(): void {
    const d = this.host.nativeElement.querySelector<HTMLDetailsElement>('details[data-testid="request-review"]');
    if (!d) return;
    d.open = true;
    d.querySelector('textarea')?.focus();
  }

  /** Quiet: keeps the shown list when the request fails. */
  private async loadQuestionnaires(id: string): Promise<void> {
    try {
      const r = await this.api.get<QuestionnairePage>('/api/v1/questionnaires', { attempt: id, limit: 100 });
      if (id === this.id()) this.questionnaires.set(r.items);
    } catch {
      // keep what is shown
    }
  }

  protected async request(submission: string): Promise<void> {
    this.requesting.set(true);
    this.requestError.set(null);
    try {
      const message = this.message().trim();
      await this.api.post(`/api/v1/submissions/${encodeURIComponent(submission)}/review-requests`, message ? { message } : {});
      this.message.set('');
      await this.refresh();
    } catch (e) {
      this.requestError.set(e);
    } finally {
      this.requesting.set(false);
    }
  }

  protected async requestAi(submission: string): Promise<void> {
    this.aiRequesting.set(true);
    this.aiRefusal.set(null);
    try {
      await this.api.post(`/api/v1/submissions/${encodeURIComponent(submission)}/ai-review`, {});
      await this.refresh();
    } catch (e) {
      this.aiRefusal.set(e instanceof ApiError && AI_REFUSALS[e.code] ? e.message || AI_REFUSALS[e.code] : messageFor(e));
    } finally {
      this.aiRequesting.set(false);
    }
  }

  protected async withdraw(id: string): Promise<void> {
    this.error.set(null);
    try {
      await this.api.delete(`/api/v1/review-requests/${encodeURIComponent(id)}`);
      await this.refresh();
    } catch (e) {
      this.error.set(e);
    }
  }

  private async confirmDeleted(): Promise<void> {
    try {
      await this.api.get<AttemptDetail>(`/api/v1/attempts/${encodeURIComponent(this.id())}`);
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) this.deleted.set(true);
    }
  }

  /**
   * Abandon (attempt-abandon design.md Decision 1): an attempt without submissions is deleted for good and the
   * page goes to the learner's attempts; one with submissions is hidden (PUT …/abandoned) and stays shown with
   * its badge and Restore.
   */
  protected async abandon(a: AttemptDetail): Promise<void> {
    this.error.set(null);
    this.abandoning.set(true);
    const url = `/api/v1/attempts/${encodeURIComponent(a.id)}`;
    try {
      if (a.submissionCount === 0) {
        await this.api.delete(url);
        this.toasts.success(`Deleted ${a.name}.`);
        await this.router.navigate(['/katas/attempts'], { replaceUrl: true });
        return;
      }
      this.attempt.set(await this.api.put<AttemptDetail>(`${url}/abandoned`, {}));
      this.toasts.success(`Abandoned ${a.name}. It is hidden from your lists until you restore it.`);
    } catch (e) {
      this.error.set(e);
    } finally {
      this.abandoning.set(false);
    }
  }

  protected async restore(a: AttemptDetail): Promise<void> {
    this.error.set(null);
    this.abandoning.set(true);
    try {
      this.attempt.set(await this.api.delete<AttemptDetail>(`/api/v1/attempts/${encodeURIComponent(a.id)}/abandoned`));
      this.toasts.success(`Restored ${a.name}.`);
    } catch (e) {
      this.error.set(e);
    } finally {
      this.abandoning.set(false);
    }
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
