import { DatePipe } from '@angular/common';
import { Component, inject, signal } from '@angular/core';
import { ApiClient, type Application } from '@katalog/shared';
import { ConfirmDialog } from '../../../ui/confirm-dialog';
import { ErrorAlert } from '../../../ui/error-alert';

@Component({
  selector: 'kt-account-applications-page',
  imports: [DatePipe, ErrorAlert, ConfirmDialog],
  template: `
    <h1>Applications</h1>
    <p>Tools you connected to your account, such as the CLI or an MCP client.</p>
    <kt-error-alert [error]="error()" />
    @if (apps().length) {
      <table>
        <thead><tr><th>Application</th><th>Kind</th><th>Scopes</th><th>Resource</th><th>Connected</th><th>Last used</th><th></th></tr></thead>
        <tbody>
          @for (a of apps(); track a.id) {
            <tr>
              <td>{{ a.clientName }}</td>
              <td>{{ a.clientKind }}</td>
              <td>{{ a.scopes.join(', ') }}</td>
              <td>{{ a.resource ?? '' }}</td>
              <td>{{ a.createdAt | date: 'yyyy-MM-dd' }}</td>
              <td>{{ a.lastUsedAt | date: 'yyyy-MM-dd' }}</td>
              <td><button type="button" class="danger" (click)="pending.set(a.id); dlg.open()">Disconnect</button></td>
            </tr>
          }
        </tbody>
      </table>
    } @else if (loaded()) {
      <p class="muted">No connected applications.</p>
    }
    <kt-confirm-dialog #dlg heading="Disconnect application?" confirmLabel="Disconnect" danger (confirmed)="remove()">
      <p>It loses access to your account until you connect it again.</p>
    </kt-confirm-dialog>
  `,
})
export class AccountApplicationsPage {
  private readonly api = inject(ApiClient);
  protected readonly apps = signal<Application[]>([]);
  protected readonly loaded = signal(false);
  protected readonly pending = signal<string | null>(null);
  protected readonly error = signal<unknown>(null);

  constructor() {
    this.api.get<{ applications: Application[] }>('/api/v1/me/applications').then(
      (r) => this.apps.set(r.applications),
      (e) => this.error.set(e),
    ).finally(() => this.loaded.set(true));
  }

  protected async remove(): Promise<void> {
    const id = this.pending();
    if (!id) return;
    try {
      await this.api.delete(`/api/v1/me/applications/${id}`);
      this.apps.update((l) => l.filter((a) => a.id !== id));
    } catch (e) {
      this.error.set(e);
    }
  }
}
