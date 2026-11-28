import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { type BarGroup, StackedBars, niceMax, niceTicks } from './stacked-bars';

// ai-usage-limits design.md Decision 12: fractional scales and the `format` input (written, not run in the no-testing run).

describe('niceMax', () => {
  it('keeps the 1-2-5 steps from 1 up, as the dashboard uses them', () => {
    expect([1, 2, 3, 7, 10, 11, 42, 180].map(niceMax)).toEqual([1, 2, 5, 10, 10, 20, 50, 200]);
  });

  it('continues the steps below 1 instead of flattening to 1', () => {
    expect([0.03, 0.05, 0.051, 0.12, 0.2, 0.3, 0.9].map(niceMax)).toEqual([0.05, 0.05, 0.1, 0.2, 0.2, 0.5, 1]);
  });

  it('is 1 for an empty chart', () => {
    expect(niceMax(0)).toBe(1);
  });
});

describe('niceTicks', () => {
  it('halves even integer scales as before and every fractional one', () => {
    expect(niceTicks(1)).toEqual([0, 1]);
    expect(niceTicks(5)).toEqual([0, 5]);
    expect(niceTicks(20)).toEqual([0, 10, 20]);
    expect(niceTicks(0.2)).toEqual([0, 0.1, 0.2]);
    expect(niceTicks(0.05)).toEqual([0, 0.025, 0.05]);
  });
});

const usd = (v: number) => `$${v.toFixed(2)}`;

@Component({
  imports: [StackedBars],
  template: `<kt-stacked-bars label="Cost (USD)" [series]="series" [groups]="groups()" [format]="format" />`,
})
class CostHost {
  readonly series = [
    { key: 'review', label: 'Reviews' },
    { key: 'repair', label: 'Repairs' },
  ];
  readonly groups = signal<BarGroup[]>([
    { label: '27 Nov', values: { review: 0.012 } },
    { label: '28 Nov', values: { review: 0.03, repair: 0.004 } },
  ]);
  readonly format = usd;
}

@Component({
  imports: [StackedBars],
  template: `<kt-stacked-bars label="Counts" [series]="series" [groups]="groups" />`,
})
class CountHost {
  readonly series = [{ key: 'n', label: 'n' }];
  readonly groups: BarGroup[] = [{ label: 'a', values: { n: 3 } }];
}

describe('StackedBars format', () => {
  it('a cent-sized chart gets a fractional scale with formatted ticks, table cells and tooltips', async () => {
    const f = TestBed.createComponent(CostHost);
    await f.whenStable();
    const el = f.nativeElement as HTMLElement;
    expect([...el.querySelectorAll('svg text.tick')].map((t) => t.textContent?.trim())).toEqual(['$0.00', '$0.03', '$0.05']);
    const rows = [...el.querySelectorAll('tbody tr')].map((r) => [...r.children].map((c) => c.textContent?.trim()));
    expect(rows).toEqual([
      ['27 Nov', '$0.01', '$0.00', '$0.01'],
      ['28 Nov', '$0.03', '$0.00', '$0.03'],
    ]);
    // The tallest bar (0.034 of 0.05) fills most of the plot instead of a sliver of a 0–1 scale.
    const heights = [...el.querySelectorAll('svg rect:not(.hit)')].map((r) => Number(r.getAttribute('height')));
    expect(heights.reduce((a, b) => a + b, 0)).toBeGreaterThan(80);
  });

  it('without format prints values raw, as the dashboard did', async () => {
    const f = TestBed.createComponent(CountHost);
    await f.whenStable();
    const el = f.nativeElement as HTMLElement;
    expect([...el.querySelectorAll('svg text.tick')].map((t) => t.textContent?.trim())).toEqual(['0', '5']);
    expect([...el.querySelectorAll('tbody td')].map((t) => t.textContent?.trim())).toEqual(['3', '3']);
  });
});
