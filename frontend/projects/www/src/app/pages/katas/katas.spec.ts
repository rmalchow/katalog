import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { Session, type Me, type SearchResponse } from '@katalog/shared';
import { afterEach, vi } from 'vitest';
import { KatasPage } from './katas';

/** `count` results with ids `k<start>`…, as one api page. */
function results(start: number, count: number, total: number, nextOffset: number | null): SearchResponse {
  const base = response('off').results[0];
  return {
    semantic: 'off', total, nextOffset,
    results: Array.from({ length: count }, (_, i) => ({
      ...base, kata: { ...base.kata, id: `k${start + i}`, name: `kata-${start + i}`, title: `Kata ${start + i}` },
    })),
  };
}

const response = (semantic: SearchResponse['semantic']): SearchResponse => ({
  semantic,
  total: 1,
  nextOffset: null,
  results: [
    {
      score: 1,
      matchedBy: 'both',
      kata: {
        id: 'k1', owner: 'alice', name: 'go-worker-pool', draft: false, title: 'Worker pool with channels',
        summary: 'Bounded concurrency.', license: 'MIT', languages: ['go'], topics: ['concurrency'],
        difficulty: 'beginner', estimatedMinutes: 45,
        latestVersion: { version: 'v1.2.0', commit: '5c0ffee', publishedAt: '2026-11-20T00:00:00Z' },
      },
    },
  ],
});

// The api's Promise resolves after the flush; let it settle, then render.
async function settle(f: { whenStable(): Promise<unknown> }) {
  await new Promise((r) => setTimeout(r));
  await f.whenStable();
}

async function open(query: Record<string, string>, me: Me | null) {
  TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
  TestBed.inject(Session).me.set(me);
  const fixture = TestBed.createComponent(KatasPage);
  for (const [k, v] of Object.entries(query)) fixture.componentRef.setInput(k, v);
  await fixture.whenStable();
  return { fixture, http: TestBed.inject(HttpTestingController), el: fixture.nativeElement as HTMLElement };
}

describe('KatasPage', () => {
  it('a search without results says no katas match, with the empty drawing and Clear filters', async () => {
    const { fixture, http, el } = await open({ q: 'cobol mainframe' }, null);
    http.expectOne((r) => r.url === '/api/v1/search/katas').flush({ semantic: 'used', total: 0, nextOffset: null, results: [] });
    await settle(fixture);
    const empty = el.querySelector('.kt-list-empty')!;
    expect(empty.textContent).toContain('No matches.');
    expect(empty.querySelector('kt-illustration[data-name="empty"]')?.getAttribute('aria-hidden')).toBe('true');
    expect([...empty.querySelectorAll('button')].some((b) => b.textContent?.trim() === 'Clear filters')).toBe(true);
  });

  it('shows the lead technology logo per row: language, else tool, else the kata glyph', async () => {
    const { fixture, http, el } = await open({}, null);
    const res = response('used');
    const k = res.results[0].kata;
    res.results = [
      { ...res.results[0], kata: { ...k, id: 'a', languages: ['rust'] } },
      { ...res.results[0], kata: { ...k, id: 'b', languages: [], tools: ['docker', 'postgres'] } },
      { ...res.results[0], kata: { ...k, id: 'c', languages: [], tools: [] } },
    ];
    http.expectOne((r) => r.url === '/api/v1/search/katas').flush(res);
    await settle(fixture);
    const rows = [...el.querySelectorAll('li')];
    expect(rows[0].querySelector('kt-tech-icon[data-tech="rust"]')).toBeTruthy();
    expect(rows[1].querySelector('kt-tech-icon[data-tech="docker"]')).toBeTruthy();
    expect(rows[2].querySelector('kt-tech-icon')).toBeNull();
    expect(rows[2].querySelector('kt-icon')).toBeTruthy();
  });

  it('forwards the URL query to the search api and lists the results', async () => {
    const { fixture, http, el } = await open({ q: 'channels', language: 'go', forMe: 'true' }, null);
    const req = http.expectOne((r) => r.url === '/api/v1/search/katas');
    expect(req.request.params.get('q')).toBe('channels');
    expect(req.request.params.get('language')).toBe('go');
    expect(req.request.params.get('limit')).toBe('10');
    expect(req.request.params.has('forMe')).toBe(false); // signed out: never sent
    req.flush(response('used'));
    await settle(fixture);
    expect(el.textContent).toContain('Worker pool with channels');
    expect(el.textContent).toContain('@alice');
    expect(el.textContent).toContain('v1.2.0 · published');
    expect(el.querySelector('li .tags')?.textContent).toContain('Beginner');
    expect(el.textContent).toContain('45 min');
    expect(el.textContent).toContain('Bounded concurrency.');
    expect(el.textContent).not.toContain('MIT'); // licence, languages and topics leave the row
    expect(el.querySelector('a[href="/katas/alice/go-worker-pool"]')).not.toBeNull();
    expect(el.textContent).not.toContain('words only');
  });

  it('offers no forMe control signed out, and sends forMe signed in', async () => {
    const out = await open({}, null);
    out.http.expectOne((r) => r.url === '/api/v1/search/katas').flush(response('used'));
    await settle(out.fixture);
    expect(out.el.querySelector('button[aria-pressed]')).toBeNull();
    expect(out.el.textContent).not.toContain('Not passed yet');
    TestBed.resetTestingModule();

    const signedIn = await open({ forMe: 'true' }, { handle: 'bob' } as Me);
    const req = signedIn.http.expectOne((r) => r.url === '/api/v1/search/katas');
    expect(req.request.params.get('forMe')).toBe('true');
    req.flush(response('used'));
    await settle(signedIn.fixture);
    expect(signedIn.el.querySelector('button[aria-pressed]')?.getAttribute('aria-pressed')).toBe('true');
  });

  it('says so when semantic search is unavailable', async () => {
    const { fixture, http, el } = await open({ q: 'concurrency' }, null);
    http.expectOne((r) => r.url === '/api/v1/search/katas').flush(response('unavailable'));
    await settle(fixture);
    expect(el.textContent).toContain('results match words only');
  });

  describe('paging and order', () => {
    const search = (r: { url: string }) => r.url === '/api/v1/search/katas';

    it('asks for page 1 of 10, shows the range and goes to page 2 by navigation', async () => {
      const { fixture, http, el } = await open({ language: 'go' }, null);
      const first = http.expectOne(search);
      expect(first.request.params.get('limit')).toBe('10');
      expect(first.request.params.has('offset')).toBe(false);
      expect(first.request.params.has('sort')).toBe(false);
      first.flush(results(0, 10, 61, 10));
      await settle(fixture);
      expect(el.querySelector('kt-pager .range')?.textContent).toContain('Showing 1–10 of 61');
      // Projected into kt-list's padded foot, not into the <ul> of rows.
      expect(el.querySelector('.kt-list-foot kt-pager')).not.toBeNull();
      expect(el.querySelector('button[aria-label="Page 1"]')?.getAttribute('aria-current')).toBe('page');
      expect(el.querySelector('button[aria-label="Page 2"]')).not.toBeNull();
      const nav = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);

      el.querySelector<HTMLButtonElement>('button[aria-label="Next page"]')!.click();
      expect(nav).toHaveBeenCalledWith(['/katas'], { queryParams: { language: 'go', page: 2 }, replaceUrl: false });
      http.expectNone(search); // the address change fetches, not the click

      fixture.componentRef.setInput('page', '2'); // the router binds the new URL
      await fixture.whenStable();
      const second = http.expectOne(search);
      expect(second.request.params.get('offset')).toBe('10');
      expect(second.request.params.get('limit')).toBe('10');
      expect(second.request.params.get('language')).toBe('go');
      second.flush(results(10, 10, 61, 20));
      await settle(fixture);
      expect(el.querySelectorAll('li').length).toBe(10);
      expect(el.querySelector('li')?.textContent).toContain('Kata 10');
      expect(el.querySelector('kt-pager .range')?.textContent).toContain('Showing 11–20 of 61');
      expect(el.querySelector('button[aria-label="Page 2"]')?.getAttribute('aria-current')).toBe('page');
    });

    it('opens ?page=2&size=20 with one request of offset 20, limit 20', async () => {
      const { fixture, http, el } = await open({ language: 'go', page: '2', size: '20' }, null);
      const req = http.expectOne(search);
      expect(req.request.params.get('offset')).toBe('20');
      expect(req.request.params.get('limit')).toBe('20');
      req.flush(results(20, 20, 61, 40));
      await settle(fixture);
      http.expectNone(search);
      expect(el.querySelectorAll('li').length).toBe(20);
      expect(el.querySelector('kt-pager .range')?.textContent).toContain('Showing 21–40 of 61');
    });

    it('ignores a page or size it cannot read', async () => {
      const queries: Record<string, string>[] = [{ page: 'abc' }, { page: '0' }, { size: '15' }];
      for (const query of queries) {
        const { http } = await open(query, null);
        const req = http.expectOne(search);
        expect(req.request.params.get('limit')).toBe('10');
        expect(req.request.params.has('offset')).toBe(false);
        TestBed.resetTestingModule();
      }
    });

    it('falls back to the last page, replacing the address, when the page asked for is gone', async () => {
      const { fixture, http } = await open({ page: '9' }, null);
      const nav = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
      const req = http.expectOne(search);
      expect(req.request.params.get('offset')).toBe('80');
      req.flush(results(80, 0, 30, null));
      await settle(fixture);
      expect(nav).toHaveBeenCalledWith(['/katas'], { queryParams: { page: 3 }, replaceUrl: true });
    });

    it('sends the order without text and navigates on an order choice without page', async () => {
      const { fixture, http, el } = await open({ topic: 'concurrency', sort: 'title', page: '4' }, null);
      expect(http.expectOne(search).request.params.get('sort')).toBe('title');
      await settle(fixture);
      const nav = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
      const radios = [...el.querySelectorAll<HTMLButtonElement>('kt-segmented[aria-label="Sort"] button')];
      expect(radios.map((b) => b.textContent?.trim())).toEqual(['Newest', 'Title', 'Popular', 'Most starred']);
      expect(radios[1].getAttribute('aria-checked')).toBe('true');
      radios[2].click();
      expect(nav).toHaveBeenCalledWith(['/katas'], { queryParams: { topic: 'concurrency', sort: 'popular' } });
      radios[0].click();
      expect(nav).toHaveBeenCalledWith(['/katas'], { queryParams: { topic: 'concurrency' } });
    });

    it('Most starred: requests sort=stars and shows "★ n" only on rows with stars', async () => {
      const { fixture, http, el } = await open({ sort: 'stars' }, null);
      const req = http.expectOne(search);
      expect(req.request.params.get('sort')).toBe('stars');
      const res = response('off');
      const r = res.results[0];
      res.results = [{ ...r, kata: { ...r.kata, id: 'a', stars: 13 } }, { ...r, kata: { ...r.kata, id: 'b', stars: 0 } }];
      req.flush(res);
      await settle(fixture);
      const rows = [...el.querySelectorAll('li')];
      expect(rows[0].querySelector('.end [aria-hidden=true]')?.textContent).toBe('★ 13');
      expect(rows[0].querySelector('.visually-hidden')?.textContent).toBe('13 stars');
      expect(rows[1].textContent).not.toContain('★'); // zero counts are hidden
      expect(el.querySelector('kt-segmented[aria-label="Sort"] [aria-checked="true"]')?.textContent?.trim()).toBe('Most starred');
    });

    it('offers no order and sends no sort while there is text', async () => {
      const { fixture, http, el } = await open({ q: 'channels', sort: 'title' }, null);
      const req = http.expectOne(search);
      expect(req.request.params.get('q')).toBe('channels');
      expect(req.request.params.has('sort')).toBe(false);
      req.flush(response('used'));
      await settle(fixture);
      expect(el.querySelector('kt-segmented[aria-label="Sort"]')).toBeNull();
    });

    it('starts over at page 1 on a filter change and keeps the order', async () => {
      const { fixture, http, el } = await open({ language: 'go', topic: 'concurrency', sort: 'title', page: '4' }, null);
      const req = http.expectOne(search);
      expect(req.request.params.get('offset')).toBe('30');
      req.flush(results(30, 10, 61, 40));
      await settle(fixture);
      const nav = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
      el.querySelector<HTMLButtonElement>('button[aria-label="Remove Language filter"]')!.click();
      expect(nav).toHaveBeenCalledWith(['/katas'], { queryParams: { topic: 'concurrency', sort: 'title' } });
      el.querySelector<HTMLButtonElement>('.kt-filter-clear')!.click();
      expect(nav).toHaveBeenLastCalledWith(['/katas'], { queryParams: { sort: 'title' } });
    });

    it('offers no page beyond the offset cap and asks to narrow the search on the last one', async () => {
      const { fixture, http, el } = await open({}, null);
      http.expectOne(search).flush(results(0, 10, 734, 10));
      await settle(fixture);
      expect(el.querySelector('kt-pager .range')?.textContent).toContain('Showing 1–10 of 734');
      // 734 at 10 a page would be 74 pages; offset 500 is the last reachable, page 51.
      expect(el.querySelector('kt-pager .compact')?.textContent?.replace(/\s+/g, ' ').trim()).toBe('1 / 51');
      expect(el.textContent).not.toContain('narrow the search');
      TestBed.resetTestingModule();

      const last = await open({ page: '51' }, null);
      const req = last.http.expectOne(search);
      expect(req.request.params.get('offset')).toBe('500');
      expect(req.request.params.get('limit')).toBe('10');
      req.flush(results(500, 10, 734, 510));
      await settle(last.fixture);
      expect(last.el.querySelector('kt-pager .range')?.textContent).toContain('Showing 501–510 of 734');
      expect(last.el.querySelector('kt-pager .range')?.textContent).toContain('narrow the search to see more');
      expect(last.el.querySelector<HTMLButtonElement>('button[aria-label="Next page"]')!.disabled).toBe(true);
    });

    it('asks for the last reachable page instead of one past the offset cap, and names it in the address', async () => {
      const { fixture, http } = await open({ page: '60' }, null);
      const nav = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
      const req = http.expectOne(search);
      expect(req.request.params.get('offset')).toBe('500');
      req.flush(results(500, 10, 734, 510));
      await settle(fixture);
      expect(nav).toHaveBeenCalledWith(['/katas'], { queryParams: { page: 51 }, replaceUrl: true });
    });

    it('shows the error when a page fails and retries the same offset', async () => {
      const { fixture, http, el } = await open({ page: '2' }, null);
      const failed = http.expectOne(search);
      expect(failed.request.params.get('offset')).toBe('10');
      failed.flush({ error: 'boom' }, { status: 500, statusText: 'Server Error' });
      await settle(fixture);
      expect(el.querySelector('kt-error-alert')).not.toBeNull();
      const retry = [...el.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === 'Retry')!;
      retry.click();
      const again = http.expectOne(search);
      expect(again.request.params.get('offset')).toBe('10');
      expect(again.request.params.get('limit')).toBe('10');
      again.flush(results(10, 10, 61, 20));
      await settle(fixture);
      expect(el.querySelectorAll('li').length).toBe(10);
      expect(el.querySelector('kt-error-alert')).toBeNull();
    });
  });

  describe('filter comboboxes', () => {
    afterEach(() => vi.useRealTimers());

    async function filters(query: Record<string, string>, me: Me | null = null) {
      const o = await open(query, me);
      // Spied before the flush: a page past the one result falls back to the last page by navigation.
      const nav = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
      o.http.expectOne((r) => r.url === '/api/v1/search/katas').flush(response('used'));
      await settle(o.fixture);
      vi.useFakeTimers();
      const input = (label: string) =>
        [...o.el.querySelectorAll('kt-combobox')].find((c) => c.querySelector('label')?.textContent === label)!
          .querySelector('input')!;
      const type = async (label: string, text: string) => {
        const i = input(label);
        i.focus();
        i.value = text;
        i.dispatchEvent(new Event('input'));
        await vi.advanceTimersByTimeAsync(200);
      };
      const key = async (label: string, k: string) => {
        input(label).dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true, cancelable: true }));
        await vi.advanceTimersByTimeAsync(0);
        o.fixture.detectChanges();
      };
      return { ...o, nav, input, type, key };
    }

    it('asks the facet endpoint with the other filters, without q and the own field', async () => {
      const { http, type } = await filters({ q: 'pool', topic: 'concurrency', language: 'rust' });
      await type('Language', 'g');
      const req = http.expectOne((r) => r.url === '/api/v1/search/katas/facets');
      expect(req.request.params.get('field')).toBe('language');
      expect(req.request.params.get('term')).toBe('g');
      expect(req.request.params.get('limit')).toBe('10');
      expect(req.request.params.get('topic')).toBe('concurrency');
      expect(req.request.params.has('q')).toBe(false);
      expect(req.request.params.has('language')).toBe(false);
      expect(req.request.params.has('forMe')).toBe(false);
    });

    it('asks for suggestions without order or paging', async () => {
      const { http, type } = await filters({ sort: 'popular', page: '4', size: '20' });
      await type('Language', 'g');
      const params = http.expectOne((r) => r.url === '/api/v1/search/katas/facets').request.params;
      for (const k of ['sort', 'page', 'size', 'offset']) expect(params.has(k)).toBe(false);
    });

    it('never sends forMe from an anonymous visitor', async () => {
      const { http, type } = await filters({ forMe: 'true' });
      await type('Tool', 'd');
      expect(http.expectOne((r) => r.url === '/api/v1/search/katas/facets').request.params.has('forMe')).toBe(false);
    });

    it('navigates with the chosen suggestion and keeps the other filters', async () => {
      const { http, type, key, nav, fixture } = await filters({ q: 'pool', topic: 'concurrency' });
      await type('Language', 'g');
      http.expectOne((r) => r.url === '/api/v1/search/katas/facets').flush({ values: [{ value: 'go', count: 1 }] });
      await vi.advanceTimersByTimeAsync(0);
      fixture.detectChanges();
      await key('Language', 'ArrowDown');
      await key('Language', 'Enter');
      expect(nav).toHaveBeenCalledWith(['/katas'], { queryParams: { q: 'pool', language: 'go', topic: 'concurrency' } });
    });

    it('commits golang as typed and navigates with it', async () => {
      const { type, key, nav, fixture, http } = await filters({});
      await type('Language', 'golang');
      http.expectOne((r) => r.url === '/api/v1/search/katas/facets').flush({ values: [] });
      await vi.advanceTimersByTimeAsync(0);
      fixture.detectChanges();
      await key('Language', 'Enter');
      expect(nav).toHaveBeenCalledWith(['/katas'], { queryParams: { language: 'golang' } });
    });

    it('removes a filter with its x', async () => {
      const { el, nav } = await filters({ language: 'go', topic: 'concurrency' });
      el.querySelector<HTMLButtonElement>('button[aria-label="Remove Language filter"]')!.click();
      expect(nav).toHaveBeenCalledWith(['/katas'], { queryParams: { topic: 'concurrency' } });
    });

    it('shows chosen filters formatted while the URL keeps raw values', async () => {
      const { el, input, nav } = await filters({ language: 'typescript', topic: 'build-configuration', difficulty: 'intermediate', maxMinutes: '60', owner: 'alice' });
      expect(input('Language').value).toBe('TypeScript');
      expect(input('Difficulty').value).toBe('Intermediate');
      expect(input('Max minutes').value).toBe('≤ 60 min');
      const chip = (label: string) => input(label).closest('.box')!;
      expect(chip('Topic').getAttribute('title')).toBe('Topic: build-configuration');
      expect(chip('Topic').querySelector('.prefix')!.textContent).toBe('#');
      expect(chip('Owner').querySelector('.prefix')!.textContent).toBe('@');
      expect(input('Owner').value).toBe('alice');
      expect(el.querySelectorAll('kt-combobox.filled').length).toBe(5);
      el.querySelector<HTMLButtonElement>('button[aria-label="Remove Owner filter"]')!.click();
      expect(nav).toHaveBeenCalledWith(['/katas'], { queryParams: { language: 'typescript', topic: 'build-configuration', difficulty: 'intermediate', maxMinutes: '60' } });
    });

    it('does not navigate for a difficulty that is not one of the three', async () => {
      const { type, key, nav, input } = await filters({ difficulty: 'beginner' });
      await type('Difficulty', 'expert');
      await key('Difficulty', 'Enter');
      expect(nav).not.toHaveBeenCalled();
      expect(input('Difficulty').value).toBe('Beginner'); // the display form, as before the edit
    });

    it('commits a Max minutes preset typed as its chip text', async () => {
      const { type, key, nav, input } = await filters({});
      await type('Max minutes', '≤ 30 min');
      await key('Max minutes', 'Enter');
      expect(nav).toHaveBeenCalledWith(['/katas'], { queryParams: { maxMinutes: '30' } });
      expect(input('Max minutes').value).toBe('≤ 30 min');
    });
  });
});
