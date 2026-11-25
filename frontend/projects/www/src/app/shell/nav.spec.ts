import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { Router, provideRouter } from '@angular/router';
import { InstanceInfo, Session, type Instance, type Me } from '@katalog/shared';
import { App } from '../app';
import { Nav } from './nav';

@Component({ template: '<h1>Page</h1>' })
class Stub {}

describe('www navigation', () => {
  const admin = 'https://admin.katalog.acmealias.org';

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

  async function render(me: Me | null, url = '/workspaces'): Promise<HTMLElement> {
    TestBed.inject(Session).me.set(me);
    const fixture = TestBed.createComponent(App);
    await TestBed.inject(Router).navigateByUrl(url);
    await fixture.whenStable();
    return fixture.nativeElement;
  }

  const labels = (el: HTMLElement) =>
    [...el.querySelectorAll('nav[aria-label="Main"] a')].map((a) => a.querySelector('.label')?.textContent?.trim());

  it('offers Sign in and Sign up and no side nav when signed out', async () => {
    const el = await render(null);
    expect(el.querySelector('a[href="/signin"]')?.textContent).toContain('Sign in');
    expect(el.querySelector('a[href="/signup"]')?.textContent).toContain('Sign up');
    expect(el.querySelector('nav[aria-label="Main"]')).toBeNull();
    expect(el.querySelector('kt-shell')?.classList).toContain('layout-public');
  });

  it('uses the auth layout from route data', async () => {
    const el = await render(null, '/signin');
    expect(el.querySelector('kt-shell')?.classList).toContain('layout-auth');
  });

  it('lists the entries and the account menu when signed in', async () => {
    const el = await render({ handle: 'bob', role: 'user' } as Me);
    expect(labels(el)).toEqual(['Katas', 'Dashboard', 'Attempts', 'My katas', 'Workspaces', 'Profile', 'Account']);
    expect(el.querySelector('a[href="/bob"]')).not.toBeNull();
    await until(() => el.querySelector('[aria-label="Account menu"]'));
    expect(el.querySelector('[aria-label="Account menu"]')).not.toBeNull();
    expect(el.textContent).not.toContain('Sign in');
    expect(el.querySelector('kt-shell')?.classList).toContain('layout-app');
  });

  it('marks the current entry', async () => {
    const el = await render({ handle: 'bob', role: 'user' } as Me, '/workspaces');
    const current = [...el.querySelectorAll('nav[aria-label="Main"] a[aria-current="page"]')];
    expect(current.map((a) => a.textContent?.trim())).toEqual(['Workspaces']);
  });

  it('marks only My katas on /katas/mine', async () => {
    const el = await render({ handle: 'bob', role: 'user' } as Me, '/katas/mine');
    const current = [...el.querySelectorAll('nav[aria-label="Main"] a[aria-current="page"]')];
    expect(current.map((a) => a.textContent?.trim())).toEqual(['My katas']);
  });

  it('links Admin for admins', async () => {
    const el = await render({ handle: 'ops', role: 'admin' } as Me);
    expect(el.querySelector(`a[href="${admin}"]`)?.textContent).toContain('Admin');
  });

  it('has no Admin link for users', async () => {
    const el = await render({ handle: 'bob', role: 'user' } as Me);
    expect(el.querySelector(`a[href="${admin}"]`)).toBeNull();
  });

  it('offers Profile, Account and Sign out in the user menu', () => {
    const session = TestBed.inject(Session);
    session.me.set({ handle: 'bob' } as Me);
    const signOut = vi.spyOn(session, 'signOut').mockResolvedValue();
    const items = TestBed.inject(Nav).userMenu();
    expect(items.map((i) => [i.label, i.link])).toEqual([['Profile', '/bob'], ['Account', '/account'], ['Sign out', undefined]]);
    items[2].run?.();
    expect(signOut).toHaveBeenCalled();
  });
});

/** The user menu is rendered in `@defer (on idle)`: wait until it is there. */
async function until(check: () => unknown): Promise<void> {
  for (let i = 0; i < 100 && !check(); i++) await new Promise((r) => setTimeout(r, 10));
}
