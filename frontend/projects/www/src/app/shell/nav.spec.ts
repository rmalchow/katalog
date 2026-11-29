import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { Router, provideRouter } from '@angular/router';
import { InstanceInfo, Session, type Instance, type Me } from '@katalog/shared';
import { App } from '../app';
import { Nav } from './nav';
import { NotificationsService } from './notifications';

@Component({ template: '<h1>Page</h1>' })
class Stub {}

describe('www top bar', () => {
  const admin = 'https://www.katalog.acmealias.org/admin';

  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        provideRouter([
          { path: 'signin', data: { layout: 'auth' }, component: Stub },
          { path: '**', component: Stub },
        ]),
        provideHttpClient(),
        provideHttpClientTesting(),
      ],
    });
    TestBed.inject(InstanceInfo).instance.set({
      name: 'Katalog',
      passwordAuth: true,
      selfSignup: true,
      urls: { public: 'https://www.katalog.acmealias.org', admin },
    } as Instance);
  });
  afterEach(() => sessionStorage.removeItem('katalog.follow'));

  async function render(me: Me | null, url = '/bob/workspaces'): Promise<HTMLElement> {
    TestBed.inject(Session).me.set(me);
    const fixture = TestBed.createComponent(App);
    await TestBed.inject(Router).navigateByUrl(url);
    await fixture.whenStable();
    return fixture.nativeElement;
  }

  /** Opens the (deferred) user menu and returns its items' texts and hrefs. */
  async function openMenu(el: HTMLElement): Promise<HTMLElement[]> {
    await until(() => el.querySelector('kt-user-menu button'));
    el.querySelector<HTMLButtonElement>('kt-user-menu button')!.click();
    await until(() => document.querySelector('[role^="menuitem"]'));
    return [...document.querySelectorAll<HTMLElement>('[role^="menuitem"]')];
  }

  it('shows logo → /, search, Sign in and the theme button and no side nav when signed out', async () => {
    const el = await render(null, '/katas');
    expect(el.querySelector('header a.brand')?.getAttribute('href')).toBe('/');
    expect(el.querySelector('header a[href="/signin"]')?.textContent).toContain('Sign in');
    expect(el.querySelector('header a[href="/signup"]')).toBeNull();
    expect(el.querySelector('header a[href="/katas"]')).toBeNull();
    expect(el.querySelector('header kt-theme-button')).not.toBeNull();
    expect(el.querySelector('kt-user-menu')).toBeNull();
    expect(el.querySelector('nav[aria-label="Main"]')).toBeNull();
    expect(el.querySelector('kt-shell')?.classList).toContain('layout-public');
  });

  it('uses the auth layout from route data', async () => {
    const el = await render(null, '/signin');
    expect(el.querySelector('kt-shell')?.classList).toContain('layout-auth');
  });

  it('signed in: logo → /dashboard, inbox and avatar menu; no side nav, toggle, drawer or bar theme button', async () => {
    const el = await render({ handle: 'bob', role: 'user' } as Me);
    expect(el.querySelector('header a.brand')?.getAttribute('href')).toBe('/dashboard');
    expect(el.querySelector('header a[href="/bob/inbox"]')).not.toBeNull();
    expect(el.querySelector('nav')).toBeNull();
    expect(el.querySelector('#kt-sidenav, button[aria-controls="kt-sidenav"]')).toBeNull();
    expect(el.querySelector('kt-shell')?.classList).not.toContain('has-nav');
    expect(el.querySelector('header kt-theme-button')).toBeNull();
    await until(() => el.querySelector('kt-user-menu button[aria-label]'));
    expect(el.querySelector('kt-user-menu button')?.getAttribute('aria-label')).toBe('Account menu, @bob');
    expect(el.querySelector('kt-user-menu kt-avatar')).not.toBeNull();
    expect(el.textContent).not.toContain('Sign in');
    expect(el.querySelector('kt-shell')?.classList).toContain('layout-app');
  });

  for (const role of ['user', 'admin'] as const) {
    it(`offers exactly Profile, Account, ${role === 'admin' ? 'Admin, ' : ''}Follow your agent, the theme and Sign out to a ${role}`, async () => {
      const session = TestBed.inject(Session);
      const signOut = vi.spyOn(session, 'signOut').mockResolvedValue();
      const items = await openMenu(await render({ handle: 'bob', role } as Me));
      expect(items.map((i) => [i.textContent?.trim(), i.getAttribute('role'), i.getAttribute('href')])).toEqual([
        ['Profile', 'menuitem', '/bob'],
        ['Account', 'menuitem', '/bob/settings'],
        ...(role === 'admin' ? [['Admin', 'menuitem', '/admin']] : []),
        ['Follow your agent', 'menuitem', null],
        ['System', 'menuitemradio', null],
        ['Light', 'menuitemradio', null],
        ['Dark', 'menuitemradio', null],
        ['Sign out', 'menuitem', null],
      ]);
      items.at(-1)!.click();
      expect(signOut).toHaveBeenCalled();
    });
  }

  // follow-agent design.md Decisions 1, 9
  it('turns following on from the user menu: pill before the inbox, Stop following in the menu; the pill ✕ ends it', async () => {
    const el = await render({ handle: 'bob', role: 'user' } as Me);
    const items = await openMenu(el);
    items.find((i) => i.textContent?.trim() === 'Follow your agent')!.click();
    await until(() => el.querySelector('header kt-follow-pill'));
    const pill = el.querySelector<HTMLElement>('header kt-follow-pill')!;
    expect(pill.getAttribute('role')).toBe('status');
    expect(pill.compareDocumentPosition(el.querySelector('header a.inbox')!) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
    expect(sessionStorage.getItem('katalog.follow')).toBe('1');
    expect(TestBed.inject(Nav).userMenu().map((i) => i.label)).toContain('Stop following your agent');
    pill.querySelector<HTMLButtonElement>('button[aria-label="Stop following your agent"]')!.click();
    await until(() => !el.querySelector('header kt-follow-pill'));
    expect(el.querySelector('header kt-follow-pill')).toBeNull();
    expect(sessionStorage.getItem('katalog.follow')).toBeNull();
    expect(TestBed.inject(Nav).userMenu().map((i) => i.label)).toContain('Follow your agent');
  });

  const topInbox = (el: HTMLElement) => el.querySelector<HTMLElement>('header a[href="/alice/inbox"]')!;

  it('shows a gray 0 on the top-bar inbox icon, then the unread count in red', async () => {
    const http = TestBed.inject(HttpTestingController);
    const el = await render({ handle: 'alice', role: 'user' } as Me);
    expect(topInbox(el).getAttribute('aria-label')).toBe('Inbox, no unread');
    expect(topInbox(el).querySelector('.badge')?.textContent?.trim()).toBe('0');
    expect(topInbox(el).querySelector('.badge')?.classList).toContain('muted');
    http.expectOne((r) => r.url === '/api/v1/me/notifications').flush({ items: [], unread: 3, next: null });
    TestBed.inject(NotificationsService).set(3);
    TestBed.tick();
    await until(() => topInbox(el).getAttribute('aria-label') === 'Inbox, 3 unread');
    expect(topInbox(el).getAttribute('aria-label')).toBe('Inbox, 3 unread');
    expect(topInbox(el).querySelector('.badge')?.textContent?.trim()).toBe('3');
    expect(topInbox(el).querySelector('.badge')?.classList).not.toContain('muted');
  });

  it('has no inbox icon when signed out', async () => {
    const el = await render(null);
    expect(el.querySelector('header a.inbox')).toBeNull();
  });

  it('keeps the user menu free of the count (the top-bar icon shows it)', async () => {
    const http = TestBed.inject(HttpTestingController);
    const el = await render({ handle: 'alice', role: 'user' } as Me);
    http.expectOne((r) => r.url === '/api/v1/me/notifications').flush({ items: [], unread: 3, next: null });
    await until(() => el.querySelector('kt-user-menu button'));
    TestBed.tick();
    expect(el.querySelector('kt-user-menu button')?.getAttribute('aria-label')).toBe('Account menu, @alice');
    expect(el.querySelector('kt-user-menu')?.textContent).not.toContain('3');
    expect(TestBed.inject(Nav).userMenu().find((i) => i.link === '/alice/inbox')).toBeUndefined();
  });
});

/** The user menu is rendered in `@defer (on idle)`: wait until it is there. */
/** Waits for `check` to hold, up to 4 s; fails loudly instead of returning silently. */
async function until(check: () => unknown, ms = 4_000): Promise<void> {
  const end = Date.now() + ms;
  while (!check()) {
    if (Date.now() > end) throw new Error('until: condition not met within ' + ms + ' ms');
    await new Promise((r) => setTimeout(r, 10));
  }
}
