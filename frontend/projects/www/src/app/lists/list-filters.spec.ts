import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { ListFilters, atMost, capitalised, minutes, presets } from './list-filters';

/** A helper over plain signals standing in for the router-bound inputs. */
function setup(url: Record<string, string>, q: boolean) {
  TestBed.configureTestingModule({ providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()] });
  const keys = ['q', 'language', 'topic'] as const;
  const v = (k: string) => signal<string | undefined>(url[k]);
  const inputs = { q: v('q'), language: v('language'), topic: v('topic'), state: v('state') };
  const reload = vi.fn();
  const filters = TestBed.runInInjectionContext(
    () =>
      new ListFilters({
        path: () => '/katas/mine',
        form: keys,
        inputs,
        sort: () => url['sort'],
        orders: [{ value: 'newest', label: 'Newest' }, { value: 'title', label: 'Title' }],
        request: (p) => ({ ...p, owner: 'alice' }),
        facets: { endpoint: '/api/v1/katas/facets', q },
        reload,
      }),
  );
  TestBed.tick(); // runs the effect: form filled, reload called
  const nav = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
  return { filters, nav, reload, http: TestBed.inject(HttpTestingController) };
}

describe('ListFilters', () => {
  it('fills the form from the URL and reloads', () => {
    const { filters, reload } = setup({ q: 'pool', language: 'go' }, true);
    expect(filters.form.getRawValue()).toEqual({ q: 'pool', language: 'go', topic: '' });
    expect(reload).toHaveBeenCalledTimes(1);
  });

  it('commits the form with the other keys and the order, without page', () => {
    const { filters, nav } = setup({ q: 'pool', state: 'open', sort: 'title', page: '4' }, true);
    filters.form.controls.language.setValue(' go ');
    filters.form.controls.q.setValue('');
    filters.submit();
    expect(nav).toHaveBeenCalledWith(['/katas/mine'], { queryParams: { language: 'go', state: 'open', sort: 'title' } });
  });

  it('clear keeps the order; the default order stays out of the address', () => {
    const titled = setup({ language: 'go', sort: 'title' }, true);
    titled.filters.clear();
    expect(titled.nav).toHaveBeenCalledWith(['/katas/mine'], { queryParams: { sort: 'title' } });
    titled.filters.sortBy('newest');
    expect(titled.nav).toHaveBeenLastCalledWith(['/katas/mine'], { queryParams: { language: 'go' } });
    expect(titled.filters.query()).toEqual({ language: 'go', sort: 'title' });
    TestBed.resetTestingModule();

    const { filters, nav } = setup({ language: 'go', sort: 'bogus' }, true);
    expect(filters.order()).toBe('newest');
    filters.clear();
    expect(nav).toHaveBeenCalledWith(['/katas/mine'], { queryParams: {} });
  });

  it('a filter change keeps the page size from the address and drops the page', () => {
    const { filters, nav } = setup({ language: 'go' }, true);
    Object.defineProperty(TestBed.inject(Router), 'url', { get: () => '/katas/mine?language=go&page=3&size=20', configurable: true });
    filters.set('state', 'open');
    expect(nav).toHaveBeenCalledWith(['/katas/mine'], { queryParams: { language: 'go', state: 'open', size: '20' } });
  });

  it('set changes one key and keeps the rest', () => {
    const { filters, nav } = setup({ language: 'go', state: 'open' }, true);
    filters.set('state', 'completed');
    expect(nav).toHaveBeenCalledWith(['/katas/mine'], { queryParams: { language: 'go', state: 'completed' } });
    filters.set('state', null);
    expect(nav).toHaveBeenLastCalledWith(['/katas/mine'], { queryParams: { language: 'go' } });
  });

  it('asks for facets with the fixed context and q, never its own field, order or paging', async () => {
    const { filters, http } = setup({ q: 'pool', language: 'go', topic: 'concurrency', sort: 'title', page: '2', size: '20' }, true);
    const got = filters.languages('r');
    const req = http.expectOne((r) => r.url === '/api/v1/katas/facets');
    const p = req.request.params;
    expect([p.get('field'), p.get('term'), p.get('owner'), p.get('q'), p.get('topic'), p.get('limit')]).toEqual(['language', 'r', 'alice', 'pool', 'concurrency', '10']);
    for (const k of ['language', 'sort', 'page', 'size', 'offset']) expect(p.has(k)).toBe(false);
    req.flush({ values: [{ value: 'rust', count: 2 }] });
    expect(await got).toEqual([{ value: 'rust', count: 2 }]);
  });

  it('leaves q out of the facets when not configured', () => {
    const { filters, http } = setup({ q: 'pool' }, false);
    void filters.topics('c');
    expect(http.expectOne((r) => r.url === '/api/v1/katas/facets').request.params.has('q')).toBe(false);
  });

  it('Max minutes: whole numbers 1 to 10000, also as the chip text; presets read as the chip', async () => {
    expect(['30', ' 45 ', '≤ 30 min', '<= 60', '120 min', '007'].map(minutes)).toEqual(['30', '45', '30', '60', '120', '7']);
    expect(['0', '10001', '1.5', 'abc', '', '≤'].map(minutes)).toEqual([null, null, null, null, null, null]);
    expect(atMost('30')).toBe('≤ 30 min');
    expect((await presets('')).map((o) => o.label)).toEqual(['≤ 15 min', '≤ 30 min', '≤ 60 min', '≤ 120 min']);
    expect((await presets('')).map((o) => atMost(o.value))).toEqual((await presets('')).map((o) => o.label));
    expect(capitalised('advanced')).toBe('Advanced');
  });
});
