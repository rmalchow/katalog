import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { Theme, type ThemeChoice } from '../../theme';
import { Icon } from '../icon';
import type { IconName } from '../icons';
import { Tooltip } from '../tooltip';

const ICON: Record<ThemeChoice, IconName> = { system: 'system', light: 'sun', dark: 'moon' };

/** Cycles System → Light → Dark; the icon shows the current choice. */
@Component({
  selector: 'kt-theme-button',
  imports: [Icon, Tooltip],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <button type="button" [attr.aria-label]="text()" [ktTooltip]="text()" (click)="theme.next()">
      <kt-icon [name]="icon()" />
    </button>
  `,
  styles: `
    button {
      width: var(--control-height);
      padding: 0;
      color: inherit;
      background: transparent;
      border-color: transparent;
    }
    button:hover { background: var(--color-surface-hover); color: inherit; }
  `,
})
export class ThemeButton {
  protected readonly theme = inject(Theme);
  protected readonly icon = computed(() => ICON[this.theme.choice()]);
  protected readonly text = computed(
    () => `Theme: ${this.theme.label()}. Switch to ${this.theme.label(this.theme.following())}.`,
  );
}
