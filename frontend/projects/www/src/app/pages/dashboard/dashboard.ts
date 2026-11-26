import { ChangeDetectionStrategy, Component, inject, signal, type WritableSignal } from '@angular/core';
import { RouterLink } from '@angular/router';
import {
  ATTEMPT_STATUS,
  Action,
  ApiClient,
  Badge,
  Events,
  Icon,
  List,
  Page,
  Progress,
  Row,
  Section,
  Session,
  Status,
  TechIcon,
  Time,
  leadTech,
  type Attempt,
  type KataAttempts,
  type KataSummary,
  type ListState,
  type Workspace,
} from '@katalog/shared';

/** One independently loaded section: data undefined while loading or failed. */
interface Load<T> {
  data: T | undefined;
  error: unknown;
}

/** `/dashboard`: design.md "Worked example: Bob's dashboard". */
@Component({
  selector: 'kt-dashboard-page',
  imports: [RouterLink, Action, Badge, Icon, List, Page, Progress, Row, Section, Status, TechIcon, Time],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './dashboard.html',
})
export class DashboardPage {
  protected readonly leadTech = leadTech;
  private readonly api = inject(ApiClient);
  protected readonly handle = inject(Session).me()?.handle ?? '';
  protected readonly ATTEMPT_STATUS = ATTEMPT_STATUS;

  protected readonly open = signal<Load<Attempt[]>>({ data: undefined, error: null });
  protected readonly completed = signal<Load<Attempt[]>>({ data: undefined, error: null });
  protected readonly katas = signal<Load<KataSummary[]>>({ data: undefined, error: null });
  protected readonly workspaces = signal<Load<Workspace[]>>({ data: undefined, error: null });
  /** "owner/name" -> started/passed; a kata whose request failed has no entry. */
  protected readonly counts = signal<Record<string, { started: number; passed: number }>>({});

  constructor() {
    this.loadOpen();
    this.loadCompleted();
    this.loadKatas();
    this.loadWorkspaces();

    // design.md Decision 10: each section refetches quietly on the events that concern it.
    const events = inject(Events);
    const attemptTypes = ['attempt.updated', 'submission.created', 'review.posted'];
    events.on(attemptTypes, () => true, () => Promise.all([this.loadOpen(true), this.loadCompleted(true)]));
    events.on(
      ['kata.version.published', ...attemptTypes],
      (e) => e.type === 'kata.version.published' || (!!e.kata && !!this.katas().data?.some((k) => `${k.owner}/${k.name}` === e.kata)),
      () => this.loadKatas(true),
    );
    events.on(['workspace.updated'], () => true, () => this.loadWorkspaces(true));
  }

  protected loadOpen(quiet = false): Promise<void> {
    return this.fill(this.open, () => this.api.get<{ attempts: Attempt[] }>('/api/v1/attempts', { state: 'open' }).then((r) => r.attempts), quiet);
  }
  protected loadCompleted(quiet = false): Promise<void> {
    return this.fill(this.completed, () => this.api.get<{ attempts: Attempt[] }>('/api/v1/attempts', { state: 'completed' }).then((r) => r.attempts), quiet);
  }
  protected loadKatas(quiet = false): Promise<void> {
    return this.fill(
      this.katas,
      () => this.api.get<{ katas: KataSummary[] }>('/api/v1/katas', { owner: this.handle }).then((r) => r.katas),
      quiet,
      (k) => this.loadCounts(k),
    );
  }
  protected loadWorkspaces(quiet = false): Promise<void> {
    return this.fill(this.workspaces, () => this.api.get<{ workspaces: Workspace[] }>('/api/v1/workspaces').then((r) => r.workspaces), quiet);
  }

  protected state(s: Load<unknown>): ListState {
    return s.error ? 'error' : s.data ? 'ready' : 'loading';
  }

  /** `quiet` (a live refresh): keep what is shown, no loading state, no error on failure. */
  private async fill<T>(target: WritableSignal<Load<T>>, fetch: () => Promise<T>, quiet: boolean, then?: (v: T) => void): Promise<void> {
    if (!quiet) target.set({ data: undefined, error: null });
    try {
      const data = await fetch();
      target.set({ data, error: null });
      then?.(data);
    } catch (error) {
      if (!quiet) target.set({ data: undefined, error });
    }
  }

  // ponytail: one request per published kata (N+1); ceiling: the first 50 of the user's katas, fine
  // for an author with a handful. Upgrade path: counts in the catalogue listing.
  private loadCounts(katas: KataSummary[]): void {
    for (const k of katas.filter((k) => k.latestVersion).slice(0, 50)) {
      this.api.get<KataAttempts>(`/api/v1/katas/${k.owner}/${k.name}/attempts`, { limit: 1 }).then(
        (r) => this.counts.update((c) => ({ ...c, [`${k.owner}/${k.name}`]: { started: r.started, passed: r.passed } })),
        () => undefined,
      );
    }
  }

  protected count(k: KataSummary): { started: number; passed: number } | undefined {
    return this.counts()[`${k.owner}/${k.name}`];
  }
}
