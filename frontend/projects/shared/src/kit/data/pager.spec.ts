import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { List } from './list';
import { PAGER_SLOTS, Pager, pagerSlots, type PagerSlot } from './pager';

/** `· · 1 [2] … 19` style text of a slot list, `[x]` marking `page`. */
const show = (slots: PagerSlot[], page: number) =>
  slots.map((s) => (s.kind === 'empty' ? '·' : s.kind === 'gap' ? '…' : s.page === page ? `[${s.page}]` : String(s.page))).join(' ');

describe('pagerSlots: previous, current, next', () => {
  it.each([
    [1, 1, '· [1] ·'],
    [1, 2, '· [1] 2'],
    [2, 2, '1 [2] ·'],
    [1, 19, '· [1] 2'],
    [10, 19, '9 [10] 11'],
    [19, 19, '18 [19] ·'],
    [100, 150, '99 [100] 101'],
  ])('page %i of %i: %s', (page, pages, expected) => {
    expect(show(pagerSlots(page, pages), page)).toBe(expected);
  });

  it('always has three positions with the current page in the middle, for every page of up to 120 pages', () => {
    for (let pages = 1; pages <= 120; pages++) {
      for (let page = 1; page <= pages; page++) {
        const s = pagerSlots(page, pages);
        expect(s).toHaveLength(PAGER_SLOTS);
        expect(s[1]).toEqual({ kind: 'page', page });
        expect(s[0]).toEqual(page > 1 ? { kind: 'page', page: page - 1 } : { kind: 'empty' });
        expect(s[2]).toEqual(page < pages ? { kind: 'page', page: page + 1 } : { kind: 'empty' });
      }
    }
  });

  it('clamps nonsense to a valid page', () => {
    expect(show(pagerSlots(0, 3), 1)).toBe('· [1] 2');
    expect(show(pagerSlots(9, 3), 3)).toBe('2 [3] ·');
    expect(pagerSlots(1, 0)).toHaveLength(PAGER_SLOTS);
  });
});

@Component({
  imports: [List, Pager],
  template: `
    <kt-list label="Rows" state="ready" [count]="3">
      <li>a</li><li>b</li><li>c</li>
      <kt-pager foot [page]="page()" [pages]="pages()" [size]="size()" [total]="total()" [shown]="shown()" [busy]="busy()"
                (pageChange)="asked.push($event); page.set($event)" (sizeChange)="sized.push($event)" />
    </kt-list>
  `,
})
class Host {
  readonly page = signal(1);
  readonly pages = signal(19);
  readonly size = signal(10);
  readonly total = signal(189);
  readonly shown = signal(10);
  readonly busy = signal(false);
  readonly asked: number[] = [];
  readonly sized: number[] = [];
}

async function setup(init: Partial<{ page: number; pages: number; size: number; total: number; shown: number }> = {}) {
  const f = TestBed.createComponent(Host);
  const h = f.componentInstance;
  if (init.page) h.page.set(init.page);
  if (init.pages) h.pages.set(init.pages);
  if (init.size) h.size.set(init.size);
  if (init.total !== undefined) h.total.set(init.total);
  if (init.shown !== undefined) h.shown.set(init.shown);
  await f.whenStable();
  const el = f.nativeElement as HTMLElement;
  const button = (name: string) => el.querySelector<HTMLButtonElement>(`kt-pager button[aria-label="${name}"]`);
  return { f, h, el, button };
}

describe('Pager', () => {
  it('shows the range and the page controls in a Pagination landmark, without a page-size choice', async () => {
    const { el } = await setup({ page: 2 });
    expect(el.querySelector('kt-pager .range')?.textContent?.trim()).toBe('Showing 11–20 of 189');
    expect(el.querySelector('kt-pager [role=radiogroup]')).toBeNull();
    expect(el.querySelector('kt-pager nav')?.getAttribute('aria-label')).toBe('Pagination');
  });

  it('marks the current page and names every control', async () => {
    const { el, button } = await setup({ page: 10 });
    expect(el.querySelector('kt-pager [aria-current=page]')?.getAttribute('aria-label')).toBe('Page 10');
    expect(el.querySelectorAll('kt-pager [aria-current]')).toHaveLength(1);
    for (const n of ['Previous page', 'Next page', 'Page 9', 'Page 11']) expect(button(n)).not.toBeNull();
    expect(button('Page 1')).toBeNull(); // only previous, current and next are shown
    expect(el.querySelectorAll('kt-pager .gap')).toHaveLength(0);
  });

  it('keeps three positions, with hidden placeholders, whatever the number of pages', async () => {
    for (const pages of [1, 2, 3, 7, 8, 19, 999]) {
      const { el } = await setup({ pages, total: pages * 10 });
      const slots = el.querySelectorAll('kt-pager .slots > .slot');
      expect(slots).toHaveLength(3);
      // Every position, filled or not, carries the fixed-width class (Decision 2).
      for (const s of slots) expect(s.classList.contains('slot')).toBe(true);
      // setup() opens page 1: no previous page, and no next page when there is only one.
      expect(el.querySelectorAll('kt-pager .slot.empty')).toHaveLength(pages === 1 ? 2 : 1);
      for (const e of el.querySelectorAll('kt-pager .slot.empty, kt-pager .slot.gap')) expect(e.getAttribute('aria-hidden')).toBe('true');
    }
  });

  it('disables previous on the first page and next on the last', async () => {
    const first = await setup({ page: 1 });
    expect(first.button('Previous page')!.disabled).toBe(true);
    expect(first.button('Next page')!.disabled).toBe(false);
    const last = await setup({ page: 19 });
    expect(last.button('Previous page')!.disabled).toBe(false);
    expect(last.button('Next page')!.disabled).toBe(true);
  });

  it('emits the page asked for by arrows and numbers, never the current one', async () => {
    const { f, h, button } = await setup({ page: 4 });
    button('Next page')!.click();
    await f.whenStable();
    button('Previous page')!.click();
    await f.whenStable();
    button('Page 3')!.click();
    await f.whenStable();
    expect(button('Page 3')!.getAttribute('aria-current')).toBe('page');
    button('Page 3')!.click(); // current now: no emit
    expect(h.asked).toEqual([5, 4, 3]);
  });


  it('has the compact "page / pages" text for narrow lists, hidden from assistive technology', async () => {
    const { el } = await setup({ page: 3 });
    const c = el.querySelector('kt-pager .compact');
    expect(c?.textContent?.replace(/\s+/g, ' ').trim()).toBe('3 / 19');
    expect(c?.getAttribute('aria-hidden')).toBe('true');
  });

  it('after a page it asked for has rendered, focuses the list and announces "Page 3 of 19"', async () => {
    const { f, h, el, button } = await setup({ page: 2 });
    h.busy.set(true);
    button('Page 3')!.click();
    await f.whenStable();
    const live = el.querySelector('kt-pager [aria-live=polite]')!;
    expect(live.textContent?.trim()).toBe(''); // still fetching
    h.busy.set(false);
    await f.whenStable();
    expect(live.textContent?.trim()).toBe('Page 3 of 19');
    const ul = el.querySelector<HTMLElement>('kt-list > ul')!;
    expect(ul.tabIndex).toBe(-1);
    expect(document.activeElement).toBe(ul);
  });

  it('does not move focus when the page changes from outside (back button, live refresh)', async () => {
    const { f, h, el } = await setup({ page: 1 });
    h.page.set(2);
    await f.whenStable();
    expect(el.querySelector('kt-pager [aria-live=polite]')?.textContent?.trim()).toBe('');
    expect(document.activeElement).not.toBe(el.querySelector('kt-list > ul'));
  });

  it('shows 0–0 of 0 without rows', async () => {
    const { el } = await setup({ total: 0, shown: 0, pages: 1 });
    expect(el.querySelector('kt-pager .range')?.textContent?.trim()).toBe('Showing 0–0 of 0');
  });
});
