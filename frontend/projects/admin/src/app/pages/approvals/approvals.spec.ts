import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { provideRouter } from '@angular/router';
import type { AdminUser } from '@katalog/shared';
import { Events } from '@katalog/shared';
import { ApprovalsPage } from './approvals';

const u = (id: string, handle: string) =>
  ({ id, handle, email: null, providers: ['dex'], createdAt: '2026-11-25T10:00:00Z' }) as AdminUser;

describe('ApprovalsPage', () => {
  it('removes an approved row and refreshes the count', async () => {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    const fixture = TestBed.createComponent(ApprovalsPage);
    const http = TestBed.inject(HttpTestingController);
    await fixture.whenStable();
    http.expectOne('/api/v1/admin/users?status=pending&limit=100').flush({ users: [u('1', 'carol'), u('2', 'dave')] });
    await new Promise((r) => setTimeout(r));
    await fixture.whenStable();
    const el: HTMLElement = fixture.nativeElement;
    expect(el.textContent).toContain('carol');
    [...el.querySelectorAll('button')].find((b) => b.textContent === 'Approve')!.click();
    http.expectOne({ method: 'POST', url: '/api/v1/admin/users/1/approve' }).flush(null, { status: 204, statusText: 'No Content' });
    await new Promise((r) => setTimeout(r));
    http.expectOne('/api/v1/admin/users?status=pending&limit=100').flush({ users: [u('2', 'dave')] });
    await new Promise((r) => setTimeout(r));
    await fixture.whenStable();
    expect(el.textContent).not.toContain('carol');
    expect(el.textContent).toContain('dave');
  });

  it('keeps the rows and shows the error inline when an approval fails', async () => {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    const fixture = TestBed.createComponent(ApprovalsPage);
    const http = TestBed.inject(HttpTestingController);
    await fixture.whenStable();
    http.expectOne('/api/v1/admin/users?status=pending&limit=100').flush({ users: [u('1', 'carol')] });
    await new Promise((r) => setTimeout(r));
    await fixture.whenStable();
    const el: HTMLElement = fixture.nativeElement;
    [...el.querySelectorAll('button')].find((b) => b.textContent === 'Approve')!.click();
    http
      .expectOne({ method: 'POST', url: '/api/v1/admin/users/1/approve' })
      .flush({ error: { code: 'internal', message: 'm' } }, { status: 500, statusText: 'Error' });
    await new Promise((r) => setTimeout(r));
    http.expectOne('/api/v1/admin/users?status=pending&limit=100').flush({ users: [u('1', 'carol')] });
    await new Promise((r) => setTimeout(r));
    await fixture.whenStable();
    expect(el.querySelector('[role=alert]')).toBeTruthy();
    expect(el.textContent).toContain('carol');
  });

  it('refreshes quietly when users change, and keeps rows on a failed refresh', async () => {
    const cbs: (() => unknown)[] = [];
    TestBed.configureTestingModule({
      providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting(), { provide: Events, useValue: { on: (_t: string[], _m: unknown, f: () => unknown) => cbs.push(f) } }],
    });
    const fixture = TestBed.createComponent(ApprovalsPage);
    const http = TestBed.inject(HttpTestingController);
    const url = '/api/v1/admin/users?status=pending&limit=100';
    await fixture.whenStable();
    http.expectOne(url).flush({ users: [u('1', 'carol')] });
    await new Promise((r) => setTimeout(r));
    const el: HTMLElement = fixture.nativeElement;
    const live = async (respond: (r: ReturnType<typeof http.expectOne>) => void) => {
      const p = cbs.at(-1)!();
      respond(http.expectOne(url));
      await p;
      await fixture.whenStable();
    };
    await live((r) => r.flush({ users: [u('1', 'carol'), u('2', 'dave')] })); // sign-up arrives
    expect(el.textContent).toContain('dave');
    await live((r) => r.flush({ users: [u('2', 'dave')] })); // another admin approved carol
    expect(el.textContent).not.toContain('carol');
    await live((r) => r.flush({}, { status: 500, statusText: 'x' }));
    expect(el.textContent).toContain('dave');
    expect(el.querySelector('[role=alert]')).toBeNull();
  });
});
