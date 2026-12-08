import { Component, signal } from '@angular/core';
import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Router, RouterOutlet, provideRouter } from '@angular/router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { EVENT_SOURCE, Events, type EventSourceLike } from '../../events';
import { InstanceInfo } from '../../instance';
import type { Instance, Me } from '../../models';
import { Session } from '../../session';
import { Theme } from '../../theme';
import type { NavSection } from './nav';
import { Shell, type ShellLayout } from './shell';

@Component({ template: '<h1>Page</h1>' })
class Page {}

@Component({
  imports: [Shell, RouterOutlet],
  template: `
    <kt-shell brand="Katalog admin" [brandSub]="sub()" [nav]="nav()" [layout]="layout()" [footerLinks]="footerLinks()">
      <a topbar href="/signin">Sign in</a>
      <router-outlet />
    </kt-shell>
  `,
})
class Host {
  readonly layout = signal<ShellLayout>('app');
  readonly sub = signal<string | null>(null);
  readonly footerLinks = signal<{ label: string; link: string; external?: boolean }[]>([]);
  readonly nav = signal<NavSection[]>([
    {
      label: 'Learn',
      entries: [
        { label: 'Katas', icon: 'search', link: '/katas', exact: true },
        { label: 'My katas', icon: 'my-katas', link: '/katas/mine' },
        { label: 'Approvals', icon: 'approvals', link: '/approvals', badge: '3', badgeLabel: 'waiting' },
        { label: 'Admin', icon: 'shield', href: 'https://admin.example.org' },
      ],
    },
  ]);
}

describe('Shell', () => {
  let streams: string[];

  beforeEach(() => {
    streams = [];
    const source = (url: string): EventSourceLike => {
      streams.push(url);
      return { readyState: 0, onerror: null, addEventListener: () => undefined, close: () => undefined };
    };
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideRouter([
          { path: 'katas', component: Page },
          { path: 'katas/mine', component: Page },
          { path: 'approvals', component: Page },
        ]),
        { provide: EVENT_SOURCE, useValue: source },
      ],
    });
    TestBed.inject(Session).me.set(null);
  });
  afterEach(() => TestBed.resetTestingModule());

  async function render(url = '/katas/mine') {
    const fixture = TestBed.createComponent(Host);
    await TestBed.inject(Router).navigateByUrl(url);
    await fixture.whenStable();
    return { fixture, el: fixture.nativeElement as HTMLElement };
  }

  it('renders the nav entries and marks the current one', async () => {
    const { el } = await render('/katas/mine');
    const links = Array.from(el.querySelectorAll<HTMLAnchorElement>('nav[aria-label="Main"] a'));
    expect(links.map((a) => a.querySelector('.label')?.textContent)).toEqual(['Katas', 'My katas', 'Approvals', 'Admin']);
    expect(links.filter((a) => a.getAttribute('aria-current') === 'page').map((a) => a.querySelector('.label')?.textContent)).toEqual(['My katas']);
    const ul = el.querySelector('nav ul')!;
    expect(el.querySelector('#' + ul.getAttribute('aria-labelledby'))?.textContent).toBe('Learn');
    expect(links[3].getAttribute('href')).toBe('https://admin.example.org');
    expect(el.querySelector('.badge .visually-hidden')?.textContent?.trim()).toBe('waiting');
  });

  it('has no nav column for the public layout', async () => {
    const { fixture, el } = await render();
    fixture.componentInstance.layout.set('public');
    await fixture.whenStable();
    expect(el.querySelector('nav')).toBeNull();
    expect(el.querySelector('button[aria-controls]')).toBeNull();
  });

  it('renders nothing of a side nav without sections: no column, no toggle, no drawer', async () => {
    const { fixture, el } = await render();
    fixture.componentInstance.nav.set([]);
    await fixture.whenStable();
    expect(el.querySelector('nav')).toBeNull();
    expect(el.querySelector('#kt-sidenav, button[aria-controls="kt-sidenav"]')).toBeNull();
    expect(el.querySelector('kt-shell')?.classList).not.toContain('has-nav');
  });

  it('has the theme button in the bar only while signed out', async () => {
    const { el } = await render();
    expect(el.querySelector('.top kt-theme-button')).not.toBeNull();
    TestBed.inject(Session).me.set({ handle: 'bob' } as Me);
    TestBed.tick();
    expect(el.querySelector('kt-theme-button')).toBeNull();
  });

  // The menu overlay occasionally opens late under load (seen on the CI runner): retried rather than masked.
  it('signed in, offers the theme in the user menu as radio items and Sign out last', { retry: 2 }, async () => {
    const theme = TestBed.inject(Theme);
    theme.set('system');
    TestBed.inject(Session).me.set({ handle: 'bob' } as Me);
    const signOut = vi.spyOn(TestBed.inject(Session), 'signOut').mockResolvedValue();
    const { el, fixture } = await render();
    await until(() => el.querySelector('kt-user-menu button'));
    const open = async () => {
      el.querySelector<HTMLButtonElement>('kt-user-menu button')!.click();
      await fixture.whenStable();
      await until(() => document.querySelector('[role^="menuitem"]'));
      return [...document.querySelectorAll<HTMLElement>('[role^="menuitem"]')];
    };
    let items = await open();
    expect(items.map((i) => [i.textContent?.trim(), i.getAttribute('role'), i.getAttribute('aria-checked')])).toEqual([
      ['System', 'menuitemradio', 'true'],
      ['Light', 'menuitemradio', 'false'],
      ['Dark', 'menuitemradio', 'false'],
      ['Sign out', 'menuitem', null],
    ]);
    expect(document.querySelector('[role="group"][aria-label="Theme"]')?.querySelectorAll('[role="menuitemradio"]').length).toBe(3);
    items[2].click();
    await fixture.whenStable();
    expect(theme.choice()).toBe('dark');
    items = await open();
    expect(items.find((i) => i.getAttribute('aria-checked') === 'true')?.textContent?.trim()).toBe('Dark');
    items[3].click();
    expect(signOut).toHaveBeenCalled();
    theme.set('system');
  });

  it('flips aria-expanded on the toggle and closes on Escape', async () => {
    const { fixture, el } = await render();
    const toggle = el.querySelector<HTMLButtonElement>('button[aria-controls="kt-sidenav"]')!;
    expect(toggle.getAttribute('aria-expanded')).toBe('false');
    toggle.click();
    await fixture.whenStable();
    expect(toggle.getAttribute('aria-expanded')).toBe('true');
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }));
    await fixture.whenStable();
    expect(toggle.getAttribute('aria-expanded')).toBe('false');
  });

  it('puts the skip link first and lets it focus the heading', async () => {
    const { el } = await render();
    const first = el.querySelector('a[href], button');
    expect(first?.classList.contains('skip-link')).toBe(true);
    (first as HTMLAnchorElement).click();
    expect(document.activeElement?.textContent).toBe('Page');
  });

  it('keeps focus when the navigation carries state keepFocus', async () => {
    const { fixture, el } = await render('/katas');
    const router = TestBed.inject(Router);
    const probe = el.querySelector<HTMLAnchorElement>('.top a[href="/signin"]')!;
    probe.focus();
    await router.navigateByUrl('/approvals', { state: { keepFocus: true } });
    await fixture.whenStable();
    expect(document.activeElement).toBe(probe);
  });

  it('shows the sub-label only when the brand does not already say it', async () => {
    const { fixture, el } = await render();
    fixture.componentInstance.sub.set('Katalog');
    await fixture.whenStable();
    expect(el.querySelector('.top .sub')).toBeNull();
    fixture.componentInstance.sub.set('Acme School');
    await fixture.whenStable();
    expect(el.querySelector('.top .sub')?.textContent).toBe('Acme School');
  });

  it('moves focus to the heading when the path changes, not on a query-only change', async () => {
    const { fixture, el } = await render('/katas');
    const router = TestBed.inject(Router);
    const probe = el.querySelector<HTMLAnchorElement>('.top a[href="/signin"]')!;
    probe.focus();
    await router.navigateByUrl('/katas?q=go');
    await fixture.whenStable();
    expect(document.activeElement).toBe(probe);
    await router.navigateByUrl('/approvals');
    await fixture.whenStable();
    expect(document.activeElement?.textContent).toBe('Page');
  });

  it('shows the user menu and legal links from the session and instance', async () => {
    TestBed.inject(Session).me.set({ handle: 'bob' } as Me);
    TestBed.inject(InstanceInfo).instance.set({ legal: { imprint: '/imprint', privacy: '' } } as Instance);
    const { el } = await render();
    await until(() => el.querySelector('kt-user-menu [aria-label="Account menu, @bob"]'));
    expect(el.querySelector('kt-user-menu')?.textContent).toContain('@bob');
    expect(el.querySelector('kt-user-menu kt-avatar')).not.toBeNull();
    expect(Array.from(el.querySelectorAll('footer a')).map((a) => a.textContent)).toEqual(['Imprint']);
    expect(el.querySelector('.top a[href="/signin"]')).not.toBeNull();
  });

  it('renders the footer for footerLinks alone, and none without links', async () => {
    const { el, fixture } = await render();
    expect(el.querySelector('footer')).toBeNull();
    fixture.componentInstance.footerLinks.set([{ label: 'Logo credits', link: '/legal/logos' }]);
    fixture.detectChanges();
    expect(Array.from(el.querySelectorAll('footer a')).map((a) => a.textContent)).toEqual(['Logo credits']);
  });

  it('renders an external footer link as a plain href, outside the router', async () => {
    const { el, fixture } = await render();
    fixture.componentInstance.footerLinks.set([{ label: 'Documentation', link: '/docs/', external: true }, { label: 'Logo credits', link: '/legal/logos' }]);
    fixture.detectChanges();
    const links = Array.from(el.querySelectorAll<HTMLAnchorElement>('footer a'));
    expect(links.map((a) => [a.textContent, a.getAttribute('href')])).toEqual([['Documentation', '/docs/'], ['Logo credits', '/legal/logos']]);
  });

  it('opens the event stream at start for a signed-in user', async () => {
    TestBed.inject(Session).me.set({ handle: 'bob' } as Me);
    await render();
    expect(streams).toEqual(['/api/v1/events']);
  });

  it('opens no event stream for an anonymous visitor', async () => {
    await render();
    expect(streams).toEqual([]);
  });
});

describe('Shell connection hint', () => {
  afterEach(() => TestBed.resetTestingModule());

  it('shows the connection hint in the top bar while reconnecting', async () => {
    const reconnecting = signal(false);
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting(), provideRouter([]), { provide: Events, useValue: { reconnecting } }],
    });
    TestBed.inject(Session).me.set(null);
    const fixture = TestBed.createComponent(Host);
    await fixture.whenStable();
    const el = fixture.nativeElement as HTMLElement;
    expect(el.querySelector('kt-connection-hint')).toBeNull();
    reconnecting.set(true);
    await fixture.whenStable();
    const hint = el.querySelector('.top kt-connection-hint');
    expect(hint?.getAttribute('role')).toBe('status');
    expect(hint?.textContent).toContain('Reconnecting…');
    reconnecting.set(false);
    await fixture.whenStable();
    expect(el.querySelector('kt-connection-hint')).toBeNull();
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
