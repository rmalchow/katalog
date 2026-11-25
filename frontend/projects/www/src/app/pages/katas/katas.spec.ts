import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { Session, type Me, type SearchResponse } from '@katalog/shared';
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
});
