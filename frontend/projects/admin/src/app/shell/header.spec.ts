import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { provideRouter } from '@angular/router';
import { Session, type AdminUser, type Me } from '@katalog/shared';
import { Header } from './header';

describe('admin Header', () => {
  beforeEach(() => {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
  });

  async function render(me: Me) {
    TestBed.inject(Session).me.set(me);
    const fixture = TestBed.createComponent(Header);
    await fixture.whenStable();
    return { fixture, http: TestBed.inject(HttpTestingController), el: fixture.nativeElement as HTMLElement };
  }

  it('shows the pending count, as 99+ above 99', async () => {
    const { fixture, http, el } = await render({ handle: 'ops', role: 'admin' } as Me);
    http
      .expectOne('/api/v1/admin/users?status=pending&limit=100')
      .flush({ users: Array.from({ length: 100 }, (_, i) => ({ id: String(i) }) as AdminUser) });
    await new Promise((r) => setTimeout(r));
    await fixture.whenStable();
    expect(el.querySelector('a[href="/approvals"]')?.textContent).toContain('99+');
  });

  it('shows no navigation and calls no admin endpoint for a non-admin', async () => {
    const { http, el } = await render({ handle: 'bob', role: 'user' } as Me);
    http.expectNone(() => true);
    expect(el.querySelector('nav')).toBeNull();
    expect(el.textContent).toContain('@bob');
  });
});
