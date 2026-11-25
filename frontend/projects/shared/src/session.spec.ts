import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { ActivatedRouteSnapshot, Router, RouterStateSnapshot, UrlTree, provideRouter } from '@angular/router';
import type { Me } from './models';
import { Session, authGuard } from './session';

describe('Session and authGuard', () => {
  let session: Session;

  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting(), provideRouter([])] });
    session = TestBed.inject(Session);
  });

  const guard = (url: string) =>
    TestBed.runInInjectionContext(() => authGuard({} as ActivatedRouteSnapshot, { url } as RouterStateSnapshot));

  it('redirects a signed-out visitor to /signin with returnTo', async () => {
    session.me.set(null);
    const result = await guard('/dashboard');
    expect(result).toBeInstanceOf(UrlTree);
    expect(TestBed.inject(Router).serializeUrl(result as UrlTree)).toBe('/signin?returnTo=%2Fdashboard');
  });

  it('lets a signed-in visitor pass', async () => {
    session.me.set({ handle: 'alice' } as Me);
    expect(await guard('/dashboard')).toBe(true);
  });

  it('treats 401 on load as signed out', async () => {
    const http = TestBed.inject(HttpTestingController);
    const p = session.load();
    http.expectOne('/api/v1/me').flush({ error: { code: 'unauthorized', message: 'x' } }, { status: 401, statusText: 'Unauthorized' });
    await p;
    expect(session.me()).toBeNull();
  });
});
