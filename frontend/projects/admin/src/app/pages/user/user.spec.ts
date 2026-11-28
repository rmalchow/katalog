import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { Title } from '@angular/platform-browser';
import { provideRouter } from '@angular/router';
import type { AdminUser } from '@katalog/shared';
import { UserPage } from './user';

const user = (o: Partial<AdminUser>): AdminUser =>
  ({ id: 'u1', handle: 'carol', email: 'c@x.org', emailVerified: true, displayName: '', role: 'admin', status: 'active', providers: [], hasPassword: true, createdAt: '2026-11-24T10:00:00Z', lastSeenAt: null, katas: 0, attempts: 0, ...o });
const tick = async (f: { whenStable(): Promise<unknown> }) => {
  await new Promise((r) => setTimeout(r));
  await f.whenStable();
};

describe('UserPage', () => {
  async function render(u: AdminUser) {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    const fixture = TestBed.createComponent(UserPage);
    fixture.componentRef.setInput('id', u.id);
    await fixture.whenStable();
    const http = TestBed.inject(HttpTestingController);
    http.expectOne('/api/v1/admin/users/u1').flush(u);
    await tick(fixture);
    return { fixture, http, el: fixture.nativeElement as HTMLElement };
  }
  const button = (el: HTMLElement, text: string) =>
    [...el.querySelectorAll('button')].find((b) => b.textContent?.includes(text))!;

  it('explains last_admin', async () => {
    const { fixture, http, el } = await render(user({}));
    const select = el.querySelector('select')!;
    select.value = 'user';
    select.dispatchEvent(new Event('change'));
    await tick(fixture);
    button(el, 'Save role').click();
    http.expectOne({ method: 'PATCH', url: '/api/v1/admin/users/u1' }).flush(
      { error: { code: 'last_admin', message: 'x' } },
      { status: 409, statusText: 'Conflict' },
    );
    await tick(fixture);
    expect(el.textContent).toContain('only active admin');
  });

  it('sends nothing on reject until the second click', async () => {
    const { fixture, http, el } = await render(user({ status: 'pending' }));
    button(el, 'Reject').click();
    await tick(fixture);
    http.expectNone(() => true);
    await new Promise((r) => setTimeout(r, 450));
    button(el, 'Reject and delete account').click();
    http.expectOne({ method: 'POST', url: '/api/v1/admin/users/u1/reject' }).flush(null, { status: 204, statusText: 'No Content' });
  });

  it('titles a 404 "Not found · Katalog admin"', async () => {
    TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
    const fixture = TestBed.createComponent(UserPage);
    fixture.componentRef.setInput('id', 'u1');
    await fixture.whenStable();
    TestBed.inject(HttpTestingController)
      .expectOne('/api/v1/admin/users/u1')
      .flush({ error: { code: 'not_found', message: 'no such user' } }, { status: 404, statusText: 'Not Found' });
    await tick(fixture);
    expect(TestBed.inject(Title).getTitle()).toBe('Not found · Katalog admin');
  });
});
