import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { Events, Session, type KataSummary, type LiveEvent, type Me } from '@katalog/shared';
import { MyKatasPage } from './my-katas';

const kata = (id: string, name: string, published: boolean): KataSummary => ({
  id, owner: 'alice', name, draft: !published, title: published ? 'Worker pool with channels' : '',
  latestVersion: published ? { version: 'v1.2.0', commit: '5c0ffee', publishedAt: '2026-11-20T00:00:00Z' } : null,
  ...(published ? { stats: { attemptsStarted: 12, attemptsPassed: 5, openReviewRequests: 0 } } : {}),
});
const katas = (from: number, n: number, prefix = 'd') => Array.from({ length: n }, (_, i) => kata(`k${1000 - from - i}`, `${prefix}-${from + i}`, false));
const listing = (r: { url: string }) => r.url === '/api/v1/katas';


type Sub = { types: readonly string[]; match: (e: LiveEvent) => boolean; refetch: () => unknown };
/** A stand-in for `Events`: `emit` runs the refetch of every subscription the event matches. */
function fakeEvents() {
  const subs: Sub[] = [];
  return {
    provider: { provide: Events, useValue: { on: (types: readonly string[], match: Sub['match'], refetch: Sub['refetch']) => void subs.push({ types, match, refetch }) } },
    emit: (e: LiveEvent) => Promise.all(subs.filter((s) => s.types.includes(e.type) && s.match(e)).map((s) => s.refetch())),
  };
}

// The api's Promise resolves after the flush; let it settle, then render.
async function settle(f: { whenStable(): Promise<unknown> }) {
  await new Promise((r) => setTimeout(r));
  await f.whenStable();
}

async function open(query: Record<string, string> = {}) {
  const ev = fakeEvents();
  TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting(), ev.provider] });
  TestBed.inject(Session).me.set({ handle: 'alice' } as Me);
  const fixture = TestBed.createComponent(MyKatasPage);
  for (const [k, v] of Object.entries(query)) fixture.componentRef.setInput(k, v);
  await fixture.whenStable();
  return { ev, fixture, http: TestBed.inject(HttpTestingController), el: fixture.nativeElement as HTMLElement };
}

describe('MyKatasPage', () => {
  it('Draft listed: links both, marks the draft, counts from the listing without a request per kata', async () => {
    const { fixture, http, el } = await open();
    const req = http.expectOne(listing);
    expect(req.request.params.get('owner')).toBe('alice');
    expect(req.request.params.get('limit')).toBe('10');
    expect(req.request.params.get('offset')).toBe('0');
    expect(req.request.params.has('after')).toBe(false);
    expect(req.request.params.has('sort')).toBe(false);
    req.flush({ katas: [kata('k2', 'go-worker-pool', true), kata('k1', 'rust-lifetimes', false)], total: 2, nextOffset: null });
    await settle(fixture);
    http.expectNone((r) => r.url.endsWith('/attempts'));

    const rows = [...el.querySelectorAll('li')];
    expect(rows.length).toBe(2);
    expect(rows[0].querySelector('a')?.getAttribute('href')).toBe('/katas/alice/go-worker-pool');
    expect(rows[0].textContent).toContain('12 started');
    expect(rows[0].textContent).toContain('5 passed');
    expect(rows[1].querySelector('a')?.getAttribute('href')).toBe('/katas/alice/rust-lifetimes');
    expect(rows[1].textContent).toContain('rust-lifetimes');
    expect(rows[1].querySelector('kt-badge')?.textContent).toContain('Draft');
    expect(el.textContent).toContain('katalog kata init my-kata');
    expect(el.querySelector('kt-pager .range')?.textContent).toContain('Showing 1–2 of 2');
    expect(el.querySelector('h1')).toBeNull(); // the Katas layout carries the heading
  });

  it('First page: 1–10 of 11; Next page navigates to page 2, which sends offset=10', async () => {
    const { fixture, http, el } = await open();
    http.expectOne(listing).flush({ katas: katas(0, 10), total: 11, nextOffset: 10 });
    await settle(fixture);
    expect(el.querySelector('kt-pager .range')?.textContent).toContain('Showing 1–10 of 11');
    const nav = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);

    el.querySelector<HTMLButtonElement>('button[aria-label="Next page"]')!.click();
    expect(nav).toHaveBeenCalledWith(['/katas/mine'], { queryParams: { page: 2 }, replaceUrl: false });
    fixture.componentRef.setInput('page', '2'); // the router binds the new URL
    await fixture.whenStable();
    const req = http.expectOne(listing);
    expect(req.request.params.get('offset')).toBe('10');
    expect(req.request.params.get('limit')).toBe('10');
    expect(req.request.params.has('after')).toBe(false);
    req.flush({ katas: [kata('k1', 'last', false)], total: 11, nextOffset: null });
    await settle(fixture);
    expect(el.querySelectorAll('li').length).toBe(1);
    expect(el.querySelector('kt-pager .range')?.textContent).toContain('Showing 11–11 of 11');
    expect(el.querySelector<HTMLButtonElement>('button[aria-label="Next page"]')!.disabled).toBe(true);
  });

  it('opens ?page=2&size=20 with one request', async () => {
    const { http } = await open({ page: '2', size: '20' });
    const req = http.expectOne(listing);
    expect(req.request.params.get('offset')).toBe('20');
    expect(req.request.params.get('limit')).toBe('20');
  });

  it('shows the empty state', async () => {
    const { fixture, http, el } = await open();
    http.expectOne(listing).flush({ katas: [] });
    await settle(fixture);
    expect(el.textContent).toContain('You have no katas yet');
    expect(el.querySelector('.kt-list-empty kt-illustration[data-name="empty"]')).toBeTruthy();
  });

  it('Draft published live: refetches the page shown quietly', async () => {
    const { ev, fixture, http, el } = await open({ page: '2' });
    http.expectOne(listing).flush({ katas: [kata('k1', 'last', false)], total: 11, nextOffset: null });
    await settle(fixture);

    const done = ev.emit({ type: 'kata.version.published', kata: 'alice/last' });
    const req = http.expectOne(listing);
    expect(req.request.params.get('offset')).toBe('10');
    expect(req.request.params.get('limit')).toBe('10');
    expect(el.textContent).not.toContain('Loading');
    req.flush({ katas: [kata('k1', 'last', true)], total: 11, nextOffset: null });
    await done;
    await settle(fixture);
    expect(el.querySelectorAll('li').length).toBe(1);
    expect(el.querySelector('li')?.textContent).toContain('v1.2.0');
  });

  it('a failed live refetch keeps the list and shows no error', async () => {
    const { ev, fixture, http, el } = await open();
    http.expectOne(listing).flush({ katas: [kata('k1', 'rust-lifetimes', false)] });
    await settle(fixture);
    const done = ev.emit({ type: 'kata.version.published' });
    http.expectOne(listing).flush('x', { status: 502, statusText: 'Bad Gateway' });
    await done;
    await settle(fixture);
    expect(el.querySelectorAll('li').length).toBe(1);
    expect(el.querySelector('[role="alert"]')).toBeNull();
  });

  it('an attempt or review request event refetches the listing only for a listed kata', async () => {
    const { ev, fixture, http } = await open();
    http.expectOne(listing).flush({ katas: [kata('k2', 'a', true), kata('k1', 'b', true)] });
    await settle(fixture);
    await ev.emit({ type: 'attempt.updated', kata: 'bob/other' });
    http.expectNone(listing);
    for (const type of ['attempt.updated', 'review.requested', 'review.request.withdrawn']) {
      const done = ev.emit({ type, kata: 'alice/b' });
      http.expectOne(listing).flush({ katas: [kata('k2', 'a', true), kata('k1', 'b', true)] });
      await done;
    }
    http.expectNone((r) => r.url.endsWith('/attempts'));
  });

  it('shows open review requests linking to the reviews tab', async () => {
    const { fixture, http, el } = await open();
    const k = kata('k2', 'go-worker-pool', true);
    http.expectOne(listing).flush({ katas: [{ ...k, stats: { ...k.stats!, openReviewRequests: 3 } }] });
    await settle(fixture);
    const a = el.querySelector<HTMLAnchorElement>('a[href="/katas/alice/go-worker-pool/reviews"]');
    expect(a?.textContent).toContain('3 review requests');
  });

  it('Own katas page: a private kata is listed and marked', async () => {
    const { fixture, http, el } = await open();
    http.expectOne(listing).flush({ katas: [{ ...kata('k2', 'go-worker-pool', true), visibility: 'private' }] });
    await settle(fixture);
    const row = el.querySelector('li')!;
    expect(row.querySelector('a')?.getAttribute('href')).toBe('/katas/alice/go-worker-pool');
    expect(row.querySelector('kt-badge')?.textContent).toContain('Private');
    expect(row.textContent).toContain('12 started');
  });

  describe('filters', () => {
    afterEach(() => vi.useRealTimers());

    it('Linked filters: requests them and fills the form; order offered with text', async () => {
      const { fixture, http, el } = await open({ q: 'pool', language: 'go', sort: 'title' });
      const req = http.expectOne(listing);
      const p = req.request.params;
      expect([p.get('owner'), p.get('q'), p.get('language'), p.get('sort')]).toEqual(['alice', 'pool', 'go', 'title']);
      req.flush({ katas: katas(0, 10), total: 12, nextOffset: 10 });
      await settle(fixture);
      expect(el.querySelector('kt-pager .range')?.textContent).toContain('Showing 1–10 of 12');
      expect(el.querySelector<HTMLInputElement>('kt-search-input input')?.value).toBe('pool');
      expect(el.querySelector('button[aria-label="Remove Language filter"]')).not.toBeNull();
      const radios = [...el.querySelectorAll<HTMLButtonElement>('kt-segmented[aria-label="Sort"] button')];
      expect(radios.map((b) => b.textContent?.trim())).toEqual(['Newest', 'Title', 'Popular', 'Most starred']);
      expect(radios[1].getAttribute('aria-checked')).toBe('true');
      const nav = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
      radios[3].click();
      expect(nav).toHaveBeenCalledWith(['/katas/mine'], { queryParams: { q: 'pool', language: 'go', sort: 'stars' } });
    });

    it('Own suggestions: facets with owner and q', async () => {
      const { fixture, http, el } = await open({ q: 'pool' });
      http.expectOne(listing).flush({ katas: [], total: 0, nextOffset: null });
      await settle(fixture);
      vi.useFakeTimers();
      const input = [...el.querySelectorAll('kt-combobox')].find((c) => c.querySelector('label')?.textContent === 'Language')!.querySelector('input')!;
      input.focus();
      input.value = 'r';
      input.dispatchEvent(new Event('input'));
      await vi.advanceTimersByTimeAsync(200);
      const p = http.expectOne((r) => r.url === '/api/v1/katas/facets').request.params;
      expect([p.get('field'), p.get('term'), p.get('owner'), p.get('q')]).toEqual(['language', 'r', 'alice', 'pool']);
    });

    it('Nothing matches: says so and clears to /katas/mine', async () => {
      const { fixture, http, el } = await open({ language: 'cobol' });
      http.expectOne(listing).flush({ katas: [], total: 0, nextOffset: null });
      await settle(fixture);
      expect(el.textContent).toContain('No matches.');
      expect(el.textContent).not.toContain('You have no katas yet');
      const nav = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
      [...el.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === 'Clear filters')!.click();
      expect(nav).toHaveBeenCalledWith(['/katas/mine'], { queryParams: {} });
    });
  });
});
