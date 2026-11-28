import { ChangeDetectionStrategy, Component, DestroyRef, ElementRef, afterNextRender, computed, inject, input, signal } from '@angular/core';
import { Tooltip } from '../tooltip';

export interface BarSeries {
  key: string;
  label: string;
  /** Any CSS colour; defaults to `var(--chart-N)` by position (validated order, never cycled). */
  color?: string;
}

export interface BarGroup {
  label: string;
  values: Readonly<Record<string, number>>;
}

const PLOT = 140;
const TOP = 8;
const BOTTOM = 22; // group labels
const LEFT = 28; // value ticks: the least room, widened for longer tick labels ("$0.05", "500k")
const CHAR = 6.5; // px per tick character at --font-size-xs, an estimate for the left margin
const GAP = 2; // surface gap between stacked segments

/**
 * Smallest of 1, 2, 5 × 10ⁿ that is ≥ m, also below 1 (0.05, 0.1, 0.2, …: a cost chart of cents is not flat,
 * ai-usage-limits Decision 12); 0 (an empty chart) is 1.
 */
export function niceMax(m: number): number {
  if (!(m > 0)) return 1;
  const p = 10 ** Math.floor(Math.log10(m));
  // toPrecision drops float noise (3 × 0.1 = 0.30000000000000004) so 0.2 stays 0.2.
  return [1, 2, 5, 10].map((f) => Number((f * p).toPrecision(12))).find((v) => v >= m)!;
}

/** The scale's ticks: 0, the middle where it is a round number (2, 10, 20, … and every fraction), and the top. */
export function niceTicks(max: number): number[] {
  const mid = Number.isInteger(max) ? max % 2 === 0 : true;
  return mid ? [0, Number((max / 2).toPrecision(12)), max] : [0, max];
}

/**
 * <kt-stacked-bars label="Last 12 weeks" [series]="kinds" [groups]="weeks" />: one bar per group, its
 * segments stacked bottom-up in series order, a legend, a hover tooltip per bar, and a visually hidden
 * table with the same numbers as the text alternative (the SVG itself is aria-hidden).
 */
@Component({
  selector: 'kt-stacked-bars',
  imports: [Tooltip],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <svg [attr.width]="width()" [attr.height]="height" aria-hidden="true">
      @for (t of chart().ticks; track t.v) {
        <line class="grid" [attr.x1]="chart().left" [attr.x2]="width()" [attr.y1]="t.y" [attr.y2]="t.y" />
        <text class="tick" [attr.x]="chart().left - 6" [attr.y]="t.y + 4">{{ t.text }}</text>
      }
      @for (b of chart().bars; track $index) {
        <g>
          @for (s of b.segments; track s.key) {
            <rect [attr.x]="b.x" [attr.y]="s.y" [attr.width]="b.w" [attr.height]="s.h" [attr.fill]="s.color" />
          }
          @if (b.showLabel) { <text class="group" [attr.x]="b.x + b.w / 2" [attr.y]="height - 6">{{ b.label }}</text> }
          <rect class="hit" [attr.x]="b.band" [attr.y]="top" [attr.width]="b.bandW" [attr.height]="plot" [ktTooltip]="b.text" />
        </g>
      }
    </svg>
    <ul class="legend" [style.padding-left.px]="chart().left">
      @for (s of colored(); track s.key) { <li><span class="swatch" [style.background]="s.color"></span>{{ s.label }}</li> }
    </ul>
    <!-- Hidden on a wrapper: a <caption> lives in the table wrapper box and escapes the table's own clip in Chrome. -->
    <div class="visually-hidden"><table>
      <caption>{{ label() }}</caption>
      <thead><tr><th scope="col">Group</th>@for (s of series(); track s.key) { <th scope="col">{{ s.label }}</th> }<th scope="col">Total</th></tr></thead>
      <tbody>
        @for (g of groups(); track $index) {
          <tr>
            <th scope="row">{{ g.label }}</th>
            @for (s of series(); track s.key) { <td>{{ format()(g.values[s.key] || 0) }}</td> }
            <td>{{ format()(chart().bars[$index].total) }}</td>
          </tr>
        }
      </tbody>
    </table></div>
  `,
  styles: `
    :host { display: block; position: relative; min-width: 0; }
    svg { display: block; }
    .grid { stroke: var(--color-border); stroke-width: 1px; }
    .tick, .group { font-size: var(--font-size-xs); fill: var(--color-text-muted); }
    .tick { text-anchor: end; }
    .group { text-anchor: middle; }
    .hit { fill: transparent; }
    .hit:hover { fill: color-mix(in srgb, var(--color-text) 6%, transparent); }
    .legend { display: flex; flex-wrap: wrap; gap: var(--space-1) var(--space-3); margin: var(--space-2) 0 0; padding: 0;
              list-style: none; font-size: var(--font-size-s); color: var(--color-text); }
    .legend li { display: inline-flex; align-items: center; gap: var(--space-1); }
    .swatch { display: inline-block; width: 10px; height: 10px; border-radius: 2px; }
  `,
})
export class StackedBars {
  /** Names the chart: the table caption. */
  readonly label = input.required<string>();
  readonly series = input.required<readonly BarSeries[]>();
  readonly groups = input.required<readonly BarGroup[]>();
  /** Prints a value in the ticks, the tooltips and the table (`$0.05`, `512k`); the default prints it raw. */
  readonly format = input<(v: number) => string>(String);

  protected readonly height = TOP + PLOT + BOTTOM;
  protected readonly top = TOP;
  protected readonly plot = PLOT;
  /** Drawn at the host's pixel width (ResizeObserver), so text never scales. */
  protected readonly width = signal(480);

  protected readonly colored = computed(() => this.series().map((s, i) => ({ ...s, color: s.color ?? `var(--chart-${i + 1})` })));

  protected readonly chart = computed(() => {
    const series = this.colored();
    const groups = this.groups();
    const totals = groups.map((g) => series.reduce((s, x) => s + (g.values[x.key] || 0), 0));
    const max = niceMax(Math.max(0, ...totals));
    const format = this.format();
    const tickValues = niceTicks(max);
    const tickTexts = tickValues.map((v) => format(v));
    const left = Math.max(LEFT, Math.ceil(Math.max(...tickTexts.map((t) => t.length)) * CHAR + 8));
    const band = (this.width() - left) / Math.max(1, groups.length);
    const w = Math.max(4, Math.min(32, band * 0.6));
    const labelEvery = Math.ceil(44 / band); // keep group labels from colliding
    const base = TOP + PLOT;
    const bars = groups.map((g, i) => {
      let y = base;
      const segments = series
        .map((s) => ({ key: s.key, color: s.color, v: g.values[s.key] || 0 }))
        .filter((s) => s.v > 0)
        .map((s, k, all) => {
          const h = (s.v / max) * PLOT;
          y -= h;
          const gap = k < all.length - 1 ? Math.min(GAP, h / 2) : 0; // gap only between segments
          return { key: s.key, color: s.color, y: y + gap, h: h - gap };
        });
      const parts = series.filter((s) => g.values[s.key]).map((s) => `${format(g.values[s.key])} ${s.label}`);
      return {
        label: g.label,
        total: totals[i],
        x: left + i * band + (band - w) / 2,
        w,
        band: left + i * band,
        bandW: band,
        segments,
        showLabel: (groups.length - 1 - i) % labelEvery === 0, // the latest group always keeps its label
        text: `${g.label} · ${parts.length ? parts.join(' · ') : 'none'}`,
      };
    });
    const ticks = tickValues.map((v, i) => ({ v, text: tickTexts[i], y: base - (v / max) * PLOT }));
    return { bars, ticks, left: left };
  });

  constructor() {
    const host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
    const destroyRef = inject(DestroyRef);
    afterNextRender(() => {
      if (typeof ResizeObserver === 'undefined') return;
      const ro = new ResizeObserver(([e]) => {
        const w = Math.floor(e.contentRect.width);
        if (w > 0) this.width.set(w);
      });
      ro.observe(host);
      destroyRef.onDestroy(() => ro.disconnect());
    });
  }
}
