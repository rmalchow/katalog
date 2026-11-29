import {
  ChangeDetectionStrategy, Component, DestroyRef, ElementRef, Injector, afterNextRender, computed, effect, inject, input, signal, untracked,
} from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import {
  Action,
  ApiClient,
  ApiError,
  Badge,
  ChoiceGroup,
  Confirm,
  ErrorAlert,
  Events,
  Icon,
  NotFound,
  Notice,
  Page,
  Prose,
  Scale,
  Session,
  Stepper,
  formatDate,
  type AnswerValue,
  type BadgeTone,
  type ChoiceOption,
  type ChoiceValue,
  type NoticeTone,
  type Attempt,
  type Question,
  type Questionnaire,
  type QuestionnaireStatus,
  type StepperStep,
} from '@katalog/shared';
import { renderMarkdown } from '@katalog/shared/markdown';
import { PageTitle } from '../../title-strategy';
import { attemptCrumbs, profileCrumb, refName, workspaceCrumbs } from '../crumbs';

type Local = AnswerValue | null;
export type SaveState = 'idle' | 'saving' | 'saved' | 'failed';

/** Draft saves wait this long after the last change (design.md Decision 15). */
export const SAVE_DELAY_MS = 500;

const STATUS: Record<QuestionnaireStatus, { label: string; tone: BadgeTone }> = {
  open: { label: 'Open', tone: 'info' },
  submitted: { label: 'Submitted', tone: 'ok' },
  declined: { label: 'Declined', tone: 'neutral' },
  cancelled: { label: 'Withdrawn', tone: 'neutral' },
  expired: { label: 'Expired', tone: 'warn' },
};

const FINAL_NOTICE: Record<Exclude<QuestionnaireStatus, 'open'>, { text: string; tone: NoticeTone }> = {
  submitted: { text: 'Sent to your agent. You can go back to your terminal.', tone: 'ok' },
  declined: { text: 'You declined these questions. Your agent has been told.', tone: 'info' },
  cancelled: { text: 'Your agent withdrew these questions.', tone: 'info' },
  expired: { text: 'These questions expired before they were sent.', tone: 'warn' },
};

/** The value as the api stores it: an empty string, list or "Other" text is no answer (null). */
export function normalise(v: Local | undefined): AnswerValue | null {
  if (v === null || v === undefined) return null;
  if (typeof v === 'string') return v === '' ? null : v;
  if (Array.isArray(v)) return v.length ? v : null;
  if (typeof v === 'object') return v.other.trim() === '' ? null : v;
  return v;
}

/**
 * An answer as plain text: option labels for option ids, "Other: …" for an own answer; null when unanswered.
 * `x` may be missing (the question is unknown): the value is shown as it is.
 */
export function answerText(x: Question | undefined, value: Local | undefined): string | null {
  const v = normalise(value);
  if (v === null) return null;
  const label = (id: string) => x?.options?.find((o) => o.id === id)?.label ?? id;
  if (typeof v === 'number') return String(v);
  if (typeof v === 'string') return x?.type === 'text' ? v : label(v);
  if (Array.isArray(v)) return v.map(label).join(', ');
  return `Other: ${v.other}`;
}

/** "23 h", "40 min", "3 days": time until `then`. */
function timeLeft(then: Date, now: Date): string {
  const min = Math.max(0, Math.floor((then.getTime() - now.getTime()) / 60_000));
  if (min < 60) return `${Math.max(1, min)} min`;
  const h = Math.floor(min / 60);
  if (h < 48) return `${h} h`;
  return `${Math.floor(h / 24)} days`;
}

/**
 * `/q/:id` (questionnaires design.md Decision 15): one question per step, the step in `?step=` (`1`…`n`,
 * `review`), drafts saved one question at a time, a review step that submits, "Not now" that declines.
 * Final questionnaires are the same steps read-only, opening on the review step.
 */
@Component({
  selector: 'kt-questionnaire-page',
  imports: [RouterLink, Action, Badge, ChoiceGroup, Confirm, ErrorAlert, Icon, NotFound, Notice, Page, Prose, Scale, Stepper],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './questionnaire.html',
  styleUrl: './questionnaire.scss',
})
export class QuestionnairePage {
  readonly id = input.required<string>();
  /** `?step=`: `1`…`n` or `review`; anything else is the default step. */
  readonly step = input<string | undefined>();

  private readonly api = inject(ApiClient);
  private readonly router = inject(Router);
  private readonly session = inject(Session);
  private readonly title = inject(PageTitle);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly injector = inject(Injector);

  protected readonly STATUS = STATUS;
  protected readonly FINAL_NOTICE = FINAL_NOTICE;

  readonly q = signal<Questionnaire | null>(null);
  /** The linked attempt, read for the breadcrumb (page-breadcrumbs design.md Decision 5); null before or on failure. */
  readonly linkedAttempt = signal<Attempt | null>(null);
  readonly answers = signal<Record<string, Local>>({});
  readonly saveState = signal<SaveState>('idle');
  readonly notFound = signal(false);
  readonly error = signal<unknown>(null);
  protected readonly busy = signal(false);
  private readonly now = signal(new Date());

  /** Edited here and not yet sent (or sent and failed). */
  private readonly dirty = new Set<string>();
  /** A PUT is in flight. */
  private readonly saving = new Set<string>();
  private readonly failed = new Set<string>();
  private readonly inflight = new Set<Promise<void>>();
  private savedOnce = false;
  private timer: ReturnType<typeof setTimeout> | undefined;

  protected readonly open = computed(() => this.q()?.status === 'open');
  protected readonly questions = computed(() => this.q()?.questions ?? []);
  protected readonly reviewIndex = computed(() => this.questions().length);

  /** The current step: an index into the questions, or `reviewIndex()` for the review step. */
  readonly index = computed(() => {
    const q = this.q();
    if (!q) return 0;
    const n = q.questions.length;
    const s = this.step();
    if (s === 'review') return n;
    const i = Number(s);
    if (s && Number.isInteger(i) && i >= 1 && i <= n) return i - 1;
    return q.status === 'open' ? 0 : n;
  });
  protected readonly current = computed((): Question | null => this.questions()[this.index()] ?? null);

  protected readonly answeredCount = computed(() => this.questions().filter((x) => normalise(this.answers()[x.id]) !== null).length);

  protected readonly steps = computed((): StepperStep[] => [
    ...this.questions().map((x) => ({ label: x.label || 'Question', done: normalise(this.answers()[x.id]) !== null, required: x.required })),
    { label: 'Review', unnumbered: true },
  ]);

  /** Per question what keeps it from being submitted, or null. */
  protected readonly problems = computed(() => {
    const out = new Map<string, string>();
    for (const x of this.questions()) {
      const v = normalise(this.answers()[x.id]);
      if (x.required && v === null) out.set(x.id, 'Required, not answered yet');
      // An unanswered optional question is fine; a started one needs its `min` (CheckComplete in the api).
      else if (x.type === 'multiple' && Array.isArray(v) && (x.min ?? 0) > v.length) out.set(x.id, `Choose at least ${x.min}`);
    }
    return out;
  });

  /**
   * A kata quiz (questionnaires-in-git Decision 11): its quiz id, the attempted kata and version, and the
   * answer file the agent commits to; null for an ad-hoc questionnaire.
   */
  protected readonly quiz = computed(() => {
    const q = this.q();
    if (!q?.quiz) return null;
    const of = [q.kata, q.version].filter(Boolean).join(' ');
    return { id: q.quiz, of: of ? ` of ${of}` : '', path: `answers/${q.quiz}.yaml` };
  });

  protected readonly from = computed(() => {
    const c = this.q()?.client;
    return c ? `From ${c}` : 'From you';
  });

  protected readonly when = computed(() => {
    const q = this.q();
    if (!q) return '';
    const end = q.submittedAt ?? q.endedAt;
    switch (q.status) {
      case 'open':
        return `expires in ${timeLeft(new Date(q.expiresAt), this.now())}`;
      case 'submitted':
        return end ? `submitted ${formatDate(new Date(end), true)}` : 'submitted';
      case 'declined':
        return end ? `declined ${formatDate(new Date(end), true)}` : 'declined';
      case 'cancelled':
        return end ? `withdrawn ${formatDate(new Date(end), true)}` : 'withdrawn';
      default:
        return `expired ${formatDate(new Date(end ?? q.expiresAt), true)}`;
    }
  });

  protected readonly introHtml = computed(() => {
    const t = this.q()?.intro;
    return t ? renderMarkdown(t, { headingLevel: 3 }) : null;
  });
  protected readonly promptHtml = computed(() => {
    const x = this.current();
    return x ? renderMarkdown(x.prompt, { headingLevel: 3 }) : '';
  });

  /**
   * page-breadcrumbs design.md Decision 5: below its attempt (wherever that hangs) or its workspace,
   * otherwise below `@bob / Overview`, where it is listed (profile-crumbs design.md Decision 5); only the
   * owner ever sees the page. While the attempt is read, or when that fails, below `@bob / Attempts`.
   */
  protected readonly crumbs = computed(() => {
    const q = this.q();
    const h = this.session.me()?.handle;
    if (!q) return [];
    const title = { label: q.title };
    const a = this.linkedAttempt();
    if (!h) return [title];
    if (q.attempt && a?.id === q.attempt) return [...attemptCrumbs(a, h), title];
    if (q.attempt) return [profileCrumb(h), { label: 'Attempts', link: ['/', h, 'attempts'] }, title];
    if (q.workspace && q.workspaceId) return [...workspaceCrumbs(h, { id: q.workspaceId, name: refName(q.workspace) }), title];
    return [profileCrumb(h), { label: 'Overview', link: ['/', h] }, title];
  });

  constructor() {
    effect(() => void this.load(this.id()));
    inject(Events).on(
      ['questionnaire.answered', 'questionnaire.submitted', 'questionnaire.declined', 'questionnaire.cancelled', 'questionnaire.expired'],
      (e) => e.questionnaire === this.id(),
      () => this.refresh(),
    );

    // Leaving a step saves at once; moving to a step (not the first render) focuses its heading.
    let prev: number | null = null;
    effect(() => {
      const i = this.index();
      if (!this.q()) return;
      untracked(() => {
        if (prev !== null && prev !== i) {
          void this.flush();
          afterNextRender(() => this.host.querySelector<HTMLElement>('#step-heading')?.focus(), { injector: this.injector });
        }
        prev = i;
      });
    });

    const tick = setInterval(() => this.now.set(new Date()), 30_000);
    inject(DestroyRef).onDestroy(() => {
      clearInterval(tick);
      void this.flush();
    });
  }

  // ---- loading ----

  async load(id: string): Promise<void> {
    this.error.set(null);
    try {
      const q = await this.api.get<Questionnaire>(`/api/v1/questionnaires/${encodeURIComponent(id)}`);
      this.notFound.set(false);
      this.apply(q, false);
      void this.loadAttempt(q.attempt);
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) this.notFound.set(true);
      else this.error.set(e);
    }
  }

  /** The linked attempt for the breadcrumb; a failure leaves the Questionnaires trail. */
  private async loadAttempt(id: string | null): Promise<void> {
    if (!id || this.linkedAttempt()?.id === id) return;
    try {
      this.linkedAttempt.set(await this.api.get<Attempt>(`/api/v1/attempts/${encodeURIComponent(id)}`));
    } catch {
      this.linkedAttempt.set(null);
    }
  }

  /** Live refetch: keeps what is shown on failure; answers edited here and not yet saved stay. */
  async refresh(): Promise<void> {
    try {
      this.apply(await this.api.get<Questionnaire>(`/api/v1/questionnaires/${encodeURIComponent(this.id())}`), true);
    } catch {
      // the next event tries again
    }
  }

  private apply(q: Questionnaire, merge: boolean): void {
    this.q.set(q);
    this.title.set(q.title);
    const server: Record<string, Local> = { ...(q.answers ?? {}) };
    if (q.status !== 'open') {
      // Final: what the api holds is the record; nothing more can be saved.
      clearTimeout(this.timer);
      this.dirty.clear();
      this.failed.clear();
      this.answers.set(server);
      this.updateState();
      return;
    }
    if (!merge) {
      this.answers.set(server);
      return;
    }
    const local = this.answers();
    for (const [k, v] of Object.entries(local)) {
      if (this.dirty.has(k) || this.saving.has(k) || this.failed.has(k)) server[k] = v;
      // "Other" chosen with nothing typed yet: no answer either way, but keep the open field.
      else if (normalise(v) === null && normalise(server[k]) === null) server[k] = v;
    }
    this.answers.set(server);
  }

  // ---- steps ----

  go(i: number): void {
    const n = this.reviewIndex();
    const step = i >= n ? 'review' : String(Math.max(0, i) + 1);
    void this.router.navigate([], { queryParams: { step }, queryParamsHandling: 'merge' });
  }

  // ---- answers ----

  protected choiceOptions(x: Question): ChoiceOption[] {
    return (x.options ?? []).map((o) => ({ value: o.id, label: o.label }));
  }

  protected choiceValue(x: Question): ChoiceValue {
    const v = this.answers()[x.id];
    return v === undefined || typeof v === 'number' ? null : v;
  }

  protected scaleValue(x: Question): number | null {
    const v = this.answers()[x.id];
    return typeof v === 'number' ? v : null;
  }

  protected textValue(x: Question): string {
    const v = this.answers()[x.id];
    return typeof v === 'string' ? v : '';
  }

  /** Shown from 80 % of `maxLength` on. */
  protected count(x: Question): string | null {
    const max = x.maxLength ?? 2000;
    const len = this.textValue(x).length;
    return len >= max * 0.8 ? `${len} / ${max}` : null;
  }

  /** The answer as text for the review step. */
  protected display(x: Question): string | null {
    return answerText(x, this.answers()[x.id]);
  }

  edit(question: string, value: Local): void {
    if (!this.open()) return;
    this.answers.update((a) => ({ ...a, [question]: value }));
    this.dirty.add(question);
    this.failed.delete(question);
    clearTimeout(this.timer);
    this.timer = setTimeout(() => void this.flush(), SAVE_DELAY_MS);
    this.updateState();
  }

  /** Sends every edited answer now (one PUT each); an answer whose PUT is still running goes after it. */
  async flush(): Promise<void> {
    clearTimeout(this.timer);
    this.timer = undefined;
    const started: Promise<void>[] = [];
    for (const k of [...this.dirty]) {
      if (this.saving.has(k)) continue;
      this.dirty.delete(k);
      const p = this.save(k);
      this.inflight.add(p);
      void p.finally(() => this.inflight.delete(p));
      started.push(p);
    }
    this.updateState();
    await Promise.all(started);
  }

  /** Waits until nothing is pending; false when an answer could not be saved. */
  private async settle(): Promise<boolean> {
    for (let round = 0; round < 5 && (this.dirty.size > this.failed.size || this.inflight.size); round++) {
      await this.flush();
      await Promise.all([...this.inflight]);
    }
    if (this.failed.size) {
      await this.flush();
      await Promise.all([...this.inflight]);
    }
    return this.failed.size === 0 && this.dirty.size === 0;
  }

  private async save(question: string): Promise<void> {
    const value = normalise(this.answers()[question]);
    this.saving.add(question);
    this.updateState();
    try {
      await this.api.put(`/api/v1/questionnaires/${encodeURIComponent(this.id())}/answers/${encodeURIComponent(question)}`, { value });
      this.failed.delete(question);
      this.savedOnce = true;
    } catch (e) {
      if (e instanceof ApiError && e.status === 409) {
        // Closed meanwhile (cancelled, expired): the refetch shows it read-only.
        this.failed.delete(question);
        void this.refresh();
      } else {
        this.failed.add(question);
        this.dirty.add(question);
      }
    } finally {
      this.saving.delete(question);
      // Edited again while this PUT ran: send the newer value now.
      if (this.dirty.has(question) && !this.failed.has(question) && !this.timer) void this.flush();
      this.updateState();
    }
  }

  private updateState(): void {
    if (this.saving.size) this.saveState.set('saving');
    else if (this.failed.size) this.saveState.set('failed');
    else if (this.dirty.size) this.saveState.set('saving');
    else this.saveState.set(this.savedOnce ? 'saved' : 'idle');
  }

  protected retry(): void {
    void this.flush();
  }

  // ---- final transitions ----

  async submit(): Promise<void> {
    if (this.problems().size) return;
    this.error.set(null);
    this.busy.set(true);
    try {
      if (!(await this.settle())) return;
      this.apply(await this.api.post<Questionnaire>(`/api/v1/questionnaires/${encodeURIComponent(this.id())}/submit`), false);
    } catch (e) {
      this.error.set(e);
      if (e instanceof ApiError && e.status === 409) void this.refresh();
    } finally {
      this.busy.set(false);
    }
  }

  async decline(): Promise<void> {
    this.error.set(null);
    this.busy.set(true);
    try {
      await this.settle();
      this.apply(await this.api.post<Questionnaire>(`/api/v1/questionnaires/${encodeURIComponent(this.id())}/decline`), false);
      afterNextRender(() => this.host.querySelector<HTMLElement>('#step-heading')?.focus(), { injector: this.injector });
    } catch (e) {
      this.error.set(e);
      if (e instanceof ApiError && e.status === 409) void this.refresh();
    } finally {
      this.busy.set(false);
    }
  }

  async remove(): Promise<void> {
    this.error.set(null);
    this.busy.set(true);
    try {
      await this.api.delete(`/api/v1/questionnaires/${encodeURIComponent(this.id())}`);
      // profile-crumbs design.md Decision 9: back to where it was listed.
      const q = this.q();
      const h = this.session.me()?.handle;
      if (q?.attempt) await this.router.navigate(['/attempts', q.attempt]);
      else if (q?.workspaceId && h) await this.router.navigate(['/', h, 'workspaces', q.workspaceId]);
      else await this.router.navigate(h ? ['/', h] : ['/dashboard']);
    } catch (e) {
      this.error.set(e);
    } finally {
      this.busy.set(false);
    }
  }
}
