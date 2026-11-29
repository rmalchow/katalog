import { ChangeDetectionStrategy, Component, computed, inject, signal, type WritableSignal } from '@angular/core';
import { RouterLink } from '@angular/router';
import {
  Action,
  ApiClient,
  ApiError,
  CopyCommand,
  Events,
  Heatmap,
  InstanceInfo,
  List,
  Page,
  Section,
  Session,
  StackedBars,
  Stat,
  State,
  TagCloud,
  techFor,
  type Activity,
  type Attempt,
  type AttemptPage,
  type BarGroup,
  type ListState,
  type Tag,
  type TagCategory,
} from '@katalog/shared';
import { AttemptRow } from '../../lists/attempt-row';

/** One independently loaded section: data undefined while loading or failed. */
interface Load<T> {
  data: T | undefined;
  error: unknown;
}

/** Kinds in stacking order; colours default to --chart-1 … --chart-5 by this position. */
export const KINDS = (['started', 'submitted', 'passed', 'published', 'reviewed'] as const).map((key) => ({ key, label: key }));
const DAY = 86_400_000;
const WEEKS = 12;
const toMs = (date: string) => Date.parse(`${date}T00:00:00Z`);
const weekLabel = (ms: number) => new Date(ms).toLocaleDateString('en-GB', { day: 'numeric', month: 'short', timeZone: 'UTC' });

/** The last 12 Monday-start weeks ending with the week of `to`, each summing its days per kind. */
export function lastWeeks(a: Pick<Activity, 'to' | 'days'>): BarGroup[] {
  const to = toMs(a.to);
  const first = to - ((new Date(to).getUTCDay() + 6) % 7) * DAY - (WEEKS - 1) * 7 * DAY;
  const weeks = Array.from({ length: WEEKS }, (_, i) => ({
    label: weekLabel(first + i * 7 * DAY),
    values: Object.fromEntries(KINDS.map((k) => [k.key, 0])) as Record<string, number>,
  }));
  for (const d of a.days) {
    const w = weeks[Math.floor((toMs(d.date) - first) / (7 * DAY))];
    if (w) for (const k of KINDS) w.values[k.key] += d[k.key] || 0;
  }
  return weeks;
}

/** Coverage categories in legend and colour order (--chart-1…3): coverage-cloud design.md Decision 3. */
export const COVER_CATEGORIES: readonly TagCategory[] = [
  { key: 'language', label: 'Languages and tools', kind: 'language' },
  { key: 'topic', label: 'Topics', kind: 'topic' },
  { key: 'difficulty', label: 'Difficulty', kind: 'difficulty' },
];
const DIFFICULTIES = ['beginner', 'intermediate', 'advanced'] as const;

/** One tag per covered value, each linking to the catalogue filtered by it; zero difficulties left out. */
export function coverageTags(c: Activity['coverage']): Tag[] {
  const tech = (param: 'language' | 'tool', kind: string) => (x: { slug: string; katas: number }): Tag => ({
    category: 'language', kind, label: techFor(x.slug).label, tech: x.slug, count: x.katas, link: '/katas', query: { [param]: x.slug },
  });
  return [
    ...c.languages.map(tech('language', 'language')),
    ...c.tools.map(tech('tool', 'tool')),
    ...c.topics.map((x) => ({ category: 'topic', label: x.slug, prefix: '#', count: x.katas, link: '/katas', query: { topic: x.slug } })),
    ...DIFFICULTIES.filter((d) => c.difficulty[d] > 0).map((d) => ({
      category: 'difficulty', label: d[0].toUpperCase() + d.slice(1), count: c.difficulty[d], link: '/katas', query: { difficulty: d },
    })),
  ];
}

/** The seven days ending with `to`, each active when it has any activity (the streak tile's meter). */
export function lastSevenDays(a: Pick<Activity, 'to' | 'days'>): { date: string; active: boolean }[] {
  const to = toMs(a.to);
  const busy = new Set(a.days.filter((d) => KINDS.some((k) => (d[k.key] || 0) > 0)).map((d) => d.date));
  return Array.from({ length: 7 }, (_, i) => {
    const date = new Date(to - (6 - i) * DAY).toISOString().slice(0, 10);
    return { date, active: busy.has(date) };
  });
}

/** 150 → "2 h 30 min". */
export function duration(minutes: number): string {
  const h = Math.floor(minutes / 60);
  const m = minutes % 60;
  return h ? (m ? `${h} h ${m} min` : `${h} h`) : `${m} min`;
}

/** `/dashboard`: dashboard-insights design.md Decision 6. */
@Component({
  selector: 'kt-dashboard-page',
  imports: [RouterLink, Action, AttemptRow, CopyCommand, Heatmap, List, Page, Section, StackedBars, Stat, State, TagCloud],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './dashboard.html',
  styleUrl: './dashboard.scss',
})
export class DashboardPage {
  protected readonly COVER_CATEGORIES = COVER_CATEGORIES;
  protected readonly duration = duration;
  protected readonly KINDS = KINDS;
  private readonly api = inject(ApiClient);
  protected readonly handle = inject(Session).me()?.handle ?? '';
  /** The Installation section: the one-line install and setup (or the install hint and setup), and uninstall. */
  protected readonly instance = inject(InstanceInfo);
  protected readonly origin = location.origin;
  protected readonly uninstall = computed(() => {
    const i = this.instance.instance();
    return i?.installScript ? `${i.urls.public}/uninstall.sh` : null;
  });

  protected readonly activity = signal<Load<Activity>>({ data: undefined, error: null });
  protected readonly open = signal<Load<Attempt[]>>({ data: undefined, error: null });
  /** All open attempts, for the Continue footer ("Showing 3 of 7"). */
  protected readonly openTotal = signal<number | null>(null);

  protected readonly weeks = computed(() => {
    const a = this.activity().data;
    return a ? lastWeeks(a) : [];
  });
  protected readonly yearTotal = computed(() =>
    (this.activity().data?.days ?? []).reduce((s, d) => s + KINDS.reduce((t, k) => t + (d[k.key] || 0), 0), 0),
  );
  protected readonly week = computed(() => {
    const a = this.activity().data;
    return a ? lastSevenDays(a) : [];
  });
  protected readonly weekLabel = computed(() => `Active on ${this.week().filter((d) => d.active).length} of the last 7 days`);
  protected readonly coverTags = computed(() => {
    const c = this.activity().data?.coverage;
    return c ? coverageTags(c) : [];
  });

  constructor() {
    this.loadActivity();
    this.loadOpen();
    // Decision 8: every activity kind reaches the user as one of these; refetch both quietly.
    inject(Events).on(['attempt.updated', 'attempt.deleted', 'submission.created', 'review.posted', 'kata.version.published'], () => true, () =>
      Promise.all([this.loadActivity(true), this.loadOpen(true)]),
    );
  }

  protected loadActivity(quiet = false): Promise<void> {
    const url = '/api/v1/me/activity';
    const tz = Intl.DateTimeFormat().resolvedOptions().timeZone;
    return this.fill(
      this.activity,
      () =>
        // Encoded by hand: HttpParams leaves the "/" of "Europe/Berlin" bare; the spec names %2F.
        this.api.get<Activity>(tz ? `${url}?tz=${encodeURIComponent(tz)}` : url).catch((e: unknown) => {
          // A zone the server's tzdata does not know yet: fall back to UTC (design.md Risks).
          if (tz && e instanceof ApiError && e.status === 400 && e.code === 'bad_request') return this.api.get<Activity>(url);
          throw e;
        }),
      quiet,
    );
  }

  protected loadOpen(quiet = false): Promise<void> {
    // Already ordered by last activity; the rest lives at /katas/attempts.
    return this.fill(this.open, () => this.api.get<AttemptPage>('/api/v1/attempts', { state: 'open', limit: 3 }).then((r) => {
      this.openTotal.set(r.total);
      return r.attempts;
    }), quiet);
  }

  protected state(s: Load<unknown>): ListState {
    return s.error ? 'error' : s.data ? 'ready' : 'loading';
  }

  /** `quiet` (a live refresh): keep what is shown, no loading state, no error on failure. */
  private async fill<T>(target: WritableSignal<Load<T>>, fetch: () => Promise<T>, quiet: boolean): Promise<void> {
    if (!quiet) target.set({ data: undefined, error: null });
    try {
      target.set({ data: await fetch(), error: null });
    } catch (error) {
      if (!quiet) target.set({ data: undefined, error });
    }
  }
}
