import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { Tooltip } from '../tooltip';

export type TimeMode = 'relative' | 'date' | 'datetime' | 'month';

const parts = (d: Date): Record<string, string> =>
  Object.fromEntries(
    new Intl.DateTimeFormat('en', { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hourCycle: 'h23' })
      .formatToParts(d)
      .map((p) => [p.type, p.value]),
  );

/** "2026-11-25" (date) or "2026-11-25 14:03" (datetime), local time zone. */
export function formatDate(d: Date, withTime = false): string {
  const p = parts(d);
  const date = `${p['year']}-${p['month']}-${p['day']}`;
  return withTime ? `${date} ${p['hour']}:${p['minute']}` : date;
}

/** "Dec 2019", local time zone. */
export const formatMonth = (d: Date): string => new Intl.DateTimeFormat('en', { month: 'short', year: 'numeric' }).format(d);

const rtf = new Intl.RelativeTimeFormat('en', { numeric: 'auto' });

/** "just now", "5 minutes ago", "3 hours ago", "yesterday", "12 days ago", then the date. */
export function formatRelative(then: Date, now: Date): string {
  const s = Math.round((now.getTime() - then.getTime()) / 1000);
  if (Math.abs(s) < 60) return 'just now';
  if (Math.abs(s) < 3600) return rtf.format(-Math.trunc(s / 60), 'minute');
  if (Math.abs(s) < 86400) return rtf.format(-Math.trunc(s / 3600), 'hour');
  if (Math.abs(s) < 30 * 86400) return rtf.format(-Math.trunc(s / 86400), 'day');
  return formatDate(then);
}

/**
 * <kt-time [value]="a.createdAt" mode="date" />: a <time datetime> in the chosen form with the other
 * form as tooltip; null shows "—".
 */
@Component({
  selector: 'kt-time',
  imports: [Tooltip],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (date(); as d) {
      <time class="kit-num" [attr.datetime]="value()" [ktTooltip]="tip()">{{ text() }}</time>
    } @else {
      —
    }
  `,
})
export class Time {
  readonly value = input.required<string | null | undefined>();
  readonly mode = input<TimeMode>('relative');

  protected readonly date = computed(() => {
    const v = this.value();
    const d = v ? new Date(v) : null;
    return d && !isNaN(d.getTime()) ? d : null;
  });
  // ponytail: computed once per value, not ticking; a page open for hours shows a stale age.
  protected readonly text = computed(() => this.format(this.mode()));
  protected readonly tip = computed(() => this.format(this.mode() === 'relative' ? 'datetime' : this.mode() === 'month' ? 'date' : 'relative'));

  private format(mode: TimeMode): string {
    const d = this.date();
    if (!d) return '';
    if (mode === 'month') return formatMonth(d);
    return mode === 'relative' ? formatRelative(d, new Date()) : formatDate(d, mode === 'datetime');
  }
}
