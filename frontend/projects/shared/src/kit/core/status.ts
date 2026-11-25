import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import type { StatusEntry, StatusMap } from '../../statuses';
import { Badge } from './badge';

/** <kt-status [value]="a.status" [map]="ATTEMPT_STATUS" />: unknown values show as themselves in neutral, null as "—". */
@Component({
  selector: 'kt-status',
  imports: [Badge],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `<kt-badge [tone]="entry().tone" [icon]="entry().icon">{{ entry().label }}</kt-badge>`,
})
export class Status {
  readonly value = input.required<string | null | undefined>();
  readonly map = input.required<StatusMap>();
  protected readonly entry = computed<StatusEntry>(() => {
    const v = this.value();
    if (v == null) return { label: '—', tone: 'neutral' };
    return Object.hasOwn(this.map(), v) ? this.map()[v] : { label: v, tone: 'neutral' };
  });
}
