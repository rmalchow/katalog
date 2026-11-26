import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { Events, Session, type KataSummary, type LiveEvent, type Me } from '@katalog/shared';
import { MyKatasPage } from './my-katas';

const kata = (id: string, name: string, published: boolean): KataSummary => ({
  id, owner: 'alice', name, draft: !published, title: published ? 'Worker pool with channels' : '',
  latestVersion: published ? { version: 'v1.2.0', commit: '5c0ffee', publishedAt: '2026-11-20T00:00:00Z' } : null,
});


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

async function open() {
  const ev = fakeEvents();
  TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting(), ev.provider] });
  TestBed.inject(Session).me.set({ handle: 'alice' } as Me);
  const fixture = TestBed.createComponent(MyKatasPage);
  await fixture.whenStable();
  return { ev, fixture, http: TestBed.inject(HttpTestingController), el: fixture.nativeElement as HTMLElement };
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

  it('Draft published live: refetches from the start covering the shown rows, keeps loaded-on-request rows', async () => {
    const { ev, fixture, http, el } = await open();
    http.expectOne((r) => r.url === '/api/v1/katas').flush({ katas: Array.from({ length: 50 }, (_, i) => kata(`k${100 - i}`, `d-${i}`, false)) });
    await settle(fixture);
    [...el.querySelectorAll('button')].find((b) => b.textContent?.includes('Load more'))!.click();
    http.expectOne((r) => r.url === '/api/v1/katas').flush({ katas: [kata('k50', 'last', false)] });
    await settle(fixture);

    const done = ev.emit({ type: 'kata.version.published', kata: 'alice/d-0' });
    const req = http.expectOne((r) => r.url === '/api/v1/katas');
    expect(req.request.params.get('limit')).toBe('51');
    expect(req.request.params.has('after')).toBe(false);
    expect(el.textContent).not.toContain('Loading');
    req.flush({ katas: [kata('k100', 'd-0', true), ...Array.from({ length: 50 }, (_, i) => kata(`k${99 - i}`, `d-${i + 1}`, false))] });
    await done;
    http.expectOne('/api/v1/katas/alice/d-0/attempts?limit=1').flush({ started: 0, passed: 0, attempts: [] });
    await settle(fixture);
    expect(el.querySelectorAll('li').length).toBe(51);
    expect(el.querySelector('li a')?.getAttribute('href')).toBe('/katas/alice/d-0');
  });

  it('a failed live refetch keeps the list and shows no error', async () => {
    const { ev, fixture, http, el } = await open();
    http.expectOne((r) => r.url === '/api/v1/katas').flush({ katas: [kata('k1', 'rust-lifetimes', false)] });
    await settle(fixture);
    const done = ev.emit({ type: 'kata.version.published' });
    http.expectOne((r) => r.url === '/api/v1/katas').flush('x', { status: 502, statusText: 'Bad Gateway' });
    await done;
    await settle(fixture);
    expect(el.querySelectorAll('li').length).toBe(1);
    expect(el.querySelector('[role="alert"]')).toBeNull();
  });

  it('an attempt event refetches only the counts of that listed kata', async () => {
    const { ev, fixture, http, el } = await open();
    http.expectOne((r) => r.url === '/api/v1/katas').flush({ katas: [kata('k2', 'a', true), kata('k1', 'b', true)] });
    await settle(fixture);
    http.expectOne('/api/v1/katas/alice/a/attempts?limit=1').flush({ started: 1, passed: 0, attempts: [] });
    http.expectOne('/api/v1/katas/alice/b/attempts?limit=1').flush({ started: 1, passed: 0, attempts: [] });
    await ev.emit({ type: 'attempt.updated', kata: 'bob/other' });
    http.expectNone((r) => r.url.includes('/attempts'));
    await ev.emit({ type: 'attempt.updated', kata: 'alice/b' });
    http.expectNone('/api/v1/katas/alice/a/attempts?limit=1');
    http.expectOne('/api/v1/katas/alice/b/attempts?limit=1').flush({ started: 2, passed: 1, attempts: [] });
    await settle(fixture);
    expect(el.textContent).toContain('2 started · 1 passed');
  });

  it('leads a row with the technology logo, a row without keeps the kata glyph', async () => {
    const { fixture, http, el } = await open();
    const rust = { ...kata('k2', 'rust-lifetimes', true), languages: ['rust'] };
    http.expectOne((r) => r.url === '/api/v1/katas').flush({ katas: [rust, kata('k1', 'draft-one', false)] });
    await settle(fixture);
    http.expectOne('/api/v1/katas/alice/rust-lifetimes/attempts?limit=1').flush({ started: 0, passed: 0, attempts: [] });
    await settle(fixture);
    const rows = [...el.querySelectorAll('li')];
    expect(rows[0].querySelector('kt-tech-icon[data-tech="rust"]')).toBeTruthy();
    expect(rows[1].querySelector('kt-tech-icon')).toBeNull();
    expect(rows[1].querySelector('kt-icon[media]')).toBeTruthy();
  });
});
