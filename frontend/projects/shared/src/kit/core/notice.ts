import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { Icon } from '../icon';
import type { IconName } from '../icons';

export type NoticeTone = 'info' | 'ok' | 'warn' | 'bad';

/**
 * <kt-notice tone="ok" icon="ok">Saved.</kt-notice>: a one-line message on the tone's background.
 * role="status" (polite), or role="alert" for tone bad.
 */
@Component({
  selector: 'kt-notice',
  imports: [Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '[attr.data-tone]': 'tone()', '[attr.role]': 'role()' },
  template: `@if (icon(); as i) { <kt-icon [name]="i" /> }<span><ng-content /></span>`,
  styles: `
    :host {
      display: flex;
      align-items: flex-start;
      gap: var(--space-2);
      margin: 0;
      padding: var(--space-3) var(--space-4);
      color: var(--tone-info);
      background: var(--tone-info-bg);
      border-radius: var(--radius-m);
    }
    :host([data-tone='ok']) { color: var(--tone-ok); background: var(--tone-ok-bg); }
    :host([data-tone='warn']) { color: var(--tone-warn); background: var(--tone-warn-bg); }
    :host([data-tone='bad']) { color: var(--tone-bad); background: var(--tone-bad-bg); }
    kt-icon { flex: none; margin-top: 0.2em; }
  `,
})
export class Notice {
  readonly tone = input<NoticeTone>('info');
  readonly icon = input<IconName>();
  protected readonly role = computed(() => (this.tone() === 'bad' ? 'alert' : 'status'));
}
