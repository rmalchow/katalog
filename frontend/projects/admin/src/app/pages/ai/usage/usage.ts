import { Component, DestroyRef, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import {
  ApiClient,
  Badge,
  Events,
  FilterBar,
  List,
  Notice,
  PagedList,
  Pager,
  Progress,
  Row,
  Section,
  StackedBars,
  Stat,
  State,
  type AdminAi,
  type AdminAiCallList,
  type AdminAiUsage,
  type AiBudgetCap,
  type AiCall,
  type AiCallOutcome,
  type AiUsageRange,
  type AiUsageTask,
  type AiUsageTotals,
  type BadgeTone,
  type BarGroup,
  type BarSeries,
  type QueryParams,
} from '@katalog/shared';

/** The six tasks in the api's fixed order (ai-usage-limits design.md Decision 3). */
export const TASKS: readonly AiUsageTask[] = ['review', 'kata_check', 'dry_run', 'test', 'repair', 'escalation'];

export const TASK_LABEL: Record<AiUsageTask, string> = {
  review: 'Reviews',
  kata_check: 'Kata checks',
  dry_run: 'Dry runs',
  test: 'Test connection',
  repair: 'Repairs',
  escalation: 'Escalations',
};

/** Decision 12: the kit's five validated chart colours in task order, escalation muted (never cycled). */
export const TASK_COLOR: Record<AiUsageTask, string> = {
  review: 'var(--chart-1)',
  kata_check: 'var(--chart-2)',
  dry_run: 'var(--chart-3)',
  test: 'var(--chart-4)',
  repair: 'var(--chart-5)',
  escalation: 'var(--color-text-muted)',
};

export const OUTCOMES: readonly AiCallOutcome[] = ['ok', 'invalid', 'error', 'refused'];
export const OUTCOME_LABEL: Record<AiCallOutcome, string> = { ok: 'OK', invalid: 'Invalid', error: 'Error', refused: 'Refused' };
const OUTCOME_TONE: Record<AiCallOutcome, BadgeTone> = { ok: 'ok', invalid: 'warn', error: 'bad', refused: 'bad' };

export const RANGES: readonly { value: AiUsageRange; label: string }[] = [
  { value: 'today', label: 'Today' },
  { value: '7d', label: 'Last 7 days' },
  { value: '30d', label: 'Last 30 days' },
  { value: 'month', label: 'This month' },
];
export const DEFAULT_RANGE: AiUsageRange = '30d';
export const CALLS_PER_PAGE = 20;

export interface UsageFilters {
  range?: string;
  task?: string;
  model?: string;
  outcome?: string;
}

/** The URL's `range`, else Last 30 days. */
export function parseRange(raw: string | undefined): AiUsageRange {
  return RANGES.some((r) => r.value === raw) ? (raw as AiUsageRange) : DEFAULT_RANGE;
}

/** The query both endpoints share: `range` always, the other filters only when chosen (Decision 9). */
export function usageQuery(f: UsageFilters): QueryParams {
  const q: QueryParams = { range: parseRange(f.range) };
  if (f.task && (TASKS as readonly string[]).includes(f.task)) q['task'] = f.task;
  if (f.model) q['model'] = f.model;
  if (f.outcome && (OUTCOMES as readonly string[]).includes(f.outcome)) q['outcome'] = f.outcome;
  return q;
}

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
const MONTHS_LONG = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];
const pad = (n: number) => String(n).padStart(2, '0');

/** A bucket's label in UTC: "14:00" per hour, "28 Nov" per day. */
export function bucketLabel(start: string, bucket: 'hour' | 'day'): string {
  const d = new Date(start);
  return bucket === 'hour' ? `${pad(d.getUTCHours())}:00` : `${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]}`;
}

/** "28 Nov 14:02:11 UTC". */
export function utcTime(iso: string): string {
  const d = new Date(iso);
  return `${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]} ${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}:${pad(d.getUTCSeconds())} UTC`;
}

/** The chart's bars: one per bucket, values per task of `metric`. */
export function chartGroups(u: AdminAiUsage, metric: 'costUsd' | 'tokens'): BarGroup[] {
  return u.series.map((b) => ({
    label: bucketLabel(b.start, u.bucket),
    values: Object.fromEntries(Object.entries(b.byTask).map(([task, v]) => [task, v?.[metric] ?? 0])),
  }));
}

export const usd = (n: number) => `$${n.toFixed(2)}`;
/** Per-call and per-row amounts: cents need four decimals ($0.0291). */
export const usdFine = (n: number) => (n !== 0 && Math.abs(n) < 1 ? `$${n.toFixed(4)}` : usd(n));
/** Chart ticks and tooltips: as many decimals as the scale needs. */
export const usdTick = (n: number) => (n === 0 ? '$0' : n >= 1 ? `$${n.toFixed(n % 1 ? 2 : 0)}` : `$${Number(n.toPrecision(2))}`);

/** "741 k", "1.2 M", "980". */
export function tokensShort(n: number): string {
  if (n >= 1e6) return `${Number((n / 1e6).toFixed(1))} M`;
  if (n >= 1e3) return `${Math.round(n / 1e3)} k`;
  return String(n);
}
const tokensTick = (n: number) => tokensShort(n).replace(' ', '');

export const totalTokens = (t: Pick<AiUsageTotals, 'inputTokens' | 'cachedInputTokens' | 'outputTokens'>) =>
  t.inputTokens + t.cachedInputTokens + t.outputTokens;

export interface CapView {
  heading: string;
  /** "$7.40 of $9.00 (82.2 %)"; "$1.40 today" without a cap. */
  text: string;
  set: boolean;
  tone: 'primary' | 'warn' | 'bad';
  state: AiBudgetCap['state'];
  /** Exhausted: when calls start again. */
  note: string | null;
}

/** One cap's meter (Decision 12): tone warn at `warning`, bad at `exhausted`, unset caps say so. */
export function capView(cap: AiBudgetCap, which: 'daily' | 'monthly'): CapView {
  const heading = which === 'daily' ? 'Daily cap' : 'Monthly cap';
  const period = which === 'daily' ? 'today' : 'this month';
  if (cap.capUsd === null) return { heading, text: `${usd(cap.usd)} ${period}`, set: false, tone: 'primary', state: 'ok', note: null };
  const pct = cap.percent !== null ? ` (${cap.percent.toFixed(1)} %)` : '';
  const reset = new Date(cap.resetsAt);
  const note =
    cap.state !== 'exhausted'
      ? null
      : which === 'daily'
        ? 'Exhausted: new calls start again at 00:00 UTC.'
        : `Exhausted: new calls start again on ${reset.getUTCDate()} ${MONTHS_LONG[reset.getUTCMonth()]}.`;
  return {
    heading,
    text: `${usd(cap.usd)} of ${usd(cap.capUsd)}${pct}`,
    set: true,
    tone: cap.state === 'exhausted' ? 'bad' : cap.state === 'warning' ? 'warn' : 'primary',
    state: cap.state,
    note,
  };
}

/** The models the filter offers: configured ones, those seen in breakdowns, and the chosen one. */
export function modelChoices(configured: readonly string[], seen: readonly string[], chosen: string | undefined): string[] {
  const all = new Set([...configured, ...seen]);
  if (chosen) all.add(chosen);
  return [...all].sort();
}

/** "12.5 %", "0 %": a share of 0 to 1 as a percentage with at most one decimal. */
export function percentText(rate: number): string {
  const p = Math.round(rate * 1000) / 10;
  return `${p % 1 ? p.toFixed(1) : p.toFixed(0)} %`;
}

/** The provider's finish reasons of an answer cut off at the output limit (OpenAI-compatible, Anthropic). */
export const CUT_OFF_REASONS: readonly string[] = ['length', 'max_tokens'];

/** Reload on activity at most this often (Decision 12). */
export const REFRESH_MS = 5000;

/**
 * `/ai/usage`: the AI area's Usage tab (ai-usage-limits design.md Decision 12): totals, caps, filters in the URL,
 * cost and token charts stacked by task, the model × task breakdown and the calls with the numbered pager.
 */
@Component({
  selector: 'kt-ai-usage',
  host: { class: 'kit-stack' },
  imports: [RouterLink, Badge, FilterBar, List, Notice, Pager, Progress, Row, Section, StackedBars, Stat, State],
  templateUrl: './usage.html',
  styleUrl: './usage.css',
})
export class AiUsage {
  private readonly api = inject(ApiClient);
  private readonly router = inject(Router);

  readonly range = input<string>();
  readonly task = input<string>();
  readonly model = input<string>();
  readonly outcome = input<string>();
  readonly page = input<string>();
  readonly size = input<string>();

  protected readonly ranges = RANGES;
  protected readonly tasks = TASKS;
  protected readonly taskLabel = TASK_LABEL;
  protected readonly outcomes = OUTCOMES;
  protected readonly outcomeLabel = OUTCOME_LABEL;
  protected readonly outcomeTone = OUTCOME_TONE;
  protected readonly usd = usd;
  protected readonly usdFine = usdFine;
  protected readonly usdTick = usdTick;
  protected readonly tokensTick = tokensTick;
  protected readonly tokensShort = tokensShort;
  protected readonly totalTokens = totalTokens;
  protected readonly utcTime = utcTime;

  protected readonly data = signal<AdminAiUsage | null>(null);
  protected readonly error = signal<unknown>(null);
  private readonly configuredModels = signal<string[]>([]);
  private readonly seenModels = signal<string[]>([]);

  protected readonly currentRange = computed(() => parseRange(this.range()));
  protected readonly query = computed(() => usageQuery({ range: this.range(), task: this.task(), model: this.model(), outcome: this.outcome() }));
  protected readonly filtered = computed(() => !!(this.task() || this.model() || this.outcome()) || this.currentRange() !== DEFAULT_RANGE);
  protected readonly models = computed(() => modelChoices(this.configuredModels(), this.seenModels(), this.model()));

  protected readonly periods = computed(() => {
    const t = this.data()?.totals;
    if (!t) return [];
    return [
      { label: 'Today', t: t.today },
      { label: 'Last 7 days', t: t.last7Days },
      { label: 'This month', t: t.month },
    ].map(({ label, t: x }) => ({
      label,
      cost: usd(x.costUsd),
      secondary: `${x.calls} ${x.calls === 1 ? 'call' : 'calls'}, ${x.failedCalls} failed · ${tokensShort(totalTokens(x))} tokens`,
      testid: label === 'Today' ? 'total-today' : label === 'This month' ? 'total-month' : 'total-7d',
    }));
  });
  protected readonly unknownCostCalls = computed(() => this.data()?.totals.month.unknownCostCalls ?? 0);

  protected readonly caps = computed(() => {
    const b = this.data()?.budget;
    return b ? [capView(b.daily, 'daily'), capView(b.monthly, 'monthly')] : [];
  });
  protected readonly noCap = computed(() => this.caps().length > 0 && this.caps().every((c) => !c.set));

  /** Series in the fixed task order with the task colours (Decision 12). */
  protected readonly series = computed<BarSeries[]>(() =>
    (this.data()?.tasks ?? TASKS).map((t) => ({ key: t, label: TASK_LABEL[t] ?? t, color: TASK_COLOR[t] ?? 'var(--color-text-muted)' })),
  );
  protected readonly costGroups = computed(() => (this.data() ? chartGroups(this.data()!, 'costUsd') : []));
  protected readonly tokenGroups = computed(() => (this.data() ? chartGroups(this.data()!, 'tokens') : []));
  protected readonly rangeLabel = computed(() => RANGES.find((r) => r.value === this.currentRange())!.label);

  /** One tile per task with answers (ai-answer-tolerance design.md Decision 6). */
  protected readonly invalidRates = computed(() =>
    (this.data()?.invalidRates ?? []).map((r) => ({
      task: r.task,
      label: TASK_LABEL[r.task] ?? r.task,
      value: r.rate === null ? '—' : percentText(r.rate),
      secondary: `${r.invalid} of ${r.answers} ${r.answers === 1 ? 'answer' : 'answers'} invalid`,
    })),
  );

  protected readonly breakdownTotal = computed(() => {
    const rows = this.data()?.breakdown ?? [];
    const sum = (k: 'calls' | 'failedCalls' | 'inputTokens' | 'cachedInputTokens' | 'outputTokens' | 'reasoningTokens' | 'costUsd') =>
      rows.reduce((s, r) => s + r[k], 0);
    return {
      calls: sum('calls'),
      failedCalls: sum('failedCalls'),
      inputTokens: sum('inputTokens'),
      cachedInputTokens: sum('cachedInputTokens'),
      outputTokens: sum('outputTokens'),
      reasoningTokens: sum('reasoningTokens'),
      costUsd: sum('costUsd'),
    };
  });

  protected readonly list = new PagedList<AiCall>({
    id: 'admin.ai.calls',
    page: this.page,
    // Decision 12: 20 calls per page unless the address names another size.
    size: () => this.size() ?? String(CALLS_PER_PAGE),
    watch: () => this.query(),
    fetch: async (offset, limit) => {
      const r = await this.api.get<AdminAiCallList>('/api/v1/admin/ai/calls', { ...untracked(() => this.query()), offset, limit });
      return { rows: r.calls, total: r.total };
    },
    url: () => ({ commands: ['/ai/usage'], queryParams: this.urlFilters() }),
  });
  protected readonly calls = this.list.rows;

  private seq = 0;
  private refreshTimer: ReturnType<typeof setTimeout> | undefined;
  private lastRefresh = 0;

  constructor() {
    effect(() => {
      const q = this.query();
      untracked(() => void this.load(q));
    });
    this.api.get<AdminAi>('/api/v1/admin/ai').then(
      (a) => this.configuredModels.set([...a.settings.models.review, ...a.settings.models.kataCheck]),
      () => undefined, // the filter still offers the models seen in the breakdown
    );
    inject(Events).on(['ai.job.updated'], () => true, () => this.scheduleRefresh());
    inject(DestroyRef).onDestroy(() => clearTimeout(this.refreshTimer));
  }

  /** Throttled: at most one reload of usage and the calls page every 5 s; the filter and page stay. */
  private scheduleRefresh(): void {
    if (this.refreshTimer !== undefined) return;
    const wait = Math.max(0, this.lastRefresh + REFRESH_MS - Date.now());
    this.refreshTimer = setTimeout(() => {
      this.refreshTimer = undefined;
      this.lastRefresh = Date.now();
      void this.load(this.query(), true);
      void this.list.refresh();
    }, wait);
  }

  protected async load(q: QueryParams = this.query(), quiet = false): Promise<void> {
    const seq = ++this.seq;
    try {
      const u = await this.api.get<AdminAiUsage>('/api/v1/admin/ai/usage', q);
      if (seq !== this.seq) return;
      this.data.set(u);
      this.error.set(null);
      const seen = new Set(this.seenModels());
      u.breakdown.forEach((r) => seen.add(r.model));
      if (seen.size !== this.seenModels().length) this.seenModels.set([...seen]);
    } catch (e) {
      if (seq !== this.seq || quiet) return;
      this.error.set(e);
    }
  }

  /** The filters as they stand in the address: the default range is left out. */
  private urlFilters(): Record<string, string> {
    const q = this.query();
    const p: Record<string, string> = {};
    for (const k of ['range', 'task', 'model', 'outcome'] as const) if (q[k] !== undefined) p[k] = String(q[k]);
    if (p['range'] === DEFAULT_RANGE) delete p['range'];
    return p;
  }

  /** A filter change shows the first page; the page size stays. */
  protected navigate(params: Record<string, string>): void {
    void this.router.navigate([], {
      queryParams: { ...Object.fromEntries(Object.entries(params).map(([k, v]) => [k, v || null])), page: null },
      queryParamsHandling: 'merge',
    });
  }

  protected setRange(v: string): void {
    this.navigate({ range: v === DEFAULT_RANGE ? '' : v });
  }

  protected clear(): void {
    this.navigate({ range: '', task: '', model: '', outcome: '' });
  }

  protected callTokens(c: AiCall): string {
    return `${c.inputTokens} / ${c.cachedInputTokens} / ${c.outputTokens} / ${c.reasoningTokens}`;
  }

  /** The provider says the answer stopped at the output limit. */
  protected cutOff(c: AiCall): boolean {
    return c.finishReason !== null && c.finishReason !== undefined && CUT_OFF_REASONS.includes(c.finishReason);
  }

  protected latency(ms: number | null): string {
    if (ms === null) return '—';
    return ms >= 1000 ? `${(ms / 1000).toFixed(1)} s` : `${ms} ms`;
  }
}
