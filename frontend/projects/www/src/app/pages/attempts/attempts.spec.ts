import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { Events, type LiveEvent } from '@katalog/shared';
import { AttemptsPage } from './attempts';

const attempt = {
  id: 'a1',
  kata: { owner: 'alice', name: 'go-worker-pool', title: 'Worker pool', summary: 'Fan out.', languages: ['go'], tools: [], topics: ['concurrency'], difficulty: 'intermediate', estimatedMinutes: 45 },
  version: 'v1.0.0',
  status: 'passed',
  progress: { met: 3, total: 3 },
  lastActivityAt: new Date().toISOString(),
  passedAt: new Date().toISOString(),
};

/** Captures the subscriptions so a test can play the service: match, then refetch. */
type Sub = { types: readonly string[]; match: (e: LiveEvent) => boolean; refetch: () => unknown };
function fakeEvents() {
  const subs: Sub[] = [];
  const fire = async (e: LiveEvent) => {
    await Promise.all(subs.filter((s) => s.types.includes(e.type) && s.match(e)).map((s) => s.refetch()));
  };
  return { subs, fire, provider: { provide: Events, useValue: { on: (types: string[], match: Sub['match'], refetch: Sub['refetch']) => void subs.push({ types, match, refetch }) } } };
}

const page = (attempts: object[], total = attempts.length, nextOffset: number | null = null) => ({ attempts, total, nextOffset });
const many = (from: number, n: number) => Array.from({ length: n }, (_, i) => ({ ...attempt, id: `a${from + i}` }));
const listing = (r: { url: string }) => r.url === '/api/v1/attempts';

async function open(inputs: Record<string, string> = {}) {
  const events = fakeEvents();
  TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting(), events.provider] });
  const fixture = TestBed.createComponent(AttemptsPage);
  for (const [k, v] of Object.entries(inputs)) fixture.componentRef.setInput(k, v);
  await fixture.whenStable();
  const http = TestBed.inject(HttpTestingController);
  const settle = async () => {
    await new Promise((r) => setTimeout(r));
    await fixture.whenStable();
  };
  return { fixture, http, settle, events, el: fixture.nativeElement as HTMLElement };
}

describe('AttemptsPage', () => {
  it('requests completed attempts with limit=10 and lists them as attempt rows', async () => {
    const { http, settle, el } = await open({ state: 'completed' });
    const req = http.expectOne(listing);
    expect(req.request.params.get('state')).toBe('completed');
    expect(req.request.params.get('limit')).toBe('10');
    expect(req.request.params.has('offset')).toBe(false);
    req.flush(page([attempt]));
    await settle();
    expect(el.querySelector('a[href="/attempts/a1"]')?.textContent).toContain('Worker pool');
    expect(el.textContent).toContain('@alice');
    expect(el.textContent).toContain('#concurrency');
    expect(el.textContent).toContain('v1.0.0');
    expect(el.textContent).toContain('3 of 3 met');
    expect(el.querySelector('h1')).toBeNull(); // the Katas layout carries the heading
    const checked = [...el.querySelectorAll('kt-segmented[aria-label="Show"] [role=radio][aria-checked=true]')].map((b) => b.textContent?.trim());
    expect(checked).toEqual(['Completed']);
  });

  it('shows 1–10 of 23; Page 2 navigates on its own route and sends offset=10', async () => {
    const { fixture, http, settle, el } = await open({ state: 'open' });
    http.expectOne(listing).flush(page(many(0, 10), 23, 10));
    await settle();
    expect(el.querySelector('kt-pager .range')?.textContent).toContain('Showing 1–10 of 23');
    vi.spyOn(TestBed.inject(Router), 'url', 'get').mockReturnValue('/alice/attempts?state=open'); // mounted as the profile tab
    const nav = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    el.querySelector<HTMLButtonElement>('button[aria-label="Page 2"]')!.click();
    expect(nav).toHaveBeenCalledWith(['/alice/attempts'], { queryParams: { state: 'open', page: 2 }, replaceUrl: false });

    fixture.componentRef.setInput('page', '2'); // the router binds the new URL
    await fixture.whenStable();
    const req = http.expectOne(listing);
    expect(req.request.params.get('offset')).toBe('10');
    expect(req.request.params.get('limit')).toBe('10');
    expect(req.request.params.get('state')).toBe('open');
    req.flush(page(many(10, 10), 23, 20));
    await settle();
    expect(el.querySelectorAll('li').length).toBe(10);
    expect(el.querySelector('kt-pager .range')?.textContent).toContain('Showing 11–20 of 23');
  });

  it('opens ?page=2&size=20 with one request of offset 20, limit 20', async () => {
    const { http } = await open({ page: '2', size: '20' });
    const p = http.expectOne(listing).request.params;
    expect([p.get('offset'), p.get('limit')]).toEqual(['20', '20']);
  });

  it('links to /katas when there are no attempts', async () => {
    const { http, settle, el } = await open();
    const req = http.expectOne(listing);
    expect(req.request.params.has('state')).toBe(false);
    req.flush(page([]));
    await settle();
    expect(el.textContent).toContain('No attempts yet.');
    expect(el.querySelector('a[href="/katas"]')).toBeTruthy();
    expect(el.querySelector('.kt-list-empty kt-illustration[data-name="empty"]')).toBeTruthy();
  });

  it('says nothing matches under a choice; a choice navigates on its own route without page, keeping size', async () => {
    const { http, settle, el } = await open({ state: 'open', page: '3', size: '20', language: 'go' });
    http.expectOne(listing).flush(page([]));
    await settle();
    expect(el.textContent).toContain('No matches.');
    expect(el.querySelector('a[href="/katas"]')).toBeNull();

    vi.spyOn(TestBed.inject(Router), 'url', 'get').mockReturnValue('/katas/attempts?state=open&page=3&size=20&language=go');
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const seg = (label: string) => [...el.querySelectorAll<HTMLButtonElement>('kt-segmented[aria-label="Show"] [role=radio]')].find((b) => b.textContent?.trim() === label)!;
    seg('Open').click(); // already selected: no navigation
    expect(navigate).not.toHaveBeenCalled();
    seg('All').click();
    expect(navigate).toHaveBeenLastCalledWith(['/katas/attempts'], { queryParams: { language: 'go', size: '20' } });
    seg('Needs corrections').click();
    expect(navigate).toHaveBeenLastCalledWith(['/katas/attempts'], { queryParams: { language: 'go', state: 'needs_corrections', size: '20' } });
  });

  it('Needs corrections: requests status=needs_corrections with the filters and marks the choice', async () => {
    const { http, settle, el } = await open({ state: 'needs_corrections', language: 'go' });
    const p = http.expectOne(listing).request.params;
    expect([p.get('status'), p.get('language'), p.get('limit')]).toEqual(['needs_corrections', 'go', '10']);
    expect(p.has('state')).toBe(false);
    expect(p.has('sort')).toBe(false);
    await settle();
    expect(el.querySelector('kt-segmented[aria-label="Show"] [aria-checked=true]')?.textContent?.trim()).toBe('Needs corrections');
  });

  it('Order: offers the title order with text and requests it', async () => {
    const { http, settle, el } = await open({ q: 'pool' });
    http.expectOne(listing).flush(page([attempt]));
    await settle();
    vi.spyOn(TestBed.inject(Router), 'url', 'get').mockReturnValue('/katas/attempts?q=pool');
    const nav = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    const radios = [...el.querySelectorAll<HTMLButtonElement>('kt-segmented[aria-label="Sort"] button')];
    expect(radios.map((b) => b.textContent?.trim())).toEqual(['Last activity', 'Started', 'Title']);
    radios[2].click();
    expect(nav).toHaveBeenCalledWith(['/katas/attempts'], { queryParams: { q: 'pool', sort: 'title' } });
    TestBed.resetTestingModule();

    const titled = await open({ q: 'pool', sort: 'title' });
    const p = titled.http.expectOne(listing).request.params;
    expect([p.get('q'), p.get('sort')]).toEqual(['pool', 'title']);
  });

  it('Suggestions from own attempts: the owner facet carries state=open', async () => {
    const { http, settle, el } = await open({ state: 'open' });
    http.expectOne(listing).flush(page([attempt]));
    await settle();
    vi.useFakeTimers();
    try {
      const input = [...el.querySelectorAll('kt-combobox')].find((c) => c.querySelector('label')?.textContent === 'Owner')!.querySelector('input')!;
      input.focus();
      input.value = 'a';
      input.dispatchEvent(new Event('input'));
      await vi.advanceTimersByTimeAsync(200);
      const p = http.expectOne((r) => r.url === '/api/v1/attempts/facets').request.params;
      expect([p.get('field'), p.get('term'), p.get('state')]).toEqual(['owner', 'a', 'open']);
      expect(p.has('owner')).toBe(false);
    } finally {
      vi.useRealTimers();
    }
  });

  it('live refresh keeps the filters and the page shown', async () => {
    const { http, settle, events } = await open({ state: 'needs_corrections', topic: 'concurrency', sort: 'title', page: '2' });
    http.expectOne(listing).flush(page(many(10, 10), 23, 20));
    await settle();
    const done = events.fire({ type: 'attempt.updated', attempt: 'a13' });
    const req = http.expectOne(listing);
    const p = req.request.params;
    expect([p.get('status'), p.get('topic'), p.get('sort'), p.get('offset'), p.get('limit')]).toEqual(['needs_corrections', 'concurrency', 'title', '10', '10']);
    req.flush(page(many(10, 10), 23, 20));
    await done;
  });

  it('refetches with the filter when an attempt changes, and the attempt leaves the list', async () => {
    const { http, settle, events, el } = await open({ state: 'open' });
    http.expectOne(listing).flush(page([{ ...attempt, status: 'needs_corrections' }]));
    await settle();
    expect(el.querySelector('a[href="/attempts/a1"]')).toBeTruthy();

    const done = events.fire({ type: 'review.posted', attempt: 'a1' });
    expect(el.querySelector('a[href="/attempts/a1"]')).toBeTruthy(); // no loading state meanwhile
    const req = http.expectOne(listing);
    expect(req.request.params.get('state')).toBe('open');
    req.flush(page([]));
    await done;
    await settle();
    expect(el.querySelector('a[href="/attempts/a1"]')).toBeNull();
    expect(el.textContent).toContain('No matches.');
  });

  it('keeps the list when a live refetch fails', async () => {
    const { http, settle, events, el } = await open();
    http.expectOne(listing).flush(page([attempt]));
    await settle();
    const done = events.fire({ type: 'attempt.updated', attempt: 'a1' });
    http.expectOne(listing).flush({ error: { code: 'internal', message: 'boom' } }, { status: 500, statusText: 'x' });
    await done;
    await settle();
    expect(el.querySelector('a[href="/attempts/a1"]')).toBeTruthy();
    expect(el.querySelector('[role=alert]')).toBeNull();
  });
  it('Show abandoned asks for abandoned attempts too, badges them and restores one', async () => {
    const { http, settle, el } = await open({ abandoned: 'true' });
    const req = http.expectOne(listing);
    expect(req.request.params.get('abandoned')).toBe('include');
    req.flush(page([{ ...attempt, name: 'go-worker-pool-1', abandonedAt: new Date().toISOString() }, { ...attempt, id: 'a2' }]));
    await settle();
    expect(el.querySelector('button[data-testid="show-abandoned"]')?.getAttribute('aria-pressed')).toBe('true');
    expect(el.querySelectorAll('[data-testid="abandoned"]').length).toBe(1);
    const restore = el.querySelectorAll<HTMLButtonElement>('button[data-testid="restore"]');
    expect(restore.length).toBe(1);
    restore[0].click();
    http.expectOne((r) => r.method === 'DELETE' && r.url === '/api/v1/attempts/a1/abandoned').flush({});
    await settle();
    http.expectOne(listing).flush(page([{ ...attempt }, { ...attempt, id: 'a2' }]));
    await settle();
    expect(el.querySelector('[data-testid="abandoned"]')).toBeNull();
  });

  it('leaves abandoned attempts to the api by default and toggles them on through the address', async () => {
    const { http, settle, el } = await open();
    expect(http.expectOne(listing).request.params.has('abandoned')).toBe(false);
    await settle();
    const nav = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    el.querySelector<HTMLButtonElement>('button[data-testid="show-abandoned"]')!.click();
    expect(nav).toHaveBeenCalledWith([expect.any(String)], { queryParams: { abandoned: 'true' } });
  });
});
