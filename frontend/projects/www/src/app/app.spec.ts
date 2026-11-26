import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { provideHttpClientTesting } from '@angular/common/http/testing';
import { Router, provideRouter, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { Session } from '@katalog/shared';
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
});
