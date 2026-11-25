import { Component, computed, input } from '@angular/core';

/** "3h"-style age of an ISO timestamp, with the absolute time in `title`. */
@Component({
  selector: 'kt-relative-time',
  template: `<time [attr.datetime]="value()" [title]="absolute()">{{ relative() }}</time>`,
})
export class RelativeTime {
  readonly value = input.required<string>();
  protected readonly absolute = computed(() => new Date(this.value()).toLocaleString());
  // ponytail: computed once per value, not ticking; a page open for hours shows a stale age.
  protected readonly relative = computed(() => relative(new Date(this.value()), new Date()));
}

export function relative(then: Date, now: Date): string {
  const s = Math.round((now.getTime() - then.getTime()) / 1000);
  if (s < 60) return 'just now';
  if (s < 3600) return `${Math.floor(s / 60)}m`;
  if (s < 86400) return `${Math.floor(s / 3600)}h`;
  if (s < 30 * 86400) return `${Math.floor(s / 86400)}d`;
  return then.toLocaleDateString();
}
