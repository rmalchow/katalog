import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { Session, type KataSummary, type Me } from '@katalog/shared';
import { MyKatasPage } from './my-katas';

const kata = (id: string, name: string, published: boolean): KataSummary => ({
  id, owner: 'alice', name, draft: !published, title: published ? 'Worker pool with channels' : '',
  latestVersion: published ? { version: 'v1.2.0', commit: '5c0ffee', publishedAt: '2026-11-20T00:00:00Z' } : null,
});

// The api's Promise resolves after the flush; let it settle, then render.
async function settle(f: { whenStable(): Promise<unknown> }) {
  await new Promise((r) => setTimeout(r));
  await f.whenStable();
}

async function open() {
  TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
  TestBed.inject(Session).me.set({ handle: 'alice' } as Me);
  const fixture = TestBed.createComponent(MyKatasPage);
  await fixture.whenStable();
  return { fixture, http: TestBed.inject(HttpTestingController), el: fixture.nativeElement as HTMLElement };
}

describe('MyKatasPage', () => {
  it('Draft listed: links the published kata, marks the draft without a link, shows counts', async () => {
    const { fixture, http, el } = await open();
    const req = http.expectOne((r) => r.url === '/api/v1/katas');
    expect(req.request.params.get('owner')).toBe('alice');
    expect(req.request.params.get('limit')).toBe('50');
    expect(req.request.params.has('after')).toBe(false);
    req.flush({ katas: [kata('k2', 'go-worker-pool', true), kata('k1', 'rust-lifetimes', false)] });
    await settle(fixture);
    http.expectOne('/api/v1/katas/alice/go-worker-pool/attempts?limit=1').flush({ started: 12, passed: 5, attempts: [] });
    http.expectNone((r) => r.url.includes('rust-lifetimes'));
    await settle(fixture);

    const rows = [...el.querySelectorAll('li')];
    expect(rows.length).toBe(2);
    expect(rows[0].querySelector('a')?.getAttribute('href')).toBe('/katas/alice/go-worker-pool');
    expect(rows[0].textContent).toContain('12 started · 5 passed');
    expect(rows[1].querySelector('a')).toBeNull();
    expect(rows[1].textContent).toContain('rust-lifetimes');
    expect(rows[1].querySelector('kt-badge')?.textContent).toContain('Draft');
    expect(el.textContent).toContain('katalog kata init my-kata');
    expect(el.textContent).not.toContain('Load more');
  });

  it('Load more sends after = the last kata id', async () => {
    const { fixture, http, el } = await open();
    const page = Array.from({ length: 50 }, (_, i) => kata(`k${100 - i}`, `draft-${i}`, false));
    http.expectOne((r) => r.url === '/api/v1/katas').flush({ katas: page });
    await settle(fixture);

    [...el.querySelectorAll('button')].find((b) => b.textContent?.includes('Load more'))!.click();
    const req = http.expectOne((r) => r.url === '/api/v1/katas');
    expect(req.request.params.get('after')).toBe('k51');
    req.flush({ katas: [kata('k50', 'last', false)] });
    await settle(fixture);
    expect(el.querySelectorAll('li').length).toBe(51);
    expect(el.textContent).not.toContain('Load more');
  });

  it('shows the empty state', async () => {
    const { fixture, http, el } = await open();
    http.expectOne((r) => r.url === '/api/v1/katas').flush({ katas: [] });
    await settle(fixture);
    expect(el.textContent).toContain('You have no katas yet');
  });
});
