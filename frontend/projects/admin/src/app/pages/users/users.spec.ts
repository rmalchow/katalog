import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { Router, provideRouter } from '@angular/router';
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
    expect([req.request.params.get('offset'), req.request.params.get('limit')]).toEqual(['0', '10']);
    req.flush({ users: [], total: 0 });
  });

  it('forwards role and shows email verification, counts, last seen and joined per user', async () => {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    const fixture = TestBed.createComponent(UsersPage);
    fixture.componentRef.setInput('role', 'admin');
    await fixture.whenStable();
    const req = TestBed.inject(HttpTestingController).expectOne((r) => r.url === '/api/v1/admin/users');
    expect(req.request.params.get('role')).toBe('admin');
    const base = { providers: [], hasPassword: true, role: 'admin', status: 'active', createdAt: '2026-11-01T10:00:00Z' };
    req.flush({
      users: [
        { ...base, id: '1', handle: 'ops', displayName: 'Ops', email: 'ops@example.com', emailVerified: true, katas: 3, attempts: 12, lastSeenAt: '2026-11-28T09:00:00Z' },
        { ...base, id: '2', handle: 'quiet', displayName: '', email: 'q@example.com', emailVerified: false, katas: 0, attempts: 0, lastSeenAt: null },
      ],
    });
    await new Promise((r) => setTimeout(r));
    await fixture.whenStable();
    const rows = [...(fixture.nativeElement as HTMLElement).querySelectorAll('li')];
    const cell = (li: Element, label: string) => li.querySelector(`[data-label="${label}"]`);
    expect(rows[0].textContent).toContain('@ops');
    expect(rows[0].textContent).toContain('Ops');
    expect(cell(rows[0], 'Email')?.querySelector('[aria-label="verified"]')).not.toBeNull();
    expect(cell(rows[1], 'Email')?.querySelector('[aria-label="not verified"]')).not.toBeNull();
    expect(cell(rows[0], 'Katas')?.textContent?.trim()).toBe('3');
    expect(cell(rows[0], 'Attempts')?.textContent?.trim()).toBe('12');
    expect(cell(rows[0], 'Last seen')?.querySelector('time')).not.toBeNull();
    expect(cell(rows[1], 'Last seen')?.textContent?.trim()).toBe('—');
    expect(cell(rows[0], 'Joined')?.textContent).toMatch(/2026|Nov/);
  });

  it('pages by offset: 1–10 of 12, Next page navigates to page 2, which sends offset=10&limit=10', async () => {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    const fixture = TestBed.createComponent(UsersPage);
    fixture.componentRef.setInput('status', 'pending');
    const http = TestBed.inject(HttpTestingController);
    await fixture.whenStable();
    const el = fixture.nativeElement as HTMLElement;
    const rows = (from: number, n: number) => Array.from({ length: n }, (_, i) => ({ id: String(from + i), handle: 'u' + (from + i), providers: [] }) as unknown as AdminUser);
    http.expectOne((r) => r.url === '/api/v1/admin/users').flush({ users: rows(0, 10), total: 12 });
    await new Promise((r) => setTimeout(r));
    await fixture.whenStable();
    expect(el.querySelector('kt-pager .range')?.textContent).toContain('Showing 1–10 of 12');
    const nav = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    el.querySelector<HTMLButtonElement>('button[aria-label="Next page"]')!.click();
    expect(nav).toHaveBeenCalledWith(['/users'], { queryParams: { status: 'pending', page: 2 }, replaceUrl: false });

    fixture.componentRef.setInput('page', '2'); // the router binds the new URL
    await fixture.whenStable();
    const req = http.expectOne((r) => r.url === '/api/v1/admin/users');
    expect([req.request.params.get('status'), req.request.params.get('offset'), req.request.params.get('limit')]).toEqual(['pending', '10', '10']);
    req.flush({ users: rows(10, 2), total: 12 });
    await new Promise((r) => setTimeout(r));
    await fixture.whenStable();
    expect(el.querySelectorAll('li').length).toBe(2);
    expect(el.querySelector('kt-pager .range')?.textContent).toContain('Showing 11–12 of 12');
  });

  it('opens ?page=2&size=20 with one request of offset 20, limit 20', async () => {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    const fixture = TestBed.createComponent(UsersPage);
    fixture.componentRef.setInput('page', '2');
    fixture.componentRef.setInput('size', '20');
    await fixture.whenStable();
    const req = TestBed.inject(HttpTestingController).expectOne((r) => r.url === '/api/v1/admin/users');
    expect([req.request.params.get('offset'), req.request.params.get('limit')]).toEqual(['20', '20']);
  });

  it('on admin.users.changed re-requests the page shown with q and status, keeps the rows on failure', async () => {
    const cbs: (() => unknown)[] = [];
    TestBed.configureTestingModule({
      providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting(), { provide: Events, useValue: { on: (_t: string[], _m: unknown, f: () => unknown) => cbs.push(f) } }],
    });
    const fixture = TestBed.createComponent(UsersPage);
    fixture.componentRef.setInput('q', 'a');
    fixture.componentRef.setInput('status', 'pending');
    fixture.componentRef.setInput('page', '2');
    const http = TestBed.inject(HttpTestingController);
    await fixture.whenStable();
    const rows = (n: number) => ({ users: Array.from({ length: n }, (_, i) => ({ id: String(i), handle: 'u' + i, providers: [] }) as unknown as AdminUser), total: 20 });
    http.expectOne((r) => r.url === '/api/v1/admin/users').flush(rows(10));
    await new Promise((r) => setTimeout(r));
    await fixture.whenStable();
    const p = cbs.at(-1)!();
    const req = http.expectOne((r) => r.url === '/api/v1/admin/users');
    expect(req.request.params.get('offset')).toBe('10');
    expect(req.request.params.get('limit')).toBe('10');
    expect(req.request.params.get('q')).toBe('a');
    expect(req.request.params.get('status')).toBe('pending');
    expect(req.request.params.has('after')).toBe(false);
    req.flush({}, { status: 500, statusText: 'x' });
    await p;
    await fixture.whenStable();
    expect((fixture.nativeElement as HTMLElement).querySelectorAll('li').length).toBe(10);
    expect((fixture.nativeElement as HTMLElement).querySelector('[role=alert]')).toBeNull();
  });
});
