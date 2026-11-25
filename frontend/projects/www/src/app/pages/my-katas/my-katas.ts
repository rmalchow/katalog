import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import {
  ApiClient,
  Badge,
  CopyCommand,
  Icon,
  List,
  type ListState,
  More,
  Page,
  Row,
  Section,
  Session,
  type KataAttempts,
  type KataSummary,
} from '@katalog/shared';

const LIMIT = 50;

/** `/katas/mine`, design.md Decision 11: the user's katas including drafts, with attempt counts. */
@Component({
  imports: [Badge, CopyCommand, Icon, List, More, Page, Row, Section],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kt-page heading="My katas" lede="Katas you own, drafts included">
      <kt-list label="My katas" [state]="state()" [error]="error()" [busy]="busy()" [count]="katas().length"
               (retry)="load(false)">
        <p empty>You have no katas yet. Write one with the command below.</p>
        @for (k of katas(); track k.id) {
          <li ktRow [link]="k.latestVersion ? ['/katas', k.owner, k.name] : undefined">
            <kt-icon media name="kata" />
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
  private readonly api = inject(ApiClient);
  private readonly session = inject(Session);

  protected readonly katas = signal<KataSummary[]>([]);
  protected readonly error = signal<unknown>(null);
  protected readonly loaded = signal(false);
  protected readonly busy = signal(false);
  protected readonly more = signal(false);
  private readonly counts = signal<Record<string, { started: number; passed: number }>>({});

  protected readonly state = computed<ListState>(() => (this.error() ? 'error' : this.loaded() ? 'ready' : 'loading'));

  constructor() {
    void this.load(false);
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
