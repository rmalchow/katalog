import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Events, type AdminUser } from '@katalog/shared';
import { PendingCount } from './pending-count';

describe('PendingCount', () => {
  it('refreshes quietly on admin.users.changed and keeps the number on failure', async () => {
    const cbs: (() => unknown)[] = [];
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting(), { provide: Events, useValue: { on: (_t: string[], _m: unknown, f: () => unknown) => cbs.push(f) } }],
    });
    const pc = TestBed.inject(PendingCount);
    const http = TestBed.inject(HttpTestingController);
    const url = '/api/v1/admin/users?status=pending&limit=100';
    const users = (n: number) => ({ users: Array.from({ length: n }, (_, i) => ({ id: String(i) }) as AdminUser) });
    const run = async (respond: (r: ReturnType<typeof http.expectOne>) => void) => {
      const p = cbs[0]();
      await new Promise((r) => setTimeout(r));
      respond(http.expectOne(url));
      await p;
    };
    await run((r) => r.flush(users(3)));
    expect(pc.label()).toBe('3');
    await run((r) => r.flush(users(4)));
    expect(pc.label()).toBe('4');
    await run((r) => r.flush({}, { status: 500, statusText: 'x' }));
    expect(pc.label()).toBe('4');
  });
});
