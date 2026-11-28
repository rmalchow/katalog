import { ChangeDetectionStrategy, Component, DestroyRef, ElementRef, afterNextRender, computed, inject, input, signal, viewChild } from '@angular/core';
import { Tooltip } from '../tooltip';

/** A day with counts per kind; days missing from `days` count as empty. `Activity['days']` fits. */
export type HeatmapDay = { readonly date: string } & { readonly [kind: string]: number | string };

export interface HeatmapKind {
  key: string;
  label: string;
}

interface Cell {
  date: string;
  row: number;
  x: number;
  y: number;
  total: number;
  level: number;
  name: string;
}

const DAY = 86_400_000;
const PITCH = 14; // 11px cell + 3px gap
const CELL = 11;
const LEFT = 32; // weekday labels
const TOP = 18; // month labels
const MAX_SCALE = 1.6;
const MIN_WEEKS = 8;
const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
const WEEKDAYS = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'];

const toMs = (date: string) => Date.parse(`${date}T00:00:00Z`);
const iso = (ms: number) => new Date(ms).toISOString().slice(0, 10);
/** 0 = Monday … 6 = Sunday. Dates are handled as UTC midnights, so no DST shifts. */
const weekday = (ms: number) => (new Date(ms).getUTCDay() + 6) % 7;

/**
 * <kt-heatmap from="2025-11-24" to="2026-11-28" [days]="activity.days" [kinds]="kinds" />: one square per
 * day, in week columns starting on Monday, shaded 0 (empty) and 1–4 by the quartiles of the non-zero day
 * totals. One tab stop (role grid, roving tabindex): arrows move by day (up/down) and week (left/right),
 * Home/End to the first/last day. The focused or hovered day shows a kt-tooltip with its counts per kind,
 * which is also the cell's accessible name. Never scrolls: it scales to fill its width (up to MAX_SCALE),
 * and when even 1× doesn't fit it shows only the most recent weeks that do.
 */
@Component({
  selector: 'kt-heatmap',
  imports: [Tooltip],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="plot">
        <svg [attr.viewBox]="'0 0 ' + width() + ' ' + height" [attr.width]="width() * scale()" [attr.height]="height * scale()" role="grid" [attr.aria-label]="summary()"
             (keydown)="onKey($event)" (focusin)="onFocus($event)" (focusout)="tip()?.hide()"
             (mouseover)="onHover($event)" (mouseleave)="tip()?.hide()">
          <g aria-hidden="true" class="labels" [style.font-size]="'calc(var(--font-size-xs) / ' + scale() + ')'">
            @for (m of months(); track m.x) { <text [attr.x]="m.x" y="11">{{ m.text }}</text> }
            @for (w of weekdayLabels; track w.row) { <text x="0" [attr.y]="w.y">{{ w.text }}</text> }
          </g>
          @for (row of rows(); track $index) {
            <g role="row">
              @for (c of row; track c.date) {
                <rect role="gridcell" [attr.data-date]="c.date" [attr.x]="c.x" [attr.y]="c.y" width="11" height="11" rx="2"
                      [attr.class]="'l' + c.level" [attr.aria-label]="c.name" [attr.tabindex]="c.date === active()?.date ? 0 : -1" />
              }
            </g>
          }
        </svg>
        <span class="anchor" aria-hidden="true" ktTooltip></span>
    </div>
    <div class="legend" aria-hidden="true">
      Less @for (l of [0, 1, 2, 3, 4]; track l) { <span [class]="'swatch l' + l"></span> } More
    </div>
  `,
  styles: `
    :host { display: block; min-width: 0; }
    .plot { position: relative; width: max-content; max-width: 100%; }
    svg { display: block; }
    /* The SVG scales up to fill its width; the labels' font size is divided by that scale so the text stays
       at the legend's size (set on the group, see the template). */
    .labels text { font-size: inherit; fill: var(--color-text-muted); }
    rect { outline: none; }
    rect:hover { stroke: var(--color-text-muted); stroke-width: 1px; }
    rect:focus-visible { stroke: var(--color-text); stroke-width: 2px; }
    .anchor { position: absolute; width: 11px; height: 11px; pointer-events: none; }
    .legend { display: flex; gap: 3px; align-items: center; justify-content: flex-end; margin-top: var(--space-2);
              font-size: var(--font-size-xs); color: var(--color-text-muted); }
    .swatch { display: inline-block; width: 11px; height: 11px; border-radius: 2px; }
    .l0 { fill: var(--heat-0); background: var(--heat-0); }
    .l1 { fill: var(--heat-1); background: var(--heat-1); }
    .l2 { fill: var(--heat-2); background: var(--heat-2); }
    .l3 { fill: var(--heat-3); background: var(--heat-3); }
    .l4 { fill: var(--heat-4); background: var(--heat-4); }
    .swatch:first-child { margin-left: var(--space-1); }
    .swatch:last-child { margin-right: var(--space-1); }
    @media (forced-colors: active) { rect { stroke: CanvasText; } .l0 { fill: Canvas; } }
  `,
})
export class Heatmap {
  /** First and last day, YYYY-MM-DD (inclusive). */
  readonly from = input.required<string>();
  readonly to = input.required<string>();
  readonly days = input<readonly HeatmapDay[]>([]);
  readonly kinds = input.required<readonly HeatmapKind[]>();

  protected readonly tip = viewChild(Tooltip);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  protected readonly height = TOP + 7 * PITCH;
  protected readonly weekdayLabels = [0, 2, 4].map((row) => ({ row, text: WEEKDAYS[row], y: TOP + row * PITCH + 10 }));

  /** The host's content width in px (ResizeObserver); decides scale and how many weeks fit. */
  private readonly avail = signal(0);

  /** Every day from `from` to `to`, in date order (so ±1 is a day, ±7 a week). */
  private readonly allCells = computed<Cell[]>(() => {
    const from = toMs(this.from());
    const to = toMs(this.to());
    if (Number.isNaN(from) || Number.isNaN(to) || to < from) return [];
    const byDate = new Map(this.days().map((d) => [d.date, d]));
    const start = from - weekday(from) * DAY;
    const out: Cell[] = [];
    for (let ms = from; ms <= to; ms += DAY) {
      const date = iso(ms);
      const day = byDate.get(date);
      const counts = this.kinds().map((k) => ({ label: k.label, n: Number(day?.[k.key]) || 0 })).filter((c) => c.n > 0);
      const row = weekday(ms);
      const total = counts.reduce((s, c) => s + c.n, 0);
      const what = total ? counts.map((c) => `${c.n} ${c.label}`).join(' · ') : 'no activity';
      const col = Math.floor((ms - start) / (7 * DAY));
      out.push({ date, row, x: LEFT + col * PITCH, y: TOP + row * PITCH, total, level: 0, name: `${WEEKDAYS[row]} ${date} · ${what}` });
    }
    // Quartiles of the non-zero totals (nearest rank): a light and a heavy user both see the full ramp.
    const sorted = out.map((c) => c.total).filter((t) => t > 0).sort((a, b) => a - b);
    const q = (p: number) => sorted[Math.ceil(p * sorted.length) - 1] ?? 0;
    const [q1, q2, q3] = [q(0.25), q(0.5), q(0.75)];
    for (const c of out) c.level = c.total === 0 ? 0 : c.total <= q1 ? 1 : c.total <= q2 ? 2 : c.total <= q3 ? 3 : 4;
    return out;
  });

  /** Week columns that fit at 1× (all of them when the width isn't known yet). */
  private readonly fitWeeks = computed(() => {
    const a = this.avail();
    return a > 0 ? Math.max(MIN_WEEKS, Math.floor((a - LEFT - CELL) / PITCH) + 1) : Infinity;
  });

  /** The days shown: the most recent weeks that fit, shifted left so they start at the labels. */
  protected readonly cells = computed<Cell[]>(() => {
    const all = this.allCells();
    const cols = all.length ? (all[all.length - 1].x - LEFT) / PITCH + 1 : 0;
    const drop = Math.max(0, cols - this.fitWeeks());
    if (!drop) return all;
    const minX = LEFT + drop * PITCH;
    return all.filter((c) => c.x >= minX).map((c) => ({ ...c, x: c.x - drop * PITCH }));
  });

  /** Fill the width, but never beyond MAX_SCALE or below 1×. */
  protected readonly scale = computed(() => {
    const a = this.avail();
    return a > 0 ? Math.min(MAX_SCALE, Math.max(1, a / this.width())) : 1;
  });

  protected readonly rows = computed(() => [0, 1, 2, 3, 4, 5, 6].map((r) => this.cells().filter((c) => c.row === r)));
  protected readonly width = computed(() => Math.max(...this.cells().map((c) => c.x), LEFT) + CELL + 1);
  protected readonly months = computed(() => {
    const out: { x: number; text: string }[] = [];
    for (const c of this.cells()) {
      if (!c.date.endsWith('-01')) continue;
      if (out.length && c.x - out[out.length - 1].x < 3 * PITCH) continue; // too close to fit
      out.push({ x: c.x, text: MONTHS[Number(c.date.slice(5, 7)) - 1] });
    }
    return out;
  });

  protected readonly summary = computed(() => {
    const cells = this.allCells();
    const total = cells.reduce((s, c) => s + c.total, 0);
    const busiest = cells.reduce<Cell | null>((b, c) => (c.total > (b?.total ?? 0) ? c : b), null);
    const head = `${total} ${total === 1 ? 'activity' : 'activities'} from ${this.from()} to ${this.to()}`;
    return busiest ? `${head}, busiest day ${busiest.date} with ${busiest.total}` : head;
  });

  /** The roving tab stop: the last focused day, else the last day (today). */
  private readonly focused = signal<string | null>(null);
  protected readonly active = computed(() => {
    const cells = this.cells();
    return cells.find((c) => c.date === this.focused()) ?? cells[cells.length - 1] ?? null;
  });

  constructor() {
    const destroyRef = inject(DestroyRef);
    afterNextRender(() => {
      if (typeof ResizeObserver === 'undefined') return;
      const ro = new ResizeObserver(([e]) => {
        const w = Math.floor(e.contentRect.width);
        if (w > 0) this.avail.set(w);
      });
      ro.observe(this.host);
      destroyRef.onDestroy(() => ro.disconnect());
    });
  }

  protected onKey(e: KeyboardEvent): void {
    const cells = this.cells();
    const i = cells.indexOf(this.active()!);
    const step: Record<string, number> = { ArrowUp: -1, ArrowDown: 1, ArrowLeft: -7, ArrowRight: 7 };
    let j: number;
    if (e.key in step) j = i + step[e.key]!;
    else if (e.key === 'Home') j = 0;
    else if (e.key === 'End') j = cells.length - 1;
    else return;
    e.preventDefault();
    if (j < 0 || j >= cells.length) return; // stays put at the edges
    this.focused.set(cells[j].date);
    this.cellEl(cells[j].date)?.focus();
  }

  protected onFocus(e: FocusEvent): void {
    const c = this.cellOf(e.target);
    if (!c) return;
    this.focused.set(c.date);
    this.show(c);
  }

  protected onHover(e: MouseEvent): void {
    const c = this.cellOf(e.target);
    if (c) this.show(c);
  }

  private show(c: Cell): void {
    const tip = this.tip();
    const anchor = this.host.querySelector<HTMLElement>('.anchor');
    if (!tip || !anchor) return;
    const k = this.scale();
    anchor.style.left = `${c.x * k}px`;
    anchor.style.top = `${c.y * k}px`;
    anchor.style.width = anchor.style.height = `${CELL * k}px`;
    tip.setText(c.name);
    tip.show();
  }

  private cellOf(target: EventTarget | null): Cell | undefined {
    const date = (target as Element | null)?.getAttribute?.('data-date');
    return date ? this.cells().find((c) => c.date === date) : undefined;
  }

  private cellEl(date: string): SVGElement | null {
    return this.host.querySelector<SVGElement>(`[data-date="${date}"]`);
  }
}
