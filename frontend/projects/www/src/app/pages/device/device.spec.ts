import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { ActivatedRouteSnapshot, Router, RouterStateSnapshot, UrlTree, provideRouter, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { Session, type Me } from '@katalog/shared';
import { routes } from '../../app.routes';
import { DevicePage } from './device';

const pending = {
  userCode: 'WDJB-MJHT',
  client: { clientId: 'katalog-cli', name: 'Katalog CLI', kind: 'builtin' },
  scopes: [{ scope: 'katalog', description: 'Use Katalog on your behalf.' }],
  resource: 'https://x/api',
  resourceName: 'Katalog API',
  requestedAt: new Date().toISOString(),
  expiresAt: new Date(Date.now() + 600_000).toISOString(),
  status: 'pending',
};

async function open(code = 'WDJB-MJHT') {
  TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
  TestBed.inject(Session).me.set({ handle: 'bob' } as Me);
  const http = TestBed.inject(HttpTestingController);
  const f = TestBed.createComponent(DevicePage);
  f.componentRef.setInput('user_code', code);
  f.detectChanges();
  return { http, f, el: f.nativeElement as HTMLElement };
}
const settle = async (f: { detectChanges(): void }) => {
  await new Promise((r) => setTimeout(r));
  f.detectChanges();
};

describe('DevicePage', () => {
  it('sends a signed-out visitor to /signin with returnTo', async () => {
    TestBed.configureTestingModule({ providers: [provideHttpClient(), provideHttpClientTesting(), provideRouter([])] });
    TestBed.inject(Session).me.set(null);
    const route = routes.find((r) => r.path === 'device')!;
    expect(route.canActivate).toBeTruthy();
    const r = await TestBed.runInInjectionContext(() =>
      (route.canActivate![0] as (a: ActivatedRouteSnapshot, s: RouterStateSnapshot) => Promise<UrlTree>)({} as ActivatedRouteSnapshot, {
        url: '/device?user_code=WDJB-MJHT',
      } as RouterStateSnapshot),
    );
    expect(TestBed.inject(Router).serializeUrl(r)).toBe('/signin?returnTo=%2Fdevice%3Fuser_code%3DWDJB-MJHT');
  });

  it('looks a prefilled code up and shows the request', async () => {
    const { http, f, el } = await open();
    http.expectOne('/api/v1/auth/device/WDJB-MJHT').flush(pending);
    await settle(f);
    for (const t of ['WDJB-MJHT', 'Katalog CLI', '@bob', 'Approve', 'Deny']) expect(el.textContent).toContain(t);
  });

  it('closes the card with one decision row: Deny left, Approve (primary) right', async () => {
    const { http, f, el } = await open();
    http.expectOne('/api/v1/auth/device/WDJB-MJHT').flush(pending);
    await settle(f);
    const row = el.querySelector('[data-testid=decision]')!;
    expect(row.classList).toContain('split');
    expect(row.parentElement?.lastElementChild).toBe(row);
    expect([...row.querySelectorAll('button')].map((b) => b.textContent?.trim())).toEqual(['Deny', 'Approve']);
  });

  it('takes the code from ?user_code= when routed', async () => {
    TestBed.configureTestingModule({
      providers: [provideRouter([{ path: 'device', component: DevicePage }], withComponentInputBinding()), provideHttpClient(), provideHttpClientTesting()],
    });
    TestBed.inject(Session).me.set({ handle: 'bob' } as Me);
    const harness = await RouterTestingHarness.create();
    await harness.navigateByUrl('/device?user_code=WDJB-MJHT');
    TestBed.inject(HttpTestingController).expectOne('/api/v1/auth/device/WDJB-MJHT').flush(pending);
    await new Promise((r) => setTimeout(r));
    harness.detectChanges();
    expect(harness.routeNativeElement?.textContent).toContain('Katalog CLI');
  });

  it('approve posts and says the terminal is logged in', async () => {
    const { http, f, el } = await open();
    http.expectOne('/api/v1/auth/device/WDJB-MJHT').flush(pending);
    await settle(f);
    [...el.querySelectorAll('button')].find((b) => b.textContent?.includes('Approve'))!.click();
    http.expectOne('/api/v1/auth/device/WDJB-MJHT/approve').flush(null, { status: 204, statusText: 'No Content' });
    await settle(f);
    expect(el.textContent).toContain('Your terminal is logged in');
    expect(el.querySelector('button')).toBeNull();
  });

  it('explains an expired code', async () => {
    const { http, f, el } = await open();
    http.expectOne('/api/v1/auth/device/WDJB-MJHT').flush({ error: { code: 'expired_user_code', message: 'x' } }, { status: 410, statusText: 'Gone' });
    await settle(f);
    expect(el.textContent).toContain('This code has expired. Run the command in your terminal again.');
  });

  it('offers no decision when framed', async () => {
    const top = vi.spyOn(window, 'top', 'get').mockReturnValue({} as Window & typeof globalThis);
    try {
      const { f, el } = await open();
      expect(el.textContent).toContain('Open this page directly in your browser.');
      expect(el.querySelector('button')).toBeNull();
      expect(f).toBeTruthy();
    } finally {
      top.mockRestore();
    }
  });
});
