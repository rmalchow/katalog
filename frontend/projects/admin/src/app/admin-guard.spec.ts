import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { Router, provideRouter, type ActivatedRouteSnapshot, type RouterStateSnapshot } from '@angular/router';
import { InstanceInfo, Session, type Instance, type Me } from '@katalog/shared';
import { PageLocation, adminGuard } from './admin-guard';

const pub = 'https://www.katalog.acmealias.org';
const admin = 'https://admin.katalog.acmealias.org';

function run(me: Me | null, adminUrl: string | null) {
  const location = { assign: vi.fn() };
  TestBed.configureTestingModule({
    providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting(), { provide: PageLocation, useValue: location }],
  });
  TestBed.inject(Session).me.set(me);
  TestBed.inject(InstanceInfo).instance.set({ name: 'K', urls: { public: pub, admin: adminUrl } } as Instance);
  const result = TestBed.runInInjectionContext(() =>
    adminGuard({} as ActivatedRouteSnapshot, { url: '/users?status=pending' } as RouterStateSnapshot),
  );
  const serialize = (r: unknown) => (typeof r === 'boolean' ? r : TestBed.inject(Router).serializeUrl(r as never));
  return { result: serialize(result), location };
}

describe('adminGuard', () => {
  afterEach(() => TestBed.inject(HttpTestingController).verify()); // no admin request in any case

  it('sends a signed-out visitor to the public sign-in with the full admin URL as returnTo', () => {
    const { result, location } = run(null, admin);
    expect(result).toBe(false);
    expect(location.assign).toHaveBeenCalledWith(
      `${pub}/signin?returnTo=${encodeURIComponent(admin + '/users?status=pending')}`,
    );
  });

  it('shows the configuration page when signed out and the admin URL is unset', () => {
    const { result, location } = run(null, null);
    expect(result).toBe('/not-configured');
    expect(location.assign).not.toHaveBeenCalled();
  });

  it('sends a non-admin to /forbidden', () => {
    expect(run({ handle: 'bob', role: 'user' } as Me, admin).result).toBe('/forbidden');
  });

  it('lets an admin through', () => {
    expect(run({ handle: 'ops', role: 'admin' } as Me, admin).result).toBe(true);
  });
});
