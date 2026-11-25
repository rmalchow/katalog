import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { OidcPage } from './oidc';

describe('OidcPage', () => {
  beforeEach(() => TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting()] }));

  async function render(providers: unknown[]) {
    const fixture = TestBed.createComponent(OidcPage);
    await fixture.whenStable();
    TestBed.inject(HttpTestingController).expectOne('/api/v1/admin/oidc-providers').flush({ providers });
    await new Promise((r) => setTimeout(r));
    await fixture.whenStable();
    return fixture.nativeElement as HTMLElement;
  }

  it('explains approval provisioning and shows the redirect URI', async () => {
    const el = await render([
      { id: 'dex', name: 'Dex', issuer: 'https://dex', clientId: 'katalog', provisioning: 'approval', redirectUri: 'https://www/cb' },
    ]);
    expect(el.textContent).toContain('new users wait on the Approvals page');
    expect(el.textContent).toContain('https://www/cb');
  });

  it('says so when no provider is configured', async () => {
    expect((await render([])).textContent).toContain('No providers configured.');
  });
});
