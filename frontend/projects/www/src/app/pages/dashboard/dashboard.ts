import { ChangeDetectionStrategy, Component, inject, signal, type WritableSignal } from '@angular/core';
import { RouterLink } from '@angular/router';
import {
  ATTEMPT_STATUS,
  Action,
  ApiClient,
  Badge,
  List,
  Page,
  Progress,
  Row,
  Section,
  Session,
  Status,
  Time,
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
  imports: [RouterLink, Action, Badge, List, Page, Progress, Row, Section, Status, Time],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './dashboard.html',
})
export class DashboardPage {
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
  }

  protected loadOpen(): void {
    this.fill(this.open, this.api.get<{ attempts: Attempt[] }>('/api/v1/attempts', { state: 'open' }).then((r) => r.attempts));
  }
  protected loadCompleted(): void {
    this.fill(this.completed, this.api.get<{ attempts: Attempt[] }>('/api/v1/attempts', { state: 'completed' }).then((r) => r.attempts));
  }
  protected loadKatas(): void {
    this.fill(this.katas, this.api.get<{ katas: KataSummary[] }>('/api/v1/katas', { owner: this.handle }).then((r) => r.katas), (k) =>
      this.loadCounts(k),
    );
  }
  protected loadWorkspaces(): void {
    this.fill(this.workspaces, this.api.get<{ workspaces: Workspace[] }>('/api/v1/workspaces').then((r) => r.workspaces));
  }

  protected state(s: Load<unknown>): ListState {
    return s.error ? 'error' : s.data ? 'ready' : 'loading';
  }

  private fill<T>(target: WritableSignal<Load<T>>, p: Promise<T>, then?: (v: T) => void): void {
    target.set({ data: undefined, error: null });
    p.then(
      (data) => {
        target.set({ data, error: null });
        then?.(data);
      },
      (error: unknown) => target.set({ data: undefined, error }),
    );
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
