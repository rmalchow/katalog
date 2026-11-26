import { ChangeDetectionStrategy, Component } from '@angular/core';
import { Icon } from '../icon';

/** "Reconnecting…": the live stream has been gone for a while (design.md Decision 9). */
@Component({
  selector: 'kt-connection-hint',
  imports: [Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { role: 'status' },
  template: `<kt-icon name="refresh" />Reconnecting…`,
  styles: `
    :host {
      display: inline-flex;
      align-items: center;
      gap: var(--space-1);
      color: var(--color-text-muted);
      font-size: var(--font-size-s);
      white-space: nowrap;
    }
  `,
})
export class ConnectionHint {}
