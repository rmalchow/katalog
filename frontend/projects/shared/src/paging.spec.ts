import { signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Router, provideRouter } from '@angular/router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { PagedList, parsePage, parseSize, type PageOf } from './paging';

type Row = { id: string };
const rows = (from: number, n: number): Row[] => Array.from({ length: Math.max(0, n) }, (_, i) => ({ id: 'r' + (from + i) }));

/** A fake api of `total` rows; every request is recorded. Inputs are signals standing in for the router's. */
function setup(opts: { total?: number; page?: string; size?: string; maxOffset?: number } = {}) {
  let total = opts.total ?? 23;
  const calls: { offset: number; limit: number }[] = [];
  let fail = false;
  const fetch = async (offset: number, limit: number): Promise<PageOf<Row>> => {
    calls.push({ offset, limit });
    if (fail) throw new Error('502');
    return { rows: rows(offset, Math.min(limit, total - offset)), total };
  };
  const page = signal<string | undefined>(opts.page);
  const size = signal<string | undefined>(opts.size);
  const filter = signal('');
  TestBed.configureTestingModule({ providers: [provideRouter([])] });
  const router = TestBed.inject(Router);
  const nav = vi.spyOn(router, 'navigate').mockResolvedValue(true);
  const list = TestBed.runInInjectionContext(
    () =>
      new PagedList<Row>({
        id: 'test',
        page,
        size,
        watch: () => filter(),
        fetch,
        maxOffset: opts.maxOffset,
        url: () => ({ commands: ['/katas'], queryParams: { q: 'x' } }),
      }),
  );
  const settle = async () => {
    TestBed.tick();
    await new Promise((r) => setTimeout(r));
  };
  return { list, calls, nav, page, size, filter, settle, setTotal: (t: number) => (total = t), fail: (f: boolean) => (fail = f) };
}

beforeEach(() => localStorage.clear());
afterEach(() => localStorage.clear());

describe('parsePage / parseSize', () => {
  it('accepts whole pages from 1 and the sizes 5, 10, 20', () => {
    expect(parsePage('3')).toBe(3);
    for (const bad of ['0', '-1', 'abc', '2.5', '1e2', undefined, '']) expect(parsePage(bad)).toBe(1);
    expect([parseSize('5'), parseSize('10'), parseSize('20')]).toEqual([5, 10, 20]);
    for (const bad of ['50', '0', 'x', undefined]) expect(parseSize(bad)).toBeNull();
  });
});

describe('PagedList (numbered-paging design.md Decision 6)', () => {
  it('fetches the first page: offset 0, limit 10, with the total', async () => {
    const { list, calls, settle } = await setup();
    await settle();
    expect(calls).toEqual([{ offset: 0, limit: 10 }]);
    expect(list.rows().length).toBe(10);
    expect(list.total()).toBe(23);
    expect(list.pages()).toBe(3);
    expect(list.state()).toBe('ready');
  });

  it('opens ?page=3&size=5 with one request at offset 10', async () => {
    const { list, calls, settle } = await setup({ page: '3', size: '5' });
    await settle();
    expect(calls).toEqual([{ offset: 10, limit: 5 }]);
    expect(list.page()).toBe(3);
    expect(list.size()).toBe(5);
  });

  it('ignores an invalid page and size', async () => {
    const { calls, settle } = await setup({ page: 'abc', size: '50' });
    await settle();
    expect(calls).toEqual([{ offset: 0, limit: 10 }]);
  });

  it('size: the address wins over 10; a size remembered earlier is not reapplied (no page-size control)', async () => {
    localStorage.setItem('katalog.pageSize.test', '20');
    const a = await setup();
    await a.settle();
    expect(a.calls.at(-1)).toEqual({ offset: 0, limit: 10 });
    TestBed.resetTestingModule();
    const b = await setup({ size: '5' });
    await b.settle();
    expect(b.calls.at(-1)).toEqual({ offset: 0, limit: 5 });
  });

  it('goTo navigates with page (a history entry) and keeps a non-default size in the address', async () => {
    const { list, nav, settle } = await setup({ size: '20', total: 100 });
    await settle();
    list.goTo(2);
    expect(nav).toHaveBeenLastCalledWith(['/katas'], { queryParams: { q: 'x', page: 2, size: 20 }, replaceUrl: false });
    list.goTo(1);
    expect(nav).toHaveBeenLastCalledWith(['/katas'], { queryParams: { q: 'x', size: 20 }, replaceUrl: false });
  });

  it('setSize remembers the size and shows the first page; 10 stays out of the address', async () => {
    const { list, nav, settle } = await setup({ page: '2' });
    await settle();
    list.setSize(20);
    expect(localStorage.getItem('katalog.pageSize.test')).toBe('20');
    expect(nav).toHaveBeenLastCalledWith(['/katas'], { queryParams: { q: 'x', size: 20 }, replaceUrl: false });
    list.setSize(10);
    expect(nav).toHaveBeenLastCalledWith(['/katas'], { queryParams: { q: 'x' }, replaceUrl: false });
  });

  it('a size that only arrived through the address is not remembered', async () => {
    const { settle } = await setup({ size: '5' });
    await settle();
    expect(localStorage.getItem('katalog.pageSize.test')).toBeNull();
  });

  it('a page change or a filter change fetches exactly once', async () => {
    const { calls, page, filter, settle } = await setup({ total: 50 });
    await settle();
    page.set('2');
    await settle();
    expect(calls.at(-1)).toEqual({ offset: 10, limit: 10 });
    filter.set('go');
    page.set(undefined); // a filter change drops page from the address in the same navigation
    await settle();
    expect(calls).toEqual([{ offset: 0, limit: 10 }, { offset: 10, limit: 10 }, { offset: 0, limit: 10 }]);
  });

  it('a page beyond the last is replaced by the last, without a history entry', async () => {
    const { list, nav, page, settle } = await setup({ page: '9', total: 23 });
    await settle();
    expect(nav).toHaveBeenLastCalledWith(['/katas'], { queryParams: { q: 'x', page: 3 }, replaceUrl: true });
    page.set('3'); // the router binds the replaced address
    await settle();
    expect(list.page()).toBe(3);
    expect(list.rows().map((r) => r.id)).toEqual(['r20', 'r21', 'r22']);
  });

  it('maxOffset: no page beyond the reach of the api; capped tells the page to say so', async () => {
    const { list, calls, nav, settle } = await setup({ page: '80', total: 1234, maxOffset: 500 });
    await settle();
    expect(calls[0]).toEqual({ offset: 500, limit: 10 }); // page 51, never offset 790
    expect(list.last()).toBe(51);
    expect(list.pages()).toBe(124);
    expect(list.capped()).toBe(true);
    expect(nav).toHaveBeenLastCalledWith(['/katas'], { queryParams: { q: 'x', page: 51 }, replaceUrl: true });
  });

  it('refresh refetches the page shown quietly and keeps it on failure', async () => {
    const { list, calls, page, settle, fail } = await setup({ total: 23 });
    await settle();
    page.set('2');
    await settle();
    await list.refresh();
    expect(calls.at(-1)).toEqual({ offset: 10, limit: 10 });
    expect(list.loading()).toBe(false);
    fail(true);
    await list.refresh();
    expect(list.rows().length).toBe(10);
    expect(list.error()).toBeNull();
  });

  it('refresh after the last row of a page vanished falls back to the last page', async () => {
    const { list, nav, page, settle, setTotal } = await setup({ total: 11 });
    await settle();
    page.set('2');
    await settle();
    expect(list.rows().length).toBe(1);
    setTotal(10);
    await list.refresh();
    expect(nav).toHaveBeenLastCalledWith(['/katas'], { queryParams: { q: 'x' }, replaceUrl: true });
  });

  it('a failed load shows the error state; reload retries the same page', async () => {
    const { list, calls, settle, fail } = await setup({ page: '2' });
    fail(true);
    await settle();
    expect(list.state()).toBe('error');
    fail(false);
    await list.reload();
    expect(calls.at(-1)).toEqual({ offset: 10, limit: 10 });
    expect(list.state()).toBe('ready');
  });
});
