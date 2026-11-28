import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter, withComponentInputBinding } from '@angular/router';
import { RouterTestingHarness } from '@angular/router/testing';
import { Events, Session, type Me, type LiveEvent, type Notification } from '@katalog/shared';
import { NotificationsService } from '../../../shell/notifications';
import { InboxDetail } from './detail';
import { ProfileInbox, InboxNone } from './inbox';

const note = (id: string, createdAt: string, read = false): Notification => ({
  id, type: 'attempt_started', createdAt, read,
  title: `@bob started an attempt ${id}`, text: 'Version v1.1.0.',
  link: { label: 'Open the attempt', href: `/attempts/${id}` }, links: [],
});
const n3 = note('0193e3', '2026-11-28T09:00:00Z');
const n2 = note('0193e2', '2026-11-28T08:00:00Z');
const n1 = note('0193e1', '2026-11-27T08:00:00Z', true);

type Sub = { types: readonly string[]; match: (e: LiveEvent) => boolean; refetch: () => unknown };

async function open(url: string) {
  const subs: Sub[] = [];
  TestBed.configureTestingModule({
    providers: [
      provideRouter(
        [{ path: 'alice/inbox', component: ProfileInbox, children: [{ path: '', component: InboxNone }, { path: ':id', component: InboxDetail }] }],
        withComponentInputBinding(),
      ),
      provideHttpClient(),
      provideHttpClientTesting(),
      { provide: Events, useValue: { on: (types: string[], match: Sub['match'], refetch: Sub['refetch']) => void subs.push({ types, match, refetch }) } },
    ],
  });
  TestBed.inject(Session).me.set({ handle: 'alice' } as Me);
  const http = TestBed.inject(HttpTestingController);
  const harness = await RouterTestingHarness.create(url);
  const settle = async () => {
    for (let i = 0; i < 3; i++) await new Promise((r) => setTimeout(r));
    await harness.fixture.whenStable();
  };
  const fire = (e: LiveEvent) => Promise.all(subs.filter((s) => s.types.includes(e.type) && s.match(e)).map((s) => s.refetch()));
  const list = (flush: { items: Notification[]; unread: number; next: string | null; total?: number }, state?: string) => {
    const req = http.expectOne((r) => r.url === '/api/v1/me/notifications' && r.method === 'GET' && r.params.get('limit') !== '1'); // not the badge's count request
    expect(req.request.params.get('state')).toBe(state ?? null);
    req.flush(flush);
  };
  return { http, harness, settle, fire, list, el: harness.routeNativeElement!.parentElement as HTMLElement, router: TestBed.inject(Router) };
}

describe('ProfileInbox', () => {
  it('opens a notification: address, text, link, PATCH read, mark gone', async () => {
    const { http, settle, list, el, router, harness } = await open('/alice/inbox');
    list({ items: [n3, n2, n1], unread: 2, next: null });
    await settle();
    expect(el.querySelectorAll('li.unread').length).toBe(2);
    expect(el.querySelector('kt-split > .split')?.getAttribute('data-narrow')).toBe('start');
    expect([...el.querySelectorAll('kt-split > .split > div > kt-section')].map((s) => s.querySelector('h2')?.textContent)).toEqual(['Inbox', 'Message']);
    el.querySelector<HTMLAnchorElement>(`a[href="/alice/inbox/${n3.id}"]`)!.click();
    await settle();
    expect(router.url).toBe(`/alice/inbox/${n3.id}`);
    const patch = http.expectOne(`/api/v1/me/notifications/${n3.id}`);
    expect(patch.request.method).toBe('PATCH');
    expect(patch.request.body).toEqual({ read: true });
    patch.flush({ unread: 1 });
    await settle();
    harness.detectChanges();
    expect(el.querySelector('kt-inbox-detail h3')?.textContent).toContain(n3.title);
    expect(el.querySelector('kt-inbox-detail a[href="/attempts/0193e3"]')?.textContent).toContain('Open the attempt');
    expect(el.querySelector('kt-inbox-detail')?.textContent).toContain('Mark unread');
    expect(el.querySelectorAll('li.unread').length).toBe(1);
    expect(TestBed.inject(NotificationsService).unread()).toBe(1);
    // Phone: only the detail shows, with its way back.
    expect(el.querySelector('kt-split > .split')?.getAttribute('data-narrow')).toBe('end');
    expect(el.querySelector('kt-inbox-detail a.back')?.getAttribute('href')).toBe('/alice/inbox');
  });

  it('fetches a linked notification not in the list', async () => {
    const { http, settle, list, el } = await open(`/alice/inbox/${n1.id}`);
    list({ items: [n3], unread: 1, next: 'x' });
    await settle();
    http.expectOne(`/api/v1/me/notifications/${n1.id}`).flush(n1);
    await settle();
    expect(el.querySelector('kt-inbox-detail h3')?.textContent).toContain(n1.title);
    http.expectNone((r) => r.method === 'PATCH'); // already read
  });

  it('keeps the unread filter in the address', async () => {
    const { settle, list, el, router } = await open('/alice/inbox');
    list({ items: [n3, n2, n1], unread: 2, next: null });
    await settle();
    [...el.querySelectorAll<HTMLButtonElement>('[role=radio]')].find((b) => b.textContent?.trim() === 'Unread')!.click();
    await settle();
    expect(router.url).toBe('/alice/inbox?state=unread');
    list({ items: [n3, n2], unread: 2, next: null }, 'unread');
  });

  it('marks all read up to the newest shown', async () => {
    const { http, settle, list, el } = await open('/alice/inbox');
    list({ items: [n3, n2, n1], unread: 2, next: null });
    await settle();
    [...el.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.includes('Mark all read'))!.click();
    const req = http.expectOne((r) => r.method === 'PATCH');
    expect(req.request.url).toBe('/api/v1/me/notifications');
    expect(req.request.body).toEqual({ read: true, until: n3.createdAt });
    req.flush({ unread: 0 });
    await settle();
    expect(el.querySelectorAll('li.unread').length).toBe(0);
  });

  it('pages by offset: 1–10 of 12, Next page goes to ?page=2 with offset=10&limit=10', async () => {
    const { http, settle, list, el, router } = await open('/alice/inbox');
    const ten = Array.from({ length: 10 }, (_, i) => note(`0193f${i}`, `2026-11-28T0${i}:30:00Z`));
    list({ items: ten, unread: 12, next: null, total: 12 });
    await settle();
    expect(el.querySelector('kt-pager .range')?.textContent).toContain('Showing 1–10 of 12');
    el.querySelector<HTMLButtonElement>('button[aria-label="Next page"]')!.click();
    await settle();
    expect(router.url).toBe('/alice/inbox?page=2');
    const req = http.expectOne((r) => r.url === '/api/v1/me/notifications' && r.method === 'GET' && r.params.get('limit') !== '1');
    expect([req.request.params.get('offset'), req.request.params.get('limit')]).toEqual(['10', '10']);
    expect(req.request.params.has('after')).toBe(false);
    req.flush({ items: [n2, n1], unread: 12, next: null, total: 12 });
    await settle();
    expect(el.querySelectorAll('li').length).toBe(2);
    expect(el.querySelector('kt-pager .range')?.textContent).toContain('Showing 11–12 of 12');
  });

  it('opens ?page=2&size=20 with one request of offset 20, limit 20', async () => {
    const { http } = await open('/alice/inbox?page=2&size=20');
    const req = http.expectOne((r) => r.url === '/api/v1/me/notifications' && r.method === 'GET' && r.params.get('limit') !== '1');
    expect([req.request.params.get('offset'), req.request.params.get('limit')]).toEqual(['20', '20']);
  });

  it('shows a new notification on top without a reload', async () => {
    const { http, settle, list, el, fire } = await open('/alice/inbox');
    list({ items: [n2, n1], unread: 1, next: null });
    await settle();
    const done = fire({ type: 'notification.created', notification: n3.id });
    // The page and the unread counter both refetch.
    for (const r of http.match((r) => r.url === '/api/v1/me/notifications')) r.flush({ items: r.request.params.get('limit') === '1' ? [n3] : [n3, n2, n1], unread: 2, next: null });
    await done;
    await settle();
    expect(el.querySelector('li')?.classList).toContain('unread');
    expect(el.querySelector('li')?.textContent).toContain(n3.title);
    expect(el.querySelector('kt-list [aria-busy]')).toBeNull();
  });

  it('says when there is nothing and links to the settings', async () => {
    const { settle, list, el } = await open('/alice/inbox');
    list({ items: [], unread: 0, next: null });
    await settle();
    expect(el.textContent).toContain('No notifications yet.');
    expect(el.querySelector('a[href="/alice/settings/notifications"]')).not.toBeNull();
  });
});
