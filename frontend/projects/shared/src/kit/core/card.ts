import { ChangeDetectionStrategy, Component, ViewEncapsulation, input } from '@angular/core';
import { Icon } from '../icon';
import type { IconName } from '../icons';

/**
 * <kt-card heading="Browse katas" icon="kata">text<a ktAction actions …>…</a></kt-card>: a surface
 * whose [actions] sit at the bottom right, so equal-height cards in a grid line their actions up.
 * Grid: put cards in any element with class "kit-cards": the cards of a row stretch to one height, with the
 * page's --section-gap between them, so a row of cards and the sections around it are spaced alike.
 * ponytail: unencapsulated so .kit-cards ships with the card instead of a global partial; the rule
 * only exists once a card has rendered, which is exactly when a grid of cards needs it.
 */
@Component({
  selector: 'kt-card',
  imports: [Icon],
  encapsulation: ViewEncapsulation.None,
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <h2 class="kt-card-head">
      @if (icon(); as i) { <kt-icon [name]="i" /> }
      {{ heading() }}
    </h2>
    <ng-content />
    <div class="kt-card-actions"><ng-content select="[actions]" /></div>
  `,
  styles: `
    .kit-cards { display: grid; grid-template-columns: repeat(auto-fit, minmax(min(16rem, 100%), 1fr)); align-items: stretch; gap: var(--section-gap); }
    kt-card {
      display: flex;
      flex-direction: column;
      gap: var(--space-3);
      padding: var(--section-padding);
      background: var(--color-surface);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-m);
      box-shadow: var(--shadow-section);
    }
    kt-card > p { margin: 0; }
    .kt-card-head { display: flex; align-items: center; gap: var(--space-2); margin: 0; font-size: var(--font-size-l); }
    .kt-card-head > kt-icon { color: var(--color-text-muted); }
    .kt-card-actions { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: var(--space-2); margin-top: auto; }
    .kt-card-actions:empty { display: none; }
  `,
})
export class Card {
  readonly heading = input.required<string>();
  readonly icon = input<IconName>();
}
