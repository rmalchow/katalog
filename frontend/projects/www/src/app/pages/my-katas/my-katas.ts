import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import {
  ApiClient,
  Badge,
  CopyCommand,
  Events,
  Icon,
  List,
  type ListState,
  More,
  Page,
  Row,
  Section,
  Session,
  TechIcon,
  leadTech,
  type KataAttempts,
  type KataSummary,
} from '@katalog/shared';

const LIMIT = 50;
const MAX = 100; // the api's maximum page size
const ATTEMPT_EVENTS = ['attempt.updated', 'submission.created', 'review.posted'];

/** `/katas/mine`, design.md Decision 11: the user's katas including drafts, with attempt counts. */
@Component({
  imports: [Badge, CopyCommand, Icon, List, More, Page, Row, Section, TechIcon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kt-page heading="My katas" lede="Katas you own, drafts included">
      <kt-list label="My katas" [state]="state()" [error]="error()" [busy]="busy()" [count]="katas().length"
               (retry)="load(false)">
        <p empty>You have no katas yet. Write one with the command below.</p>
        @for (k of katas(); track k.id) {
          <li ktRow [link]="k.latestVersion ? ['/katas', k.owner, k.name] : undefined">
            @if (leadTech(k); as t) { <kt-tech-icon media decorative [value]="t" /> } @else { <kt-icon media name="kata" /> }
            {{ k.title || k.name }}
            <span secondary>{{ k.owner }}/{{ k.name }} · {{ k.latestVersion?.version ?? 'draft' }}</span>
            @if (k.draft) { <kt-badge end>Draft</kt-badge> }
            @if (count(k); as c) { <span end class="kit-num">{{ c.started }} started · {{ c.passed }} passed</span> }
          </li>
        }
        <kt-more foot [shown]="katas().length" [hasMore]="more()" [busy]="busy()" (more)="load(true)" />
      </kt-list>

      <kt-section heading="Write a kata" icon="my-katas">
        <p class="muted">Create a kata skeleton with the CLI, then push it and tag a version to publish it.</p>
        <kt-copy-command command="katalog kata init my-kata" />
      </kt-section>
    </kt-page>
  `,
  styles: 'p { margin: 0; }',
})
export class MyKatasPage {
  protected readonly leadTech = leadTech;
  private readonly api = inject(ApiClient);
  private readonly session = inject(Session);

  protected readonly katas = signal<KataSummary[]>([]);
  protected readonly error = signal<unknown>(null);
  protected readonly loaded = signal(false);
  protected readonly busy = signal(false);
  protected readonly more = signal(false);
  private readonly events = inject(Events);
  private readonly stale = new Set<string>();
  private readonly counts = signal<Record<string, { started: number; passed: number }>>({});

  protected readonly state = computed<ListState>(() => (this.error() ? 'error' : this.loaded() ? 'ready' : 'loading'));

  private refreshAfterLoad = false;

  constructor() {
    void this.load(false);
    this.events.on(['kata.version.published'], () => true, () => this.refresh());
    this.events.on(
      ATTEMPT_EVENTS,
      (e) => {
        const k = this.katas().find((k) => `${k.owner}/${k.name}` === e.kata);
        if (k) this.stale.add(k.id);
        return !!k;
      },
      () => this.refreshCounts(),
    );
  }

  /**
   * Live refetch: from the start with a limit covering the rows shown, so rows loaded on request stay.
   * Quiet: no loading state, a failure keeps the list. While a load runs it is deferred until that
   * load ends (a "Load more" answer refreshes only the next page). A row beyond the api's 100 stays
   * unrefreshed until "Load more".
   */
  protected async refresh(): Promise<void> {
    if (this.busy()) {
      this.refreshAfterLoad = true;
      return;
    }
    const limit = Math.min(MAX, Math.max(LIMIT, this.katas().length));
    try {
      const r = await this.api.get<{ katas: KataSummary[] }>('/api/v1/katas', {
        owner: this.session.me()?.handle ?? '',
        limit,
      });
      this.katas.set(r.katas);
      this.more.set(r.katas.length === limit);
      this.loadCounts(r.katas);
    } catch {
      // keep what is shown
    }
  }

  /** Counts of the katas an attempt event named; all of them after a reconnect (`hello`, no event). */
  private refreshCounts(): void {
    const all = this.katas();
    this.loadCounts(this.stale.size ? all.filter((k) => this.stale.has(k.id)) : all);
    this.stale.clear();
  }

  /** First page, or (`next`) the page after the last loaded kata. */
  protected async load(next: boolean): Promise<void> {
    if (this.busy()) return;
    this.busy.set(true);
    this.error.set(null);
    const after = next ? this.katas().at(-1)?.id : undefined;
    try {
      const r = await this.api.get<{ katas: KataSummary[] }>('/api/v1/katas', {
        owner: this.session.me()?.handle ?? '',
        limit: LIMIT,
        ...(after ? { after } : {}),
      });
      this.katas.update((k) => (next ? [...k, ...r.katas] : r.katas));
      this.more.set(r.katas.length === LIMIT);
      this.loaded.set(true);
      this.loadCounts(r.katas);
    } catch (e) {
      this.error.set(e);
    } finally {
      this.busy.set(false);
      if (this.refreshAfterLoad) {
        this.refreshAfterLoad = false;
        void this.refresh();
      }
    }
  }

  // ponytail: one request per published kata of the loaded page (N+1), as on the dashboard; fine for
  // an author with a handful. Upgrade path: counts in the catalogue listing.
  private loadCounts(katas: KataSummary[]): void {
    for (const k of katas.filter((k) => k.latestVersion)) {
      this.api.get<KataAttempts>(`/api/v1/katas/${encodeURIComponent(k.owner)}/${encodeURIComponent(k.name)}/attempts`, { limit: 1 }).then(
        (r) => this.counts.update((c) => ({ ...c, [k.id]: { started: r.started, passed: r.passed } })),
        () => undefined,
      );
    }
  }

  protected count(k: KataSummary): { started: number; passed: number } | undefined {
    return this.counts()[k.id];
  }
}
