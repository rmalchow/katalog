import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { Icon } from '../icon';
import type { IconName } from '../icons';

/**
 * <kt-stat [value]="3" label="Katas passed" secondary="4 longest" />: one headline number with its label.
 * `accent` (a CSS colour, e.g. `var(--chart-3)`) draws a bar along the tile's foot; `tone="ember"` washes the
 * tile in the warm accent and colours the number (the streak, colour-accents design.md Decision 7). Projected
 * content (a small meter) follows the secondary line.
 */
@Component({
  selector: 'kt-stat',
  imports: [Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '[attr.data-tone]': 'tone()', '[style.--stat-accent]': 'accent() ?? null', '[class.accented]': '!!accent() || tone() === "ember"' },
  template: `
    <!-- the spaces keep "3 Katas passed" one phrase for screen readers -->
    <span class="value">@if (icon(); as i) {<kt-icon [name]="i" />}{{ value() }}</span>{{ ' ' }}<span class="label">{{ label() }}</span>
    @if (secondary()) { {{ ' ' }}<span class="secondary">{{ secondary() }}</span> }
    <ng-content />
  `,
  styles: `
    :host {
      position: relative;
      display: flex;
      flex-direction: column;
      gap: var(--space-1);
      padding: var(--space-3) var(--space-4);
      overflow: hidden;
      background: var(--color-surface);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-m);
    }
    :host(.accented)::after { content: ''; position: absolute; inset: auto 0 0 0; height: 3px; background: var(--stat-accent, var(--color-ember)); }
    :host([data-tone='ember']) { background: linear-gradient(160deg, var(--color-ember-subtle), var(--color-surface) 70%); }
    :host([data-tone='ember']) .value { color: var(--color-ember); }
    .value { display: inline-flex; align-items: center; gap: var(--space-1); font-size: var(--font-size-2xl); font-weight: 600; line-height: 1.1; color: var(--color-text); }
    .label { font-size: var(--font-size-s); color: var(--color-text); }
    .secondary { font-size: var(--font-size-xs); color: var(--color-text-muted); }
  `,
})
export class Stat {
  readonly value = input.required<string | number>();
  readonly label = input.required<string>();
  readonly secondary = input<string | null>();
  readonly accent = input<string | null>();
  readonly tone = input<'ember' | null>(null);
  /** A decorative icon before the number (the streak's flame). */
  readonly icon = input<IconName>();
}
