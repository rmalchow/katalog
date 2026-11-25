import { Component, inject, signal } from '@angular/core';
import { ApiClient, Badge, CopyCommand, ErrorAlert, Page, Props, Section, type OidcProviderInfo } from '@katalog/shared';

const provisioning: Record<OidcProviderInfo['provisioning'], string> = {
  off: 'only existing users can sign in',
  on: 'new users are created',
  approval: 'new users wait on the Approvals page',
};

@Component({
  selector: 'kt-oidc-page',
  imports: [CopyCommand, ErrorAlert, Page, Section, Badge, Props],
  template: `
    <kt-page heading="OIDC providers" lede="Providers are configured through the environment (KATALOG_OIDC_*); changes need an api restart.">
      <kt-error-alert [error]="error()" />
      @if (providers(); as list) {
        @for (p of list; track p.id) {
          <kt-section [heading]="p.name">
            <div actions><kt-badge tone="info">{{ p.provisioning }}</kt-badge></div>
            <p class="muted">{{ p.issuer }}</p>
            <kt-props [items]="[{ label: 'Id', value: p.id, mono: true }, { label: 'Client id', value: p.clientId, mono: true }, { label: 'Provisioning', value: p.provisioning + ': ' + explain(p) }]" />
            <kt-copy-command [command]="p.redirectUri" />
          </kt-section>
        } @empty {
          <kt-section heading="No providers" empty><p>No providers configured.</p></kt-section>
        }
      }
    </kt-page>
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
