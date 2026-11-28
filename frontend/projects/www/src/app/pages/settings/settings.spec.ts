import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { InstanceInfo, Session, type Me, type Token } from '@katalog/shared';
import { routes } from '../../app.routes';
import { NotificationsService } from '../../shell/notifications';
import { ProfileSection } from './profile-section';
import { SecuritySection } from './security-section';
import { TokensSection } from './tokens-section';

const me: Me = {
  id: '1', handle: 'alice', displayName: 'Alice', tagline: '', email: 'a@example.com', emailVerified: true, role: 'user',
  hasPassword: true, identities: [], profileVisibility: 'public', profileVisibilityDefault: 'signed_in', showActivity: true, createdAt: '2026-01-01T00:00:00Z',
};

function setup() {
  TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
  TestBed.inject(Session).me.set(me);
  return TestBed.inject(HttpTestingController);
}

async function open(url: string, who: Me = me) {
  TestBed.configureTestingModule({
    providers: [
      provideRouter(routes, withComponentInputBinding()), provideHttpClient(), provideHttpClientTesting(),
      { provide: NotificationsService, useValue: { unread: signal(0) } },
    ],
  });
  TestBed.inject(Session).me.set(who);
  TestBed.inject(InstanceInfo).instance.set({ name: 'Katalog', urls: { public: '', admin: ADMIN } } as never);
  const harness = await RouterTestingHarness.create();
  await harness.navigateByUrl(url);
  const http = TestBed.inject(HttpTestingController);
  http.match((r) => r.url === `/api/v1/users/${who.handle}`).forEach((r) => r.flush({ handle: who.handle, displayName: '', tagline: '', createdAt: '2019-12-15T12:00:00Z' }));
  await new Promise((r) => setTimeout(r));
  harness.detectChanges();
  await harness.fixture.whenStable();
  return { el: harness.routeNativeElement!, url: TestBed.inject(Router).url, http };
}

const ADMIN = '/admin';

describe('settings page', () => {
  it('shows a smaller second tab row and only the chosen section, without a Settings heading', async () => {
    const { el, url, http } = await open('/alice/settings/tokens');
    expect(url).toBe('/alice/settings/tokens');
    const nav = el.querySelector('nav[aria-label="Settings"]')!;
    expect([...nav.querySelectorAll('a')].map((a) => [a.textContent!.trim(), a.getAttribute('href')])).toEqual([
      ['Profile', '/alice/settings/profile'], ['Security', '/alice/settings/security'], ['Tokens', '/alice/settings/tokens'],
      ['Applications', '/alice/settings/applications'], ['Notifications', '/alice/settings/notifications'],
    ]);
    expect(nav.querySelector('a[aria-current=page]')?.textContent?.trim()).toBe('Tokens');
    expect(el.querySelector('kt-settings-tokens')).not.toBeNull();
    expect(el.querySelector('kt-settings-profile, kt-settings-security')).toBeNull();
    expect([...el.querySelectorAll('h1, h2, h3')].map((h) => h.textContent!.trim())).not.toContain('Settings');
    http.match(() => true);
  });

  it('redirects the bare address and the old anchors to the tab, keeping the query', async () => {
    const cases: [string, string][] = [
      ['/alice/settings', '/alice/settings/profile'],
      ['/alice/settings#tokens', '/alice/settings/tokens'],
      ['/alice/settings?x=1#notifications', '/alice/settings/notifications?x=1'],
      ['/alice/settings#security', '/alice/settings/security'],
      ['/alice/settings#nonsense', '/alice/settings/profile'],
      ['/alice/settings/colours', '/alice/settings/profile'],
      ['/account/tokens', '/alice/settings/tokens'],
      ['/account', '/alice/settings/profile'],
    ];
    for (const [from, to] of cases) {
      TestBed.resetTestingModule();
      const { url, http } = await open(from);
      expect(url, from).toBe(to);
      http.match(() => true);
    }
  });

  it('offers Administration only to admins, linking to /admin', async () => {
    let r = await open('/alice/settings#administration');
    expect(r.url).toBe('/alice/settings/profile');
    expect(r.el.querySelector('nav[aria-label="Settings"]')!.textContent).not.toContain('Administration');
    r.http.match(() => true);
    TestBed.resetTestingModule();
    r = await open('/alice/settings#administration', { ...me, role: 'admin' });
    expect(r.url).toBe('/alice/settings/administration');
    expect([...r.el.querySelectorAll('nav[aria-label="Settings"] a')].at(-1)?.textContent?.trim()).toBe('Administration');
    expect(r.el.querySelector('kt-settings-administration a')?.getAttribute('href')).toBe(ADMIN);
    r.http.match(() => true);
  });

  it('after a handle change replaces the address with /<new>/settings/profile', async () => {
    const http = setup();
    const nav = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const f = TestBed.createComponent(ProfileSection);
    await f.whenStable();
    const el: HTMLElement = f.nativeElement;
    const input = el.querySelector<HTMLInputElement>('input[formControlName=handle]')!;
    input.value = 'alicia';
    input.dispatchEvent(new Event('input'));
    el.querySelector('form')!.dispatchEvent(new Event('submit'));
    http.expectOne('/api/v1/me').flush({ ...me, handle: 'alicia' });
    await f.whenStable();
    await new Promise((r) => setTimeout(r));
    expect(nav).toHaveBeenCalledWith(['/', 'alicia', 'settings', 'profile'], { replaceUrl: true });
  });

  it('sends null when the instance default is selected, and only changed fields', async () => {
    const http = setup();
    const f = TestBed.createComponent(ProfileSection);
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

  it('the activity switch reflects showActivity and sends false when turned off', async () => {
    const http = setup();
    const f = TestBed.createComponent(ProfileSection);
    await f.whenStable();
    const el: HTMLElement = f.nativeElement;
    const box = el.querySelector<HTMLInputElement>('input[formControlName=showActivity]')!;
    expect(el.textContent).toContain('Show my activity on my profile');
    expect(box.checked).toBe(true);
    box.click();
    f.detectChanges();
    el.querySelector('form')!.dispatchEvent(new Event('submit'));
    const req = http.expectOne('/api/v1/me');
    expect(req.request.body).toEqual({ showActivity: false });
    req.flush({ ...me, showActivity: false });
  });

  it('sets and clears the tagline, states the limit and shows the api error', async () => {
    const http = setup();
    const f = TestBed.createComponent(ProfileSection);
    await f.whenStable();
    const el: HTMLElement = f.nativeElement;
    expect(el.textContent).toContain('80 characters');
    const input = el.querySelector<HTMLInputElement>('input[formControlName=tagline]')!;
    const save = async () => {
      el.querySelector('form')!.dispatchEvent(new Event('submit'));
      return http.expectOne('/api/v1/me');
    };
    input.value = 'I like trains';
    input.dispatchEvent(new Event('input'));
    let req = await save();
    expect(req.request.body).toEqual({ tagline: 'I like trains' });
    req.flush({ ...me, tagline: 'I like trains' });
    await f.whenStable();
    f.detectChanges();
    input.value = '';
    input.dispatchEvent(new Event('input'));
    req = await save();
    expect(req.request.body).toEqual({ tagline: '' });
    req.flush({ error: { code: 'bad_request', message: 'tagline too long' } }, { status: 400, statusText: 'Bad Request' });
    await f.whenStable();
    f.detectChanges();
    expect(el.textContent).toContain('tagline too long');
  });

  it('links an unlinked provider with mode=link', async () => {
    const http = setup();
    TestBed.inject(InstanceInfo).providers = () => Promise.resolve([{ id: 'dex', name: 'Dex' }]);
    const f = TestBed.createComponent(SecuritySection);
    await f.whenStable();
    f.detectChanges();
    const a = (f.nativeElement as HTMLElement).querySelector<HTMLAnchorElement>('a[href*="mode=link"]')!;
    expect(a.getAttribute('href')).toBe('/api/v1/auth/oidc/dex/start?mode=link&returnTo=%2Falice%2Fsettings%2Fsecurity');
    http.verify();
  });

  it('shows a created token once; the reloaded list has no value', async () => {
    const http = setup();
    const f = TestBed.createComponent(TokensSection);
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
    const f2 = TestBed.createComponent(TokensSection);
    http.expectOne('/api/v1/me/tokens').flush({ tokens: [t] });
    await f2.whenStable();
    f2.detectChanges();
    expect((f2.nativeElement as HTMLElement).textContent).not.toContain('katalog_pat_secret');
    expect((f2.nativeElement as HTMLElement).textContent).toContain('laptop git');
  });

  it('sends nothing for Unlink until the inline confirmation is clicked', async () => {
    const http = setup();
    TestBed.inject(Session).me.set({ ...me, identities: [{ id: 'i1', provider: 'dex', email: 'a@example.com' } as Me['identities'][number]] });
    const f = TestBed.createComponent(SecuritySection);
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
});
