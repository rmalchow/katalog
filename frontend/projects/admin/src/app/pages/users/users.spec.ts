import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { provideRouter } from '@angular/router';
import type { AdminUser } from '@katalog/shared';
import { Events } from '@katalog/shared';
import { UsersPage } from './users';

describe('UsersPage', () => {
  it('forwards q and status from the URL to the api', async () => {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    const fixture = TestBed.createComponent(UsersPage);
    fixture.componentRef.setInput('q', 'ali');
    fixture.componentRef.setInput('status', 'pending');
    await fixture.whenStable();
    const req = TestBed.inject(HttpTestingController).expectOne((r) => r.url === '/api/v1/admin/users');
    expect(req.request.params.get('q')).toBe('ali');
    expect(req.request.params.get('status')).toBe('pending');
    req.flush({ users: [] });
  });

  it('on admin.users.changed re-requests with q, status and a limit covering the shown rows', async () => {
    const cbs: (() => unknown)[] = [];
    TestBed.configureTestingModule({
      providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting(), { provide: Events, useValue: { on: (_t: string[], _m: unknown, f: () => unknown) => cbs.push(f) } }],
    });
    const fixture = TestBed.createComponent(UsersPage);
    fixture.componentRef.setInput('q', 'a');
    fixture.componentRef.setInput('status', 'pending');
    const http = TestBed.inject(HttpTestingController);
    await fixture.whenStable();
    const rows = (n: number) => ({ users: Array.from({ length: n }, (_, i) => ({ id: String(i), handle: 'u' + i, providers: [] }) as unknown as AdminUser) });
    http.expectOne((r) => r.url === '/api/v1/admin/users').flush(rows(50));
    await new Promise((r) => setTimeout(r));
    await fixture.whenStable();
    // load more: 50 -> 70 shown
    (fixture.nativeElement as HTMLElement).querySelector<HTMLButtonElement>('kt-more button')!.click();
    http.expectOne((r) => r.params.get('after') === '49').flush(rows(20));
    await new Promise((r) => setTimeout(r));
    const p = cbs.at(-1)!();
    const req = http.expectOne((r) => r.url === '/api/v1/admin/users');
    expect(req.request.params.get('limit')).toBe('70');
    expect(req.request.params.get('q')).toBe('a');
    expect(req.request.params.get('status')).toBe('pending');
    expect(req.request.params.has('after')).toBe(false);
    req.flush({}, { status: 500, statusText: 'x' });
    await p;
    await fixture.whenStable();
    expect((fixture.nativeElement as HTMLElement).querySelectorAll('li').length).toBe(70);
    expect((fixture.nativeElement as HTMLElement).querySelector('[role=alert]')).toBeNull();
  });
});
