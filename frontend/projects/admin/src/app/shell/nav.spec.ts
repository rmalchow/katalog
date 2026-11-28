import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { Title } from '@angular/platform-browser';
import { Router, TitleStrategy, provideRouter } from '@angular/router';
import { InstanceInfo, Session, type AdminUser, type Me } from '@katalog/shared';
import { App } from '../app';
import { routes } from '../app.routes';
import { PageTitle } from '../title-strategy';

const publicLinks = (el: HTMLElement) => [...el.querySelectorAll('a')].filter((a) => a.textContent?.includes('Public site'));

describe('admin shell', () => {
  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideRouter(routes), provideHttpClient(), provideHttpClientTesting(), { provide: TitleStrategy, useExisting: PageTitle }],
    });
    TestBed.inject(InstanceInfo).instance.set({ name: 'Acme', urls: { public: 'https://www.example.org', admin: 'https://www.example.org/admin' } } as never);
  });

  async function render(me: Me, url: string) {
    TestBed.inject(Session).me.set(me);
    const fixture = TestBed.createComponent(App);
    const http = TestBed.inject(HttpTestingController);
    await TestBed.inject(Router).navigateByUrl(url);
    await fixture.whenStable();
    return { fixture, http, el: fixture.nativeElement as HTMLElement };
  }

  it('lists the entries with the pending count and its sr-only "waiting"', async () => {
    const { fixture, http, el } = await render({ handle: 'ops', role: 'admin' } as Me, '/forbidden');
    http
      .expectOne('/api/v1/admin/users?status=pending&limit=100')
      .flush({ users: Array.from({ length: 3 }, (_, i) => ({ id: String(i) }) as AdminUser) });
    await new Promise((r) => setTimeout(r));
    await fixture.whenStable();
    // /forbidden is the auth layout: no side nav. Switch to an app page for the entries.
    expect(el.querySelector('nav a[href="/users"]')).toBeNull();
    TestBed.inject(Router).resetConfig([{ path: 'x', children: [] }]);
    await TestBed.inject(Router).navigateByUrl('/x');
    await fixture.whenStable();
    const approvals = el.querySelector('a[href="/approvals"]');
    expect(approvals?.textContent).toContain('3');
    expect(approvals?.querySelector('.visually-hidden')?.textContent).toContain('waiting');
    for (const l of ['/users', '/personas', '/agents', '/repositories', '/settings', '/ai', '/oidc'])
      expect(el.querySelector(`a[href="${l}"]`)).not.toBeNull();
    // ai-provider: the Instance group lists Settings, AI, OIDC providers in that order.
    const instance = [...el.querySelectorAll('a[href="/settings"], a[href="/ai"], a[href="/oidc"]')].map((a) => a.textContent?.trim());
    expect(instance).toEqual(['Settings', 'AI', 'OIDC providers']);
  });

  it('links to the public site on its own origin, not to urls.public', async () => {
    const { http, el } = await render({ handle: 'ops', role: 'admin' } as Me, '/forbidden');
    http.match('/api/v1/admin/users?status=pending&limit=100').forEach((r) => r.flush({ users: [] }));
    expect(publicLinks(el).map((a) => a.getAttribute('href'))).toEqual(['/']);
  });

  it('offers Public profile, the theme choices and Sign out in the user menu; no theme button in the bar', async () => {
    const { http, el } = await render({ handle: 'ops', role: 'admin' } as Me, '/forbidden');
    http.match('/api/v1/admin/users?status=pending&limit=100').forEach((r) => r.flush({ users: [] }));
    expect(el.querySelector('kt-theme-button')).toBeNull();
    for (let i = 0; i < 100 && !el.querySelector('kt-user-menu button'); i++) await new Promise((r) => setTimeout(r, 10));
    el.querySelector<HTMLButtonElement>('kt-user-menu button')!.click();
    for (let i = 0; i < 100 && !document.querySelector('[role^="menuitem"]'); i++) await new Promise((r) => setTimeout(r, 10));
    const items = [...document.querySelectorAll('[role^="menuitem"]')].map((i) => [i.textContent?.trim(), i.getAttribute('role')]);
    expect(items).toEqual([
      ['Public profile', 'menuitem'], ['System', 'menuitemradio'], ['Light', 'menuitemradio'], ['Dark', 'menuitemradio'], ['Sign out', 'menuitem'],
    ]);
  });

  it('shows no side nav and calls no admin endpoint for a non-admin', async () => {
    const { http, el } = await render({ handle: 'bob', role: 'user' } as Me, '/forbidden');
    http.expectNone(() => true);
    expect(el.querySelector('a[href="/users"]')).toBeNull();
  });

  it('/forbidden: an h1, one public-site link, and the admin title suffix', async () => {
    const { el } = await render({ handle: 'bob', role: 'user' } as Me, '/forbidden');
    expect(el.querySelector('main h1, h1')?.textContent).toContain('Not an admin');
    expect(publicLinks(el).length).toBe(1);
    expect(TestBed.inject(Title).getTitle()).toBe('Not an admin · Katalog admin');
  });

  it('titles an unknown path "Not found · Katalog admin"', async () => {
    const { http } = await render({ handle: 'ops', role: 'admin' } as Me, '/nope');
    http.match(() => true).forEach((r) => r.flush({ users: [] }));
    expect(TestBed.inject(Title).getTitle()).toBe('Not found · Katalog admin');
  });
});
