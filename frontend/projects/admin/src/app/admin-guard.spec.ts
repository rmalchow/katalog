import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { APP_BASE_HREF } from '@angular/common';
import { Router, provideRouter, type ActivatedRouteSnapshot, type RouterStateSnapshot } from '@angular/router';
import { Session, type Me } from '@katalog/shared';
import { PageLocation, adminGuard } from './admin-guard';

function run(me: Me | null) {
  const location = { assign: vi.fn() };
  TestBed.configureTestingModule({
    providers: [
      provideRouter([]), provideHttpClient(), provideHttpClientTesting(),
      { provide: PageLocation, useValue: location },
      // As in the build (angular.json baseHref): the app lives below /admin/.
      { provide: APP_BASE_HREF, useValue: '/admin/' },
    ],
  });
  TestBed.inject(Session).me.set(me);
  const result = TestBed.runInInjectionContext(() =>
    adminGuard({} as ActivatedRouteSnapshot, { url: '/users?status=pending' } as RouterStateSnapshot),
  );
  const serialize = (r: unknown) => (typeof r === 'boolean' ? r : TestBed.inject(Router).serializeUrl(r as never));
  return { result: serialize(result), location };
}

describe('adminGuard', () => {
  afterEach(() => TestBed.inject(HttpTestingController).verify()); // no admin request in any case

  it('sends a signed-out visitor to sign-in on this origin with the /admin path as returnTo', () => {
    const { result, location } = run(null);
    expect(result).toBe(false);
    expect(location.assign).toHaveBeenCalledWith(`/signin?returnTo=${encodeURIComponent('/admin/users?status=pending')}`);
  });

  it('sends a non-admin to /forbidden', () => {
    expect(run({ handle: 'bob', role: 'user' } as Me).result).toBe('/forbidden');
  });

  it('lets an admin through', () => {
    expect(run({ handle: 'ops', role: 'admin' } as Me).result).toBe(true);
  });
});
