import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { Session, type Me, type SearchResponse } from '@katalog/shared';
import { afterEach, vi } from 'vitest';
import { KatasPage } from './katas';

const response = (semantic: SearchResponse['semantic']): SearchResponse => ({
  semantic,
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
    expect(req.request.params.get('limit')).toBe('50');
    expect(req.request.params.has('forMe')).toBe(false); // signed out: never sent
    req.flush(response('used'));
    await settle(fixture);
    expect(el.textContent).toContain('Worker pool with channels');
    expect(el.textContent).toContain('alice · v1.2.0 · go · concurrency · beginner · MIT');
    expect(el.textContent).toContain('45 min');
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

    it('does not navigate for a difficulty that is not one of the three', async () => {
      const { type, key, nav, input } = await filters({ difficulty: 'beginner' });
      await type('Difficulty', 'expert');
      await key('Difficulty', 'Enter');
      expect(nav).not.toHaveBeenCalled();
      expect(input('Difficulty').value).toBe('beginner');
    });
  });
});
