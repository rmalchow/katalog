import { Component, signal } from '@angular/core';
import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Router, RouterOutlet, provideRouter } from '@angular/router';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { InstanceInfo } from '../../instance';
import type { Instance, Me } from '../../models';
import { Session } from '../../session';
import type { NavSection } from './nav';
import { Shell, type ShellLayout } from './shell';

@Component({ template: '<h1>Page</h1>' })
class Page {}

@Component({
  imports: [Shell, RouterOutlet],
  template: `
    <kt-shell brand="Katalog" [nav]="nav" [layout]="layout()">
      <a topbar href="/signin">Sign in</a>
      <router-outlet />
    </kt-shell>
  `,
})
class Host {
  readonly layout = signal<ShellLayout>('app');
  readonly nav: NavSection[] = [
    {
      label: 'Learn',
      entries: [
        { label: 'Katas', icon: 'search', link: '/katas', exact: true },
        { label: 'My katas', icon: 'my-katas', link: '/katas/mine' },
        { label: 'Approvals', icon: 'approvals', link: '/approvals', badge: '3', badgeLabel: 'waiting' },
        { label: 'Admin', icon: 'shield', href: 'https://admin.example.org' },
      ],
    },
  ];
}

describe('Shell', () => {
  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideRouter([
          { path: 'katas', component: Page },
          { path: 'katas/mine', component: Page },
          { path: 'approvals', component: Page },
        ]),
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

  it('shows the user menu and legal links from the session and instance', async () => {
    TestBed.inject(Session).me.set({ handle: 'bob' } as Me);
    TestBed.inject(InstanceInfo).instance.set({ legal: { imprint: '/imprint', privacy: '' } } as Instance);
    const { el } = await render();
    await until(() => el.querySelector('kt-user-menu [aria-label="Account menu"]'));
    expect(el.querySelector('kt-user-menu')?.textContent).toContain('@bob');
    expect(el.querySelector('[aria-label="Account menu"]')).not.toBeNull();
    expect(Array.from(el.querySelectorAll('footer a')).map((a) => a.textContent)).toEqual(['Imprint']);
    expect(el.querySelector('.top a[href="/signin"]')).not.toBeNull();
  });
});

/** The user menu is rendered in `@defer (on idle)`: wait until it is there. */
async function until(check: () => unknown): Promise<void> {
  for (let i = 0; i < 100 && !check(); i++) await new Promise((r) => setTimeout(r, 10));
}
