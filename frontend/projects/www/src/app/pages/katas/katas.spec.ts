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
    expect(req.request.params.get('limit')).toBe('20');
    expect(req.request.params.has('forMe')).toBe(false); // signed out: never sent
    req.flush(response('used'));
    await settle(fixture);
    expect(el.textContent).toContain('Worker pool with channels');
    expect(el.textContent).toContain('alice · v1.2.0');
    expect(el.querySelector('li kt-badge')?.textContent).toContain('beginner');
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

    it('asks for 20 first, shows the total, loads more by offset and keeps n in the URL', async () => {
      const { fixture, http, el } = await open({ language: 'go' }, null);
      const first = http.expectOne(search);
      expect(first.request.params.get('limit')).toBe('20');
      expect(first.request.params.has('offset')).toBe(false);
      expect(first.request.params.has('sort')).toBe(false);
      first.flush(results(0, 20, 61, 20));
      await settle(fixture);
      expect(el.querySelector('kt-more')?.textContent).toContain('Showing 20 of 61');
      // Projected into kt-list's padded foot, not into the <ul> of rows.
      expect(el.querySelector('.kt-list-foot kt-more')).not.toBeNull();
      const nav = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);

      el.querySelector<HTMLButtonElement>('kt-more button')!.click();
      const more = http.expectOne(search);
      expect(more.request.params.get('offset')).toBe('20');
      expect(more.request.params.get('limit')).toBe('20');
      expect(more.request.params.get('language')).toBe('go');
      more.flush(results(19, 20, 61, 40)); // k19 shifted onto page 2: shown once
      await settle(fixture);
      expect(el.querySelectorAll('li').length).toBe(39);
      expect(el.querySelector('kt-more')?.textContent).toContain('Showing 39 of 61');
      expect(nav).toHaveBeenCalledWith(['/katas'], { queryParams: { language: 'go', n: 40 }, replaceUrl: true, scroll: 'manual' });

      fixture.componentRef.setInput('n', '40'); // the router binds the new URL: no reload
      await settle(fixture);
      http.expectNone(search);
      expect(el.querySelectorAll('li').length).toBe(39);
    });

    it('restores n=120 in requests of 50, 50 and 20', async () => {
      const { fixture, http, el } = await open({ language: 'go', n: '120' }, null);
      for (const [offset, limit, next] of [[0, 50, 50], [50, 50, 100], [100, 20, 120]]) {
        const req = http.expectOne(search);
        expect(req.request.params.get('limit')).toBe(String(limit));
        expect(req.request.params.get('offset') ?? '0').toBe(String(offset));
        req.flush(results(offset, limit, 200, next));
        await settle(fixture);
      }
      expect(el.querySelectorAll('li').length).toBe(120);
      expect(el.querySelector('kt-more')?.textContent).toContain('Showing 120 of 200');
    });

    it('ignores an n that is not a multiple of 20 from 40 to 520', async () => {
      const { http } = await open({ n: '30' }, null);
      expect(http.expectOne(search).request.params.get('limit')).toBe('20');
    });

    it('stops restoring when the results end early', async () => {
      const { fixture, http, el } = await open({ n: '120' }, null);
      http.expectOne(search).flush(results(0, 30, 30, null));
      await settle(fixture);
      http.expectNone(search);
      expect(el.querySelectorAll('li').length).toBe(30);
      expect(el.querySelector('kt-more button')).toBeNull();
      expect(el.textContent).not.toContain('narrow the search');
    });

    it('sends the order without text and navigates on an order choice without n', async () => {
      const { fixture, http, el } = await open({ topic: 'concurrency', sort: 'title', n: '40' }, null);
      expect(http.expectOne(search).request.params.get('sort')).toBe('title');
      await settle(fixture);
      const nav = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
      const radios = [...el.querySelectorAll<HTMLButtonElement>('kt-segmented[aria-label="Sort"] button')];
      expect(radios.map((b) => b.textContent?.trim())).toEqual(['Newest', 'Title', 'Popular']);
      expect(radios[1].getAttribute('aria-checked')).toBe('true');
      radios[2].click();
      expect(nav).toHaveBeenCalledWith(['/katas'], { queryParams: { topic: 'concurrency', sort: 'popular' } });
      radios[0].click();
      expect(nav).toHaveBeenCalledWith(['/katas'], { queryParams: { topic: 'concurrency' } });
    });

    it('offers no order and sends no sort while there is text', async () => {
      const { fixture, http, el } = await open({ q: 'channels', sort: 'title' }, null);
      const req = http.expectOne(search);
      expect(req.request.params.get('q')).toBe('channels');
      expect(req.request.params.has('sort')).toBe(false);
      req.flush(response('used'));
      await settle(fixture);
      expect(el.querySelector('kt-segmented')).toBeNull();
    });

    it('starts over from 20 on a filter change and keeps the order', async () => {
      const { fixture, http, el } = await open({ language: 'go', topic: 'concurrency', sort: 'title', n: '40' }, null);
      http.expectOne(search).flush(results(0, 40, 61, 40));
      await settle(fixture);
      const nav = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
      el.querySelector<HTMLButtonElement>('button[aria-label="Remove Language filter"]')!.click();
      expect(nav).toHaveBeenCalledWith(['/katas'], { queryParams: { topic: 'concurrency', sort: 'title' } });
      el.querySelector<HTMLButtonElement>('.kt-filter-clear')!.click();
      expect(nav).toHaveBeenLastCalledWith(['/katas'], { queryParams: { sort: 'title' } });
    });

    it('asks to narrow the search when results lie beyond the offset cap', async () => {
      const { fixture, http, el } = await open({}, null);
      http.expectOne(search).flush(results(0, 20, 734, null));
      await settle(fixture);
      expect(el.querySelector('kt-more button')).toBeNull();
      expect(el.textContent).toContain('Showing 20 of 734');
      expect(el.textContent).toContain('narrow the search to see more');
    });

    it('keeps the rows when loading more fails and retries the same offset', async () => {
      const { fixture, http, el } = await open({}, null);
      http.expectOne(search).flush(results(0, 20, 61, 20));
      await settle(fixture);
      el.querySelector<HTMLButtonElement>('kt-more button')!.click();
      http.expectOne(search).flush({ error: 'boom' }, { status: 500, statusText: 'Server Error' });
      await settle(fixture);
      expect(el.querySelectorAll('li').length).toBe(20);
      expect(el.querySelector('kt-error-alert')).not.toBeNull();
      const retry = [...el.querySelectorAll<HTMLButtonElement>('button')].find((b) => b.textContent?.trim() === 'Retry')!;
      vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
      retry.click();
      const again = http.expectOne(search);
      expect(again.request.params.get('offset')).toBe('20');
      again.flush(results(20, 20, 61, 40));
      await settle(fixture);
      expect(el.querySelectorAll('li').length).toBe(40);
      expect(el.querySelector('kt-error-alert')).toBeNull();
    });
  });

  describe('filter comboboxes', () => {
    afterEach(() => vi.useRealTimers());

    async function filters(query: Record<string, string>, me: Me | null = null) {
      const o = await open(query, me);
      o.http.expectOne((r) => r.url === '/api/v1/search/katas').flush(response('used'));
      await settle(o.fixture);
      const nav = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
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
      const { http, type } = await filters({ sort: 'popular', n: '40' });
      await type('Language', 'g');
      const params = http.expectOne((r) => r.url === '/api/v1/search/katas/facets').request.params;
      for (const k of ['sort', 'n', 'offset']) expect(params.has(k)).toBe(false);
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
      expect(input('Difficulty').value).toBe('beginner');
    });
  });
});
