import { Component, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { ApiClient, Workspace } from '@katalog/shared';
import { ErrorAlert } from '../../ui/error-alert';
import { RelativeTime } from '../../ui/relative-time';

@Component({
  selector: 'kt-workspaces-page',
  imports: [RouterLink, ErrorAlert, RelativeTime],
  template: `
    <div class="cluster">
      <h1>My workspaces</h1>
      <a class="button" routerLink="/workspaces/new">New workspace</a>
    </div>
    <kt-error-alert [error]="error()" />
    @if (workspaces(); as list) {
      @if (list.length === 0) {
        <p class="muted">No workspaces yet. A workspace is a repository with your persona and agent set up.</p>
      } @else {
        <ul class="stack">
          @for (w of list; track w.id) {
            <li class="card">
              <a [routerLink]="['/workspaces', w.id]">{{ w.name }}</a>
              <span class="muted">
                {{ w.persona.title }} · {{ w.agent.title }}
                @if (w.generatedAt) { · generated <kt-relative-time [value]="w.generatedAt" /> }
              </span>
              @if (w.outdated) { <span class="badge danger">outdated</span> }
            </li>
          }
        </ul>
      }
    } @else if (!error()) {
      <p class="muted">Loading…</p>
    }
  `,
})
export class WorkspacesPage {
  readonly workspaces = signal<Workspace[] | null>(null);
  readonly error = signal<unknown>(null);

  constructor() {
    inject(ApiClient)
      .get<{ workspaces: Workspace[] }>('/api/v1/workspaces')
      .then((r) => this.workspaces.set(r.workspaces), (e) => this.error.set(e));
  }
}
