import { Component, computed, inject, signal } from '@angular/core';
import { ApiClient, Action, Badge, Events, List, Page, Row, Time, Workspace } from '@katalog/shared';
import { RouterLink } from '@angular/router';

@Component({
  selector: 'kt-workspaces-page',
  imports: [RouterLink, Page, List, Row, Badge, Time, Action],
  template: `
    <kt-page heading="Workspaces" lede="A workspace is a repository with your persona and agent set up.">
      <a actions ktAction tone="primary" icon="add" routerLink="/workspaces/new">New workspace</a>
      <kt-list label="Workspaces" [state]="state()" [error]="failure()" [count]="workspaces()?.length ?? 0"
        emptyText="No workspaces yet." (retry)="load()">
        @for (w of workspaces(); track w.id) {
          <li ktRow [link]="['/workspaces', w.id]">
            {{ w.name }}
            <span secondary>{{ w.persona.title }} · {{ w.agent.title }}</span>
            <span end>
              @if (w.outdated) { <kt-badge tone="warn">Outdated</kt-badge> }
              @if (w.generatedAt) { <span class="muted">generated <kt-time [value]="w.generatedAt" /></span> }
            </span>
          </li>
        }
      </kt-list>
    </kt-page>
  `,
})
export class WorkspacesPage {
  private readonly api = inject(ApiClient);
  readonly workspaces = signal<Workspace[] | null>(null);
  readonly failure = signal<unknown>(null);
  protected readonly state = computed(() => (this.failure() ? 'error' : this.workspaces() ? 'ready' : 'loading'));

  constructor() {
    this.load();
    inject(Events).on(['workspace.updated'], () => true, () => this.refresh());
  }

  /** Live refetch: keeps the list on screen, no loading state, a failure keeps it. */
  protected refresh(): Promise<void> {
    return this.api.get<{ workspaces: Workspace[] }>('/api/v1/workspaces').then((r) => this.workspaces.set(r.workspaces), () => {});
  }

  protected load(): void {
    this.failure.set(null);
    this.api
      .get<{ workspaces: Workspace[] }>('/api/v1/workspaces')
      .then((r) => this.workspaces.set(r.workspaces), (e) => this.failure.set(e));
  }
}
