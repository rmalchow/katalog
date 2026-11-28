import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { type BarGroup, StackedBars } from './stacked-bars';
import { Heatmap, type HeatmapDay } from './heatmap';
import { Stat } from './stat';

const KINDS = [
  { key: 'started', label: 'started' },
  { key: 'submitted', label: 'submitted' },
  { key: 'passed', label: 'passed' },
];

@Component({
  imports: [Heatmap],
  template: `<kt-heatmap from="2026-11-03" to="2026-11-28" [days]="days()" [kinds]="kinds" />`,
})
class HeatmapHost {
  readonly kinds = KINDS;
  readonly days = signal<HeatmapDay[]>([
    { date: '2026-11-18', started: 1, submitted: 0, passed: 0 },
    { date: '2026-11-20', started: 0, submitted: 2, passed: 0 },
    { date: '2026-11-24', started: 0, submitted: 3, passed: 0 },
    { date: '2026-11-25', started: 1, submitted: 2, passed: 1 },
  ]);
}

async function heatmap() {
  const f = TestBed.createComponent(HeatmapHost);
  await f.whenStable();
  const el = f.nativeElement as HTMLElement;
  const cell = (date: string) => el.querySelector<SVGRectElement>(`[data-date="${date}"]`)!;
  const key = async (k: string) => {
    document.activeElement!.dispatchEvent(new KeyboardEvent('keydown', { key: k, bubbles: true }));
    await f.whenStable();
  };
  return { f, el, cell, key };
}

describe('Heatmap', () => {
  it('draws one cell per day in Monday-first week columns', async () => {
    const { el, cell } = await heatmap();
    expect(el.querySelectorAll('[role=gridcell]').length).toBe(26);
    expect(el.querySelectorAll('[role=row]').length).toBe(7);
    // Tue 3 Nov is the second row of the first column; Mon 9 Nov opens the next column.
    expect(cell('2026-11-03').getAttribute('y')).toBe(String(18 + 14));
    expect(Number(cell('2026-11-09').getAttribute('x'))).toBe(Number(cell('2026-11-03').getAttribute('x')) + 14);
    expect(cell('2026-11-09').getAttribute('y')).toBe('18');
  });

  it('shades by the quartiles of the non-zero day totals', async () => {
    const { cell } = await heatmap();
    // totals 1, 2, 3, 4 → levels 1, 2, 3, 4; empty days 0
    expect(cell('2026-11-03').getAttribute('class')).toBe('l0');
    expect(cell('2026-11-18').getAttribute('class')).toBe('l1');
    expect(cell('2026-11-20').getAttribute('class')).toBe('l2');
    expect(cell('2026-11-24').getAttribute('class')).toBe('l3');
    expect(cell('2026-11-25').getAttribute('class')).toBe('l4');
  });

  it('names the grid with a summary and each cell with its day and counts', async () => {
    const { el, cell } = await heatmap();
    expect(el.querySelector('[role=grid]')?.getAttribute('aria-label'))
      .toBe('10 activities from 2026-11-03 to 2026-11-28, busiest day 2026-11-25 with 4');
    expect(cell('2026-11-25').getAttribute('aria-label')).toBe('Wed 2026-11-25 · 1 started · 2 submitted · 1 passed');
    expect(cell('2026-11-26').getAttribute('aria-label')).toBe('Thu 2026-11-26 · no activity');
  });

  it('is one tab stop moved by arrows (day, week), Home and End', async () => {
    const { el, cell, key } = await heatmap();
    const tabbable = () => [...el.querySelectorAll('[role=gridcell]')].filter((c) => c.getAttribute('tabindex') === '0');
    expect(tabbable().map((c) => c.getAttribute('data-date'))).toEqual(['2026-11-28']);
    cell('2026-11-18').focus();
    await key('ArrowRight');
    expect(document.activeElement).toBe(cell('2026-11-25'));
    expect(tabbable().map((c) => c.getAttribute('data-date'))).toEqual(['2026-11-25']);
    await key('ArrowDown');
    expect(document.activeElement).toBe(cell('2026-11-26'));
    await key('ArrowLeft');
    expect(document.activeElement).toBe(cell('2026-11-19'));
    await key('ArrowUp');
    expect(document.activeElement).toBe(cell('2026-11-18'));
    await key('Home');
    expect(document.activeElement).toBe(cell('2026-11-03'));
    await key('ArrowLeft'); // no earlier week: stays
    expect(document.activeElement).toBe(cell('2026-11-03'));
    await key('End');
    expect(document.activeElement).toBe(cell('2026-11-28'));
  });
});

@Component({
  imports: [StackedBars],
  template: `<kt-stacked-bars label="Last 2 weeks" [series]="series" [groups]="groups" />`,
})
class BarsHost {
  readonly series = [
    { key: 'started', label: 'started' },
    { key: 'published', label: 'published' },
  ];
  readonly groups: BarGroup[] = [
    { label: '16 Nov', values: {} },
    { label: '23 Nov', values: { started: 1, published: 2 } },
  ];
}

describe('StackedBars', () => {
  it('stacks one segment per non-zero series and offers a table with the same numbers', async () => {
    const f = TestBed.createComponent(BarsHost);
    await f.whenStable();
    const el = f.nativeElement as HTMLElement;
    expect(el.querySelector('svg')?.getAttribute('aria-hidden')).toBe('true');
    expect(el.querySelectorAll('svg rect:not(.hit)').length).toBe(2);
    expect([...el.querySelectorAll('svg rect:not(.hit)')].map((r) => r.getAttribute('fill'))).toEqual(['var(--chart-1)', 'var(--chart-2)']);
    expect(el.querySelector('table caption')?.textContent).toBe('Last 2 weeks');
    const rows = [...el.querySelectorAll('tbody tr')].map((r) => [...r.children].map((c) => c.textContent?.trim()));
    expect(rows).toEqual([['16 Nov', '0', '0', '0'], ['23 Nov', '1', '2', '3']]);
    expect([...el.querySelectorAll('.legend li')].map((l) => l.textContent?.trim())).toEqual(['started', 'published']);
  });
});

@Component({ imports: [Stat], template: `<kt-stat [value]="3" label="Katas passed" secondary="all time" />` })
class StatHost {}

describe('Stat', () => {
  it('shows value, label and secondary line', async () => {
    const f = TestBed.createComponent(StatHost);
    await f.whenStable();
    expect((f.nativeElement as HTMLElement).textContent?.replace(/\s+/g, ' ').trim()).toBe('3 Katas passed all time');
  });
});
