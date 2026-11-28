import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { Router, provideRouter, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { Session, type Me } from '@katalog/shared';
import { App } from './app';
import { routes } from './app.routes';

describe('routes', () => {
  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideRouter(routes, withComponentInputBinding()), provideHttpClient(), provideHttpClientTesting()],
    });
    TestBed.inject(Session).me.set(null);
  });

  it('renders not-found for an unknown path', async () => {
    const harness = await RouterTestingHarness.create('/no/such/page');
    expect(harness.routeNativeElement?.querySelector('h1')?.textContent).toContain('Page not found');
  });

  it('serves /_kit before the :handle route', async () => {
    const harness = await RouterTestingHarness.create('/_kit');
    expect(harness.routeNativeElement?.querySelector('h1')?.textContent).toContain('Kit');
  });

  it('puts the skip link first', async () => {
    const fixture = TestBed.createComponent(App);
    await TestBed.inject(Router).navigateByUrl('/no/such/page');
    await fixture.whenStable();
    const first = fixture.nativeElement.querySelector('a[href], button, input, select, textarea, [tabindex]:not([tabindex="-1"])');
    expect(first?.textContent).toContain('Skip to content');
  });

  it('hides the top-bar Sign in link on /signin itself', async () => {
    const fixture = TestBed.createComponent(App);
    const router = TestBed.inject(Router);
    const signin = () => fixture.nativeElement.querySelector('.top a[href="/signin"]');
    await router.navigateByUrl('/katas');
    await fixture.whenStable();
    expect(signin()).not.toBeNull();
    await router.navigateByUrl('/signin?returnTo=%2F');
    await fixture.whenStable();
    expect(signin()).toBeNull();
  });

  it('links "AI on this instance" to /legal/ai in the footer, beside "Logo credits"', async () => {
    const fixture = TestBed.createComponent(App);
    await TestBed.inject(Router).navigateByUrl('/katas');
    await fixture.whenStable();
    const links = [...fixture.nativeElement.querySelectorAll('footer a')].map((a: Element) => [a.textContent?.trim(), a.getAttribute('href')]);
    expect(links).toContainEqual(['AI on this instance', '/legal/ai']);
    expect(links.findIndex((l) => l[1] === '/legal/ai')).toBe(links.findIndex((l) => l[1] === '/legal/logos') + 1);
  });

  it('serves /legal/ai before the :handle route', async () => {
    const harness = await RouterTestingHarness.create('/legal/ai');
    expect(harness.routeNativeElement?.querySelector('h1')?.textContent).toContain('AI on this instance');
  });

  it('redirects /attempts to /katas/attempts keeping the query; /attempts/<id> stays the attempt page', async () => {
    TestBed.inject(Session).me.set({ handle: 'bob' } as Me);
    const harness = await RouterTestingHarness.create();
    const router = TestBed.inject(Router);
    await harness.navigateByUrl('/attempts?state=open&page=2');
    expect(router.url).toBe('/katas/attempts?state=open&page=2');
    await harness.navigateByUrl('/attempts/0193');
    expect(router.url).toBe('/attempts/0193');
    expect(harness.routeNativeElement?.querySelector('kt-katas-layout')).toBeNull();
  });

  // profile-hub design.md Decision 8, every row of the table.
  const moved: [string, string][] = [
    ['/account?x=1', '/bob/settings/profile?x=1'],
    ['/account/profile?x=1', '/bob/settings/profile?x=1'],
    ['/account/security?x=1', '/bob/settings/security?x=1'],
    ['/account/tokens?x=1', '/bob/settings/tokens?x=1'],
    ['/account/applications?x=1', '/bob/settings/applications?x=1'],
    ['/account/notifications?x=1', '/bob/settings/notifications?x=1'],
    ['/account/inbox?filter=unread', '/bob/inbox?filter=unread'],
    ['/account/inbox/0193?filter=unread', '/bob/inbox/0193?filter=unread'],
    ['/workspaces?x=1', '/bob/workspaces?x=1'],
    ['/workspaces/new?persona=katalog%2Fsocratic-questioner', '/bob/workspaces/new?persona=katalog%2Fsocratic-questioner'],
    ['/workspaces/0193?x=1', '/bob/workspaces/0193?x=1'],
  ];
  for (const [from, to] of moved) {
    it(`redirects ${from} to ${to} when signed in, and to sign-in when signed out`, async () => {
      const harness = await RouterTestingHarness.create();
      const router = TestBed.inject(Router);
      await harness.navigateByUrl(from);
      expect(router.url).toBe(`/signin?returnTo=${encodeURIComponent(from)}`);
      TestBed.inject(Session).me.set({ handle: 'bob' } as Me);
      await harness.navigateByUrl(from);
      expect(router.url).toBe(to);
    });
  }
});
