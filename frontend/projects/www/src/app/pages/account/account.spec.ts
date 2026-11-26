import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { InstanceInfo, Session, type Me, type Token } from '@katalog/shared';
import { AccountProfilePage } from './profile/profile';
import { AccountSecurityPage } from './security/security';
import { AccountTokensPage } from './tokens/tokens';
import { ProfilePage } from '../profile/profile';

const me: Me = {
  id: '1', handle: 'alice', displayName: 'Alice', email: 'a@example.com', emailVerified: true, role: 'user',
  hasPassword: true, identities: [], profileVisibility: 'public', profileVisibilityDefault: 'signed_in', createdAt: '2026-01-01T00:00:00Z',
};

function setup() {
  TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
  TestBed.inject(Session).me.set(me);
  return TestBed.inject(HttpTestingController);
}

describe('account and profile pages', () => {
  it('sends null when the instance default is selected, and only changed fields', async () => {
    const http = setup();
    const f = TestBed.createComponent(AccountProfilePage);
    await f.whenStable();
    const el: HTMLElement = f.nativeElement;
    const radio = el.querySelector<HTMLInputElement>('input[type=radio][value=default]')!;
    radio.click();
    f.detectChanges();
    el.querySelector('form')!.dispatchEvent(new Event('submit'));
    const req = http.expectOne('/api/v1/me');
    expect(req.request.method).toBe('PATCH');
    expect(req.request.body).toEqual({ profileVisibility: null });
    req.flush({ ...me, profileVisibility: null });
  });

  it('links an unlinked provider with mode=link', async () => {
    const http = setup();
    TestBed.inject(InstanceInfo).providers = () => Promise.resolve([{ id: 'dex', name: 'Dex' }]);
    const f = TestBed.createComponent(AccountSecurityPage);
    await f.whenStable();
    f.detectChanges();
    const a = (f.nativeElement as HTMLElement).querySelector<HTMLAnchorElement>('a[href*="mode=link"]')!;
    expect(a.getAttribute('href')).toBe('/api/v1/auth/oidc/dex/start?mode=link&returnTo=%2Faccount%2Fsecurity');
    http.verify();
  });

  it('shows a created token once; the reloaded list has no value', async () => {
    const http = setup();
    const f = TestBed.createComponent(AccountTokensPage);
    http.expectOne('/api/v1/me/tokens').flush({ tokens: [] });
    await f.whenStable();
    const c = f.componentInstance as unknown as { form: { controls: Record<string, { setValue(v: unknown): void }> }; create(): Promise<void> };
    c.form.controls['name']!.setValue('laptop git');
    c.form.controls['gitWrite']!.setValue(true);
    const p = c.create();
    const post = http.expectOne((r) => r.method === 'POST');
    expect(post.request.body).toEqual({ name: 'laptop git', scopes: ['katalog', 'git:write'], expiresInDays: 90 });
    const t: Token = { id: 't', name: 'laptop git', scopes: ['git:write'], createdAt: '2026-11-24T00:00:00Z', expiresAt: '2027-02-22T00:00:00Z', lastUsedAt: null };
    post.flush({ ...t, token: 'katalog_pat_secret' });
    await new Promise((r) => setTimeout(r));
    http.expectOne('/api/v1/me/tokens').flush({ tokens: [t] });
    await p;
    f.detectChanges();
    const text = (f.nativeElement as HTMLElement).textContent!;
    expect(text).toContain('katalog_pat_secret');
    expect(document.activeElement?.getAttribute('aria-label')).toBe('Copy token');
    const f2 = TestBed.createComponent(AccountTokensPage);
    http.expectOne('/api/v1/me/tokens').flush({ tokens: [t] });
    await f2.whenStable();
    f2.detectChanges();
    expect((f2.nativeElement as HTMLElement).textContent).not.toContain('katalog_pat_secret');
    expect((f2.nativeElement as HTMLElement).textContent).toContain('laptop git');
  });

  it('sends nothing for Unlink until the inline confirmation is clicked', async () => {
    const http = setup();
    TestBed.inject(Session).me.set({ ...me, identities: [{ id: 'i1', provider: 'dex', email: 'a@example.com' } as Me['identities'][number]] });
    const f = TestBed.createComponent(AccountSecurityPage);
    await f.whenStable();
    f.detectChanges();
    const el: HTMLElement = f.nativeElement;
    el.querySelector<HTMLButtonElement>('kt-confirm button')!.click();
    f.detectChanges();
    http.expectNone('/api/v1/me/identities/i1');
    await new Promise((r) => setTimeout(r, 450));
    el.querySelector<HTMLButtonElement>('kt-confirm button')!.click();
    http.expectOne('/api/v1/me/identities/i1').flush(null);
  });

  it('makes no request for an invalid handle', async () => {
    const http = setup();
    const f = TestBed.createComponent(ProfilePage);
    f.componentRef.setInput('handle', 'Bad_Handle');
    await f.whenStable();
    f.detectChanges();
    http.verify();
    expect((f.nativeElement as HTMLElement).querySelector('h1')!.textContent).toContain('Page not found');
  });
});
