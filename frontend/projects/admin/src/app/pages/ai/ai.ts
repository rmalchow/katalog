import { NgTemplateOutlet } from '@angular/common';
import { Component, DestroyRef, computed, inject, signal, viewChild } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import {
  Action,
  ApiClient,
  ApiError,
  Badge,
  Confirm,
  ErrorAlert,
  Events,
  Field,
  Notice,
  Progress,
  Props,
  Section,
  Time,
  Toasts,
  messageFor,
  type AdminAi,
  type AdminAiPatch,
  type AdminAiSettings,
  type AiDataPolicy,
  type AiJob,
  type AiPrice,
  type AiProblem,
  type AiProtocol,
  type AiReviewMode,
  type AiStatus,
  type AiTask,
  type AiTestResult,
} from '@katalog/shared';
import { SettingsHistory } from '../../history';

// Texts for codes only this page produces (ai-provider design.md Decision 20).
const texts: Record<string, string> = {
  set_by_environment: 'These fields are set by environment and cannot be changed here.',
  secrets_key_missing: 'Set KATALOG_SECRETS_KEY on the api to store a key here.',
  ai_off: 'Choose a provider first.',
};


export const PROBLEM_TEXT: Record<AiProblem, string> = {
  api_key_missing: 'No API key: enter one here or set KATALOG_AI_API_KEY.',
  api_key_unreadable: 'Stored key unreadable, enter it again.',
  no_review_model: 'No review model is configured.',
  no_check_model: 'No kata check model is configured.',
  daily_budget_exhausted: "Today's AI budget is used up: new platform reviews are refused and kata checks wait until 00:00 UTC.",
  monthly_budget_exhausted: 'The monthly budget is used up: new platform reviews are refused and kata checks wait.',
  // An api from before ai-usage-limits.
  budget_exhausted: 'The AI budget is used up: new platform reviews are refused and kata checks wait.',
};

function textFor(e: unknown): string {
  return (e instanceof ApiError && texts[e.code]) || messageFor(e);
}

/** A price row as typed: empty strings for empty inputs. */
export interface PriceDraft {
  input: string;
  cachedInput: string;
  output: string;
  /** kata-checks Decision 12: optional, both or neither; empty means "costed at the regular price". */
  batchInput?: string;
  batchOutput?: string;
}

export type BatchMode = 'auto' | 'off';
export type UncheckedPublish = 'hold' | 'allow';

/** Everything the form edits, in the shapes of `AdminAiSettings` plus the drafts of the list editors. */
export interface AiFormValue {
  provider: AiProtocol;
  providerName: string;
  baseUrl: string;
  dataPolicy: AiDataPolicy;
  timeoutSeconds: number | null;
  maxInputTokens: number | null;
  reviewMode: AiReviewMode;
  kataChecks: boolean;
  batchKataCheck: BatchMode;
  uncheckedPublish: UncheckedPublish;
  reviewsPerUserPerDay: number | null;
  reviewsPerSubmission: number | null;
  checksPerAuthorPerDay: number | null;
  monthlyUsd: number | null;
  warnPercent: number | null;
  /** ai-usage-limits Decision 11; optional so a value built from an older api's settings stays valid. */
  dailyUsd?: number | null;
  callsPerMinute?: number | null;
  callsPerJob?: number | null;
  /** review-escalation Decision 2: the escalation model per task as typed, empty = off; optional for an older api. */
  escalationReview?: string;
  escalationKataCheck?: string;
  models: { review: string[]; kataCheck: string[] };
  prices: Record<string, PriceDraft>;
}

const num = (s: string): number => (s.trim() === '' ? 0 : Number(s));

const filled = (s: string | undefined): boolean => !!s?.trim();

/**
 * The drafts as the api's `prices`: rows with at least one value, empty regular inputs as 0. A batch price is
 * sent only when typed (an empty one stays absent; one without the other is the api's `invalid_settings`).
 */
export function pricesOf(drafts: Record<string, PriceDraft>): Record<string, AiPrice> {
  const out: Record<string, AiPrice> = {};
  for (const [model, d] of Object.entries(drafts)) {
    if (![d.input, d.cachedInput, d.output, d.batchInput, d.batchOutput].some(filled)) continue;
    const p: AiPrice = { input: num(d.input), cachedInput: num(d.cachedInput), output: num(d.output) };
    if (filled(d.batchInput)) p.batchInput = num(d.batchInput!);
    if (filled(d.batchOutput)) p.batchOutput = num(d.batchOutput!);
    out[model] = p;
  }
  return out;
}

const str = (n: number | null | undefined): string => (n === null || n === undefined ? '' : String(n));

export function draftsOf(prices: Record<string, AiPrice>): Record<string, PriceDraft> {
  const out: Record<string, PriceDraft> = {};
  for (const [model, p] of Object.entries(prices))
    out[model] = {
      input: String(p.input), cachedInput: String(p.cachedInput), output: String(p.output),
      batchInput: str(p.batchInput), batchOutput: str(p.batchOutput),
    };
  return out;
}

const canonical = (p: Record<string, AiPrice>): string =>
  JSON.stringify(Object.keys(p).sort().map((k) => [k, p[k].input, p[k].cachedInput, p[k].output, p[k].batchInput ?? null, p[k].batchOutput ?? null]));
const sameList = (a: readonly string[], b: readonly string[]) => a.length === b.length && a.every((x, i) => x === b[i]);

/**
 * Only the fields that differ from `cur` (the effective settings), never a locked path: the PATCH and
 * the Test connection body (ai-provider design.md Decisions 9, 20).
 */
export function aiPatch(cur: AdminAiSettings, v: AiFormValue, locked: ReadonlySet<string>): AdminAiPatch {
  const body: AdminAiPatch = {};
  const open = (path: string) => !locked.has(path);
  if (open('provider') && v.provider !== cur.provider) body.provider = v.provider;
  if (open('providerName') && v.providerName !== cur.providerName) body.providerName = v.providerName;
  if (open('baseUrl') && v.baseUrl !== cur.baseUrl) body.baseUrl = v.baseUrl;
  if (open('dataPolicy') && v.dataPolicy !== cur.dataPolicy) body.dataPolicy = v.dataPolicy;
  if (open('timeoutSeconds') && v.timeoutSeconds !== null && v.timeoutSeconds !== cur.timeoutSeconds) body.timeoutSeconds = v.timeoutSeconds;
  if (open('maxInputTokens') && v.maxInputTokens !== null && v.maxInputTokens !== cur.maxInputTokens) body.maxInputTokens = v.maxInputTokens;
  if (open('reviewMode') && v.reviewMode !== cur.reviewMode) body.reviewMode = v.reviewMode;
  if (open('kataChecks') && v.kataChecks !== cur.kataChecks) body.kataChecks = v.kataChecks;
  // An older api without `batch` gets nothing sent while the radio keeps its default.
  if (cur.batch && open('batch.kataCheck') && v.batchKataCheck !== cur.batch.kataCheck) body.batch = { kataCheck: v.batchKataCheck };
  if (cur.uncheckedPublish && open('uncheckedPublish') && v.uncheckedPublish !== cur.uncheckedPublish) body.uncheckedPublish = v.uncheckedPublish;

  const models: AdminAiPatch['models'] = {};
  if (open('models.review') && !sameList(v.models.review, cur.models.review)) models.review = [...v.models.review];
  if (open('models.kataCheck') && !sameList(v.models.kataCheck, cur.models.kataCheck)) models.kataCheck = [...v.models.kataCheck];
  if (Object.keys(models).length) body.models = models;

  // review-escalation Decision 2: merged per key; "" switches a task's escalation off. Nothing to an older api.
  const escalation: AdminAiPatch['escalation'] = {};
  const esc = cur.escalation;
  const review = v.escalationReview?.trim();
  const kataCheck = v.escalationKataCheck?.trim();
  if (esc && open('escalation.review') && review !== undefined && review !== esc.review) escalation.review = review;
  if (esc && open('escalation.kataCheck') && kataCheck !== undefined && kataCheck !== esc.kataCheck) escalation.kataCheck = kataCheck;
  if (Object.keys(escalation).length) body.escalation = escalation;

  const prices = pricesOf(v.prices);
  if (open('prices') && canonical(prices) !== canonical(cur.prices)) body.prices = prices;

  const limits: AdminAiPatch['limits'] = {};
  const l = cur.limits;
  if (open('limits.reviewsPerUserPerDay') && v.reviewsPerUserPerDay !== null && v.reviewsPerUserPerDay !== l.reviewsPerUserPerDay)
    limits.reviewsPerUserPerDay = v.reviewsPerUserPerDay;
  if (open('limits.reviewsPerSubmission') && v.reviewsPerSubmission !== null && v.reviewsPerSubmission !== l.reviewsPerSubmission)
    limits.reviewsPerSubmission = v.reviewsPerSubmission;
  if (open('limits.checksPerAuthorPerDay') && v.checksPerAuthorPerDay !== null && v.checksPerAuthorPerDay !== l.checksPerAuthorPerDay)
    limits.checksPerAuthorPerDay = v.checksPerAuthorPerDay;
  // ai-usage-limits: an older api without the fields gets nothing sent.
  if (l.callsPerMinute !== undefined && open('limits.callsPerMinute') && v.callsPerMinute != null && v.callsPerMinute !== l.callsPerMinute)
    limits.callsPerMinute = v.callsPerMinute;
  if (l.callsPerJob !== undefined && open('limits.callsPerJob') && v.callsPerJob != null && v.callsPerJob !== l.callsPerJob)
    limits.callsPerJob = v.callsPerJob;
  if (Object.keys(limits).length) body.limits = limits;

  const budget: AdminAiPatch['budget'] = {};
  if (open('budget.monthlyUsd') && v.monthlyUsd !== cur.budget.monthlyUsd) budget.monthlyUsd = v.monthlyUsd;
  // An empty daily cap is null: it removes the cap, as monthlyUsd does.
  if (cur.budget.dailyUsd !== undefined && open('budget.dailyUsd') && v.dailyUsd !== undefined && v.dailyUsd !== cur.budget.dailyUsd)
    budget.dailyUsd = v.dailyUsd;
  if (open('budget.warnPercent') && v.warnPercent !== null && v.warnPercent !== cur.budget.warnPercent) budget.warnPercent = v.warnPercent;
  if (Object.keys(budget).length) body.budget = budget;
  return body;
}

const usd = (n: number) => `$${n.toFixed(2)}`;

/** review-escalation Decision 9: the hint under both escalation fields (kata checks add a sentence). */
const ESCALATION_HINT =
  'When an answer says its confidence is low, the review is made once more by this model and its answer is stored instead. Counts against the budget and the call limit; skipped when either is reached.';

/** Scalar controls and the JSON path each one edits (for locks and error marks). */
const PATHS = {
  provider: 'provider',
  providerName: 'providerName',
  baseUrl: 'baseUrl',
  dataPolicy: 'dataPolicy',
  timeoutSeconds: 'timeoutSeconds',
  maxInputTokens: 'maxInputTokens',
  reviewMode: 'reviewMode',
  kataChecks: 'kataChecks',
  batchKataCheck: 'batch.kataCheck',
  uncheckedPublish: 'uncheckedPublish',
  reviewsPerUserPerDay: 'limits.reviewsPerUserPerDay',
  reviewsPerSubmission: 'limits.reviewsPerSubmission',
  checksPerAuthorPerDay: 'limits.checksPerAuthorPerDay',
  monthlyUsd: 'budget.monthlyUsd',
  warnPercent: 'budget.warnPercent',
  dailyUsd: 'budget.dailyUsd',
  callsPerMinute: 'limits.callsPerMinute',
  callsPerJob: 'limits.callsPerJob',
  escalationReview: 'escalation.review',
  escalationKataCheck: 'escalation.kataCheck',
} as const;
type Control = keyof typeof PATHS;

/**
 * `/ai/settings`: the AI area's Settings tab (kata-checks design.md Decision 20): the instance's language-model
 * settings, key, status and, at the bottom, the history (ai-provider design.md Decision 20).
 */
@Component({
  selector: 'kt-ai-settings',
  imports: [NgTemplateOutlet, ReactiveFormsModule, Section, Field, Action, Notice, Badge, Confirm, ErrorAlert, Progress, Props, Time, SettingsHistory],
  templateUrl: './ai.html',
  styleUrl: './ai.css',
})
export class AiPage {
  private readonly api = inject(ApiClient);
  private readonly toasts = inject(Toasts);
  protected readonly problemText = PROBLEM_TEXT;
  protected readonly priceParts: { key: keyof PriceDraft; label: string }[] = [
    { key: 'input', label: 'Input' },
    { key: 'cachedInput', label: 'Cached input' },
    { key: 'output', label: 'Output' },
    { key: 'batchInput', label: 'Batch input' },
    { key: 'batchOutput', label: 'Batch output' },
  ];
  protected readonly tasks: {
    task: AiTask;
    label: string;
    escalation: 'escalationReview' | 'escalationKataCheck';
    escalationLabel: string;
    escalationHint: string;
  }[] = [
    {
      task: 'review',
      label: 'Platform reviews',
      escalation: 'escalationReview',
      escalationLabel: 'Escalate low-confidence reviews to',
      escalationHint: ESCALATION_HINT,
    },
    {
      task: 'kataCheck',
      label: 'Kata checks',
      escalation: 'escalationKataCheck',
      escalationLabel: 'Escalate low-confidence kata checks to',
      escalationHint: ESCALATION_HINT + ' Publish checks and dry runs only; re-checks are never escalated.',
    },
  ];

  protected readonly current = signal<AdminAi | null>(null);
  protected readonly status = signal<AiStatus | null>(null);
  protected readonly loadError = signal<unknown>(null);
  protected readonly error = signal<string | null>(null);
  /** JSON paths named by the last `invalid_settings` / `set_by_environment` answer. */
  protected readonly invalid = signal<ReadonlySet<string>>(new Set());
  protected readonly busy = signal(false);
  protected readonly removing = signal(false);
  /** The password field is open below a stored key (Replace, or an unreadable key). */
  protected readonly replacing = signal(false);
  protected readonly testing = signal(false);
  protected readonly testResults = signal<AiTestResult[] | null>(null);
  protected readonly testError = signal<string | null>(null);
  protected readonly jobs = signal<AiJob[] | null>(null);
  protected readonly jobsError = signal<unknown>(null);

  protected readonly models = signal<{ review: string[]; kataCheck: string[] }>({ review: [], kataCheck: [] });
  protected readonly prices = signal<Record<string, PriceDraft>>({});
  protected readonly newModel = { review: new FormControl('', { nonNullable: true }), kataCheck: new FormControl('', { nonNullable: true }) };

  protected readonly form = new FormGroup({
    provider: new FormControl<AiProtocol>('off', { nonNullable: true }),
    providerName: new FormControl('', { nonNullable: true }),
    baseUrl: new FormControl('', { nonNullable: true }),
    dataPolicy: new FormControl<AiDataPolicy>('none', { nonNullable: true }),
    timeoutSeconds: new FormControl<number | null>(null),
    maxInputTokens: new FormControl<number | null>(null),
    reviewMode: new FormControl<AiReviewMode>('on_request', { nonNullable: true }),
    kataChecks: new FormControl(true, { nonNullable: true }),
    batchKataCheck: new FormControl<BatchMode>('auto', { nonNullable: true }),
    uncheckedPublish: new FormControl<UncheckedPublish>('hold', { nonNullable: true }),
    reviewsPerUserPerDay: new FormControl<number | null>(null),
    reviewsPerSubmission: new FormControl<number | null>(null),
    checksPerAuthorPerDay: new FormControl<number | null>(null),
    monthlyUsd: new FormControl<number | null>(null),
    warnPercent: new FormControl<number | null>(null),
    dailyUsd: new FormControl<number | null>(null),
    callsPerMinute: new FormControl<number | null>(null),
    callsPerJob: new FormControl<number | null>(null),
    escalationReview: new FormControl('', { nonNullable: true }),
    escalationKataCheck: new FormControl('', { nonNullable: true }),
  });
  /** The escalation models as typed, for their price rows. */
  private readonly escalationModels = signal<{ review: string; kataCheck: string }>({ review: '', kataCheck: '' });
  /**
   * Escalation models that are in neither model list: they get their own price rows (review-escalation Decision 9),
   * otherwise their calls would be costed `unknown`.
   */
  protected readonly escalationOnly = computed(() => {
    const m = this.models();
    const listed = new Set([...m.review, ...m.kataCheck]);
    const e = this.escalationModels();
    return [...new Set([e.review.trim(), e.kataCheck.trim()])].filter((id) => id && !listed.has(id));
  });
  /** Write-only: never filled from the api, cleared after every save. */
  protected readonly apiKey = new FormControl('', { nonNullable: true });
  private readonly provider = signal<AiProtocol>('off');

  private readonly locked = computed(() => new Set(this.current()?.locked ?? []));
  protected readonly keyLocked = computed(() => this.locked().has('apiKey') || this.current()?.apiKey.source === 'environment');
  protected readonly baseUrlRequired = computed(() => this.provider() === 'openai');
  protected readonly baseUrlPlaceholder = computed(() => (this.provider() === 'anthropic' ? 'https://api.anthropic.com' : 'https://openrouter.ai/api/v1'));
  protected readonly spendText = computed(() => {
    const s = this.status()?.spend;
    if (!s) return '';
    return s.capUsd === null ? `${usd(s.usd)} this month, no cap` : `${usd(s.usd)} of ${usd(s.capUsd)} (${(s.percent ?? 0).toFixed(1)} %)`;
  });
  /** ai-usage-limits Decision 9: today's (UTC) spend against the daily cap. */
  protected readonly daySpendText = computed(() => {
    const s = this.status()?.daySpend;
    if (!s) return '';
    return s.capUsd === null ? `${usd(s.usd)} today, no daily cap` : `${usd(s.usd)} of ${usd(s.capUsd)} (${(s.percent ?? 0).toFixed(1)} %)`;
  });
  protected readonly jobProps = computed(() => {
    const j = this.status()?.jobs24h;
    return j
      ? [
          { label: 'Queued', value: j.queued },
          { label: 'Running', value: j.running },
          { label: 'Done', value: j.done },
          { label: 'Failed', value: j.failed },
        ]
      : [];
  });

  private readonly history = viewChild(SettingsHistory);
  private liveTimer?: ReturnType<typeof setTimeout>;

  constructor() {
    this.form.controls.provider.valueChanges.subscribe((p) => this.provider.set(p));
    const c = this.form.controls;
    const syncEscalation = () => this.escalationModels.set({ review: c.escalationReview.value, kataCheck: c.escalationKataCheck.value });
    c.escalationReview.valueChanges.subscribe(syncEscalation);
    c.escalationKataCheck.valueChanges.subscribe(syncEscalation);
    this.api.get<AdminAi>('/api/v1/admin/ai').then(
      (a) => this.fill(a),
      (e: unknown) => this.loadError.set(e),
    );
    void this.loadJobs();
    // Status, jobs and history follow the queue live, debounced 1 s (Decision 20).
    inject(Events).on(['ai.job.updated'], () => true, () => {
      clearTimeout(this.liveTimer);
      this.liveTimer = setTimeout(() => void this.refreshLive(), 1000);
    });
    inject(DestroyRef).onDestroy(() => clearTimeout(this.liveTimer));
  }

  protected lockHint(path: string): string | null {
    return this.locked().has(path) ? 'Set by environment' : null;
  }

  protected isLocked(path: string): boolean {
    return this.locked().has(path);
  }

  protected fieldError(path: string): string | null {
    return this.invalid().has(path) ? (this.error() ?? this.testError() ?? 'Invalid value.') : null;
  }

  private fill(a: AdminAi): void {
    const s = a.settings;
    this.current.set(a);
    this.status.set(a.status);
    this.provider.set(s.provider);
    this.form.reset({
      provider: s.provider,
      providerName: s.providerName,
      baseUrl: s.baseUrl,
      dataPolicy: s.dataPolicy,
      timeoutSeconds: s.timeoutSeconds,
      maxInputTokens: s.maxInputTokens,
      reviewMode: s.reviewMode,
      kataChecks: s.kataChecks,
      batchKataCheck: s.batch?.kataCheck ?? 'auto',
      uncheckedPublish: s.uncheckedPublish ?? 'hold',
      reviewsPerUserPerDay: s.limits.reviewsPerUserPerDay,
      reviewsPerSubmission: s.limits.reviewsPerSubmission,
      checksPerAuthorPerDay: s.limits.checksPerAuthorPerDay,
      monthlyUsd: s.budget.monthlyUsd,
      warnPercent: s.budget.warnPercent,
      dailyUsd: s.budget.dailyUsd ?? null,
      callsPerMinute: s.limits.callsPerMinute ?? null,
      callsPerJob: s.limits.callsPerJob ?? null,
      escalationReview: s.escalation?.review ?? '',
      escalationKataCheck: s.escalation?.kataCheck ?? '',
    });
    this.escalationModels.set({ review: s.escalation?.review ?? '', kataCheck: s.escalation?.kataCheck ?? '' });
    const locked = new Set(a.locked);
    for (const [control, path] of Object.entries(PATHS) as [Control, string][]) {
      const c = this.form.controls[control];
      if (locked.has(path)) c.disable({ emitEvent: false });
      else c.enable({ emitEvent: false });
    }
    this.models.set({ review: [...s.models.review], kataCheck: [...s.models.kataCheck] });
    this.prices.set(draftsOf(s.prices));
    this.apiKey.reset('');
    this.replacing.set(a.apiKey.set && a.apiKey.source === 'stored' && !a.apiKey.readable);
    if (!a.secretsKey) this.apiKey.disable({ emitEvent: false });
    else this.apiKey.enable({ emitEvent: false });
  }

  private value(): AiFormValue {
    return { ...this.form.getRawValue(), models: this.models(), prices: this.prices() };
  }

  /** The changed fields plus a typed key: what Save and Test connection send. */
  private body(): AdminAiPatch | null {
    const a = this.current();
    if (!a) return null;
    const body = aiPatch(a.settings, this.value(), new Set(a.locked));
    const key = this.apiKey.value.trim();
    if (key && !this.keyLocked()) body.apiKey = key;
    return body;
  }

  private fail(e: unknown, target: 'error' | 'testError'): void {
    this.invalid.set(new Set(e instanceof ApiError ? e.fields : []));
    this[target].set(textFor(e));
  }

  protected async save(): Promise<void> {
    const body = this.body();
    this.error.set(null);
    this.invalid.set(new Set());
    if (!body || !Object.keys(body).length) return;
    this.busy.set(true);
    try {
      this.fill(await this.api.patch<AdminAi>('/api/v1/admin/ai', body));
      this.toasts.success('AI settings saved');
      void this.loadJobs();
      void this.history()?.load();
    } catch (e) {
      this.fail(e, 'error');
    } finally {
      this.busy.set(false);
    }
  }

  protected async removeKey(): Promise<void> {
    this.removing.set(true);
    this.error.set(null);
    try {
      this.fill(await this.api.delete<AdminAi>('/api/v1/admin/ai/key'));
      this.toasts.success('API key removed');
      void this.history()?.load();
    } catch (e) {
      this.fail(e, 'error');
    } finally {
      this.removing.set(false);
    }
  }

  protected async test(): Promise<void> {
    const body = this.body();
    if (!body) return;
    this.testing.set(true);
    this.testError.set(null);
    this.testResults.set(null);
    this.invalid.set(new Set());
    try {
      this.testResults.set((await this.api.post<{ results: AiTestResult[] }>('/api/v1/admin/ai/test', body)).results);
      void this.refreshLive();
    } catch (e) {
      this.fail(e, 'testError');
    } finally {
      this.testing.set(false);
    }
  }

  // --- model lists ---

  protected addModel(task: AiTask): void {
    const c = this.newModel[task];
    const id = c.value.trim();
    if (!id || this.models()[task].includes(id)) return;
    this.models.update((m) => ({ ...m, [task]: [...m[task], id] }));
    c.reset('');
  }

  protected removeModel(task: AiTask, id: string): void {
    this.models.update((m) => ({ ...m, [task]: m[task].filter((x) => x !== id) }));
    const other: AiTask = task === 'review' ? 'kataCheck' : 'review';
    // An escalation model keeps its prices (its row moves to the escalation models).
    if (!this.models()[other].includes(id) && !this.escalationOnly().includes(id))
      this.prices.update((p) => {
        const { [id]: _, ...rest } = p;
        return rest;
      });
  }

  protected move(task: AiTask, i: number, by: -1 | 1): void {
    this.models.update((m) => {
      const list = [...m[task]];
      const j = i + by;
      if (j < 0 || j >= list.length) return m;
      [list[i], list[j]] = [list[j], list[i]];
      return { ...m, [task]: list };
    });
  }

  protected price(id: string, part: keyof PriceDraft): string {
    return this.prices()[id]?.[part] ?? '';
  }

  /** A kata check model without both batch prices: batched jobs are costed at the regular price (Decision 12). */
  protected noBatchPrice(id: string): boolean {
    const d = this.prices()[id];
    return !filled(d?.batchInput) || !filled(d?.batchOutput);
  }

  protected setPrice(id: string, part: keyof PriceDraft, value: string): void {
    this.prices.update((p) => ({ ...p, [id]: { ...(p[id] ?? { input: '', cachedInput: '', output: '' }), [part]: value } }));
  }

  // --- live parts ---

  private async loadJobs(): Promise<void> {
    try {
      this.jobs.set((await this.api.get<{ jobs: AiJob[] }>('/api/v1/admin/ai/jobs', { limit: 20 })).jobs);
      this.jobsError.set(null);
    } catch (e) {
      this.jobsError.set(e);
    }
  }

  private async refreshLive(): Promise<void> {
    void this.loadJobs();
    void this.history()?.load();
    try {
      const a = await this.api.get<AdminAi>('/api/v1/admin/ai');
      // Only the status: the form keeps what the admin is typing.
      this.status.set(a.status);
    } catch {
      // the next event or save tries again
    }
  }

  protected cost(j: AiJob): string {
    return j.costSource === 'unknown' ? 'unknown' : `$${j.costUsd.toFixed(4)}`;
  }

  protected stateTone(state: AiJob['state']): 'ok' | 'bad' | 'info' | 'neutral' {
    return state === 'done' ? 'ok' : state === 'failed' ? 'bad' : state === 'running' ? 'info' : 'neutral';
  }
}
