import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { provideRouter } from '@angular/router';
import { InstanceInfo, Session, type Instance } from '@katalog/shared';
import { PageLocation } from './location';
import { SigninPage } from './signin';

const inst = (o: Partial<Instance> = {}): Instance => ({
  name: 'Katalog (dev)', passwordAuth: true, selfSignup: true, legal: { imprint: '', privacy: '' }, cliInstall: '', cliVersion: null, installScript: null,
  urls: { public: 'https://www.katalog.acmealias.org', admin: 'https://www.katalog.acmealias.org/admin' }, ...o,
});

async function setup(input: Record<string, string>, instance: Instance) {
  const location = { assign: vi.fn() };
  TestBed.configureTestingModule({
    providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting(), { provide: PageLocation, useValue: location }],
  });
  TestBed.inject(InstanceInfo).instance.set(instance);
  TestBed.inject(Session).me.set(null);
  const http = TestBed.inject(HttpTestingController);
  const fixture = TestBed.createComponent(SigninPage);
  for (const [k, v] of Object.entries(input)) fixture.componentRef.setInput(k, v);
  http.expectOne('/api/v1/auth/providers').flush({ providers: [{ id: 'dex', name: 'Dex (dev)' }] });
  await fixture.whenStable();
  fixture.detectChanges();
  return { fixture, http, location, el: fixture.nativeElement as HTMLElement };
}

describe('SigninPage', () => {
  it('links providers with the encoded returnTo', async () => {
    const { el } = await setup({ returnTo: '/katas/alice/go-worker-pool' }, inst());
    expect(el.querySelector('a[href^="/api/v1/auth"]')?.getAttribute('href')).toBe(
      '/api/v1/auth/oidc/dex/start?returnTo=%2Fkatas%2Falice%2Fgo-worker-pool',
    );
  });

  it('has the page heading as h1', async () => {
    const { el } = await setup({}, inst());
    expect(el.querySelector('h1')?.textContent?.trim()).toBe('Sign in to Katalog (dev)');
  });

  it('links to /signup only while sign-up is open', async () => {
    const { el } = await setup({}, inst());
    expect(el.querySelector('a[href="/signup"]')?.textContent).toBe('Sign up');
    TestBed.resetTestingModule();
    const closed = await setup({}, inst({ selfSignup: false }));
    expect(closed.el.querySelector('a[href="/signup"]')).toBeNull();
  });

  it('shows no password fields when disabled', async () => {
    const { el } = await setup({}, inst({ passwordAuth: false }));
    expect(el.querySelector('input')).toBeNull();
  });

  it('shows the account_pending message', async () => {
    const { el } = await setup({ error: 'account_pending' }, inst());
    expect(el.querySelector('[role=alert]')?.textContent).toContain('waits for approval');
  });

  it('refuses an open redirect after login', async () => {
    const { fixture, http, location, el } = await setup({ returnTo: '//evil.example/' }, inst());
    const set = (sel: string, v: string) => {
      const i = el.querySelector<HTMLInputElement>(sel)!;
      i.value = v;
      i.dispatchEvent(new Event('input'));
    };
    set('input[type=email]', 'a@b.c');
    set('input[type=password]', 'secret');
    el.querySelector('form')!.dispatchEvent(new Event('submit'));
    http.expectOne('/api/v1/auth/login').flush(null, { status: 204, statusText: 'No Content' });
    await fixture.whenStable();
    expect(location.assign).toHaveBeenCalledWith('/');
  });

  it('returns to the admin app at /admin, a full page load into the other app', async () => {
    const returnTo = '/admin/approvals';
    const { fixture, location } = await setup({ returnTo }, inst());
    TestBed.inject(Session).me.set({ handle: 'ops' } as never);
    await fixture.whenStable();
    expect(location.assign).toHaveBeenCalledWith(returnTo);
  });
});
