import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { Icon } from '../icon';
import type { IconName } from '../icons';

export type BadgeTone = 'neutral' | 'info' | 'ok' | 'warn' | 'bad';

/** <kt-badge tone="ok" icon="ok">Passed</kt-badge>: a pill; the text always carries the meaning. */
@Component({
  selector: 'kt-badge',
  imports: [Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '[attr.data-tone]': 'tone()' },
  template: `@if (icon(); as i) { <kt-icon [name]="i" /> }<ng-content />`,
  styles: `
    :host {
      display: inline-flex;
      align-items: center;
      gap: var(--space-1);
      padding: 0 var(--space-2);
      font-size: var(--font-size-xs);
      font-weight: 500;
      line-height: 1.5rem;
      white-space: nowrap;
      color: var(--tone-neutral);
      background: var(--tone-neutral-bg);
      border-radius: var(--radius-pill);
    }
    :host([data-tone='info']) { color: var(--tone-info); background: var(--tone-info-bg); }
    :host([data-tone='ok']) { color: var(--tone-ok); background: var(--tone-ok-bg); }
    :host([data-tone='warn']) { color: var(--tone-warn); background: var(--tone-warn-bg); }
    :host([data-tone='bad']) { color: var(--tone-bad); background: var(--tone-bad-bg); }
  `,
})
export class Badge {
  readonly tone = input<BadgeTone>('neutral');
  readonly icon = input<IconName>();
}
