import { Component, inject, signal } from '@angular/core';
import { ApiClient, CopyCommand, ErrorAlert, type OidcProviderInfo } from '@katalog/shared';

const provisioning: Record<OidcProviderInfo['provisioning'], string> = {
  off: 'only existing users can sign in',
  on: 'new users are created',
  approval: 'new users wait on the Approvals page',
};

@Component({
  selector: 'kt-oidc-page',
  imports: [CopyCommand, ErrorAlert],
  template: `
    <h1>OIDC providers</h1>
    <p>Providers are configured with <code>KATALOG_OIDC_*</code> environment variables; changes need an api restart.</p>
    <kt-error-alert [error]="error()" />
    @if (providers(); as list) {
      @if (list.length) {
        <table>
          <thead><tr><th>Name</th><th>Id</th><th>Issuer</th><th>Client id</th><th>Provisioning</th><th>Redirect URI</th></tr></thead>
          <tbody>
            @for (p of list; track p.id) {
              <tr>
                <td>{{ p.name }}</td>
                <td>{{ p.id }}</td>
                <td>{{ p.issuer }}</td>
                <td>{{ p.clientId }}</td>
                <td><code>{{ p.provisioning }}</code>: {{ explain(p) }}</td>
                <td><kt-copy-command [command]="p.redirectUri" /></td>
              </tr>
            }
          </tbody>
        </table>
      } @else {
        <p>No providers configured.</p>
      }
    }
  `,
})
export class OidcPage {
  private readonly api = inject(ApiClient);
  protected readonly providers = signal<OidcProviderInfo[] | null>(null);
  protected readonly error = signal<unknown>(null);

  constructor() {
    this.api.get<{ providers: OidcProviderInfo[] }>('/api/v1/admin/oidc-providers').then(
      (r) => this.providers.set(r.providers),
      (e: unknown) => this.error.set(e),
    );
  }

  protected explain(p: OidcProviderInfo): string {
    return provisioning[p.provisioning];
  }
}
