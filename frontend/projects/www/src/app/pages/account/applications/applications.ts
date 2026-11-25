import { Component, inject, signal } from '@angular/core';
import { ApiClient, Badge, Confirm, ErrorAlert, List, Row, Section, Time, type Application } from '@katalog/shared';

@Component({
  selector: 'kt-account-applications-page',
  imports: [ErrorAlert, Section, List, Row, Badge, Time, Confirm],
  template: `
    <kt-section heading="Applications" icon="app">
      <p class="muted">Tools you connected to your account, such as the CLI or an MCP client.</p>
      <kt-error-alert [error]="error()" />
      <kt-list label="Connected applications" [state]="loaded() ? 'ready' : 'loading'" [count]="apps().length" emptyText="No connected applications.">
        @for (a of apps(); track a.id) {
          <li ktRow>
            {{ a.clientName }}
            <span secondary>
              {{ a.clientKind }}{{ a.resource ? ' · ' + a.resource : '' }} · connected <kt-time [value]="a.createdAt" />
              @if (a.lastUsedAt) { · last used <kt-time [value]="a.lastUsedAt" /> }
            </span>
            <span end>
              @for (s of a.scopes; track s) { <kt-badge>{{ s }}</kt-badge> }
              <kt-confirm label="Disconnect" [confirmLabel]="'Disconnect ' + a.clientName" (confirmed)="remove(a.id)" />
            </span>
          </li>
        }
      </kt-list>
    </kt-section>
  `,
  styles: `:host { display: contents; }`,
})
export class AccountApplicationsPage {
  private readonly api = inject(ApiClient);
  protected readonly apps = signal<Application[]>([]);
  protected readonly loaded = signal(false);
  protected readonly error = signal<unknown>(null);

  constructor() {
    this.api.get<{ applications: Application[] }>('/api/v1/me/applications').then(
      (r) => this.apps.set(r.applications),
      (e) => this.error.set(e),
    ).finally(() => this.loaded.set(true));
  }

  protected async remove(id: string): Promise<void> {
    try {
      await this.api.delete(`/api/v1/me/applications/${id}`);
      this.apps.update((l) => l.filter((a) => a.id !== id));
    } catch (e) {
      this.error.set(e);
    }
  }
}
