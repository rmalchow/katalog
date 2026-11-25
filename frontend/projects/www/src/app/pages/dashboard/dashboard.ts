import { Component, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { ApiClient, Session, type Attempt, type KataAttempts, type KataSummary, type Workspace } from '@katalog/shared';
import { ErrorAlert } from '../../ui/error-alert';
import { RelativeTime } from '../../ui/relative-time';
import { StatusBadge } from '../../ui/status-badge';

/** One independently loaded section: undefined while loading. */
interface Section<T> {
  data: T | undefined;
  error: unknown;
}

@Component({
  selector: 'kt-dashboard-page',
  imports: [RouterLink, ErrorAlert, RelativeTime, StatusBadge],
  templateUrl: './dashboard.html',
  styleUrl: './dashboard.scss',
})
export class DashboardPage {
  private readonly api = inject(ApiClient);
  private readonly session = inject(Session);

  protected readonly open = signal<Section<Attempt[]>>({ data: undefined, error: null });
  protected readonly completed = signal<Section<Attempt[]>>({ data: undefined, error: null });
  protected readonly katas = signal<Section<KataSummary[]>>({ data: undefined, error: null });
  protected readonly workspaces = signal<Section<Workspace[]>>({ data: undefined, error: null });
  /** "owner/name" -> started/passed; a kata whose request failed has no entry. */
  protected readonly counts = signal<Record<string, { started: number; passed: number }>>({});

  constructor() {
    this.fill(this.open, this.api.get<{ attempts: Attempt[] }>('/api/v1/attempts', { state: 'open' }).then((r) => r.attempts));
    this.fill(this.completed, this.api.get<{ attempts: Attempt[] }>('/api/v1/attempts', { state: 'completed' }).then((r) => r.attempts));
    this.fill(this.workspaces, this.api.get<{ workspaces: Workspace[] }>('/api/v1/workspaces').then((r) => r.workspaces));
    const handle = this.session.me()?.handle ?? '';
    this.fill(this.katas, this.api.get<{ katas: KataSummary[] }>('/api/v1/katas', { owner: handle }).then((r) => r.katas), (k) => this.loadCounts(k));
  }

  private fill<T>(target: { set(v: Section<T>): void }, p: Promise<T>, then?: (v: T) => void): void {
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
