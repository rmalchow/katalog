import { ChangeDetectionStrategy, Component, booleanAttribute, input } from '@angular/core';
import { Icon } from '../icon';
import type { IconName } from '../icons';

let nextId = 0;

/**
 * <kt-section heading="Tokens" icon="key">: a bordered surface with a heading row ([actions] right)
 * and a body. Sets --kit-bleed so a kt-list inside runs edge to edge.
 */
@Component({
  selector: 'kt-section',
  imports: [Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    role: 'region',
    '[attr.aria-labelledby]': 'id',
    '[class.danger]': 'tone() === "danger"',
    '[class.empty]': 'empty()',
  },
  template: `
    <div class="head">
      @if (icon(); as i) { <kt-icon [name]="i" /> }
      @if (headingLevel() === 3) {
        <h3 [id]="id">{{ heading() }}</h3>
      } @else if (headingLevel() === 1) {
        <h1 [id]="id">{{ heading() }}</h1>
      } @else {
        <h2 [id]="id">{{ heading() }}</h2>
      }
      <div class="actions"><ng-content select="[actions]" /></div>
    </div>
    <ng-content />
  `,
  styles: `
    :host {
      --kit-bleed: var(--section-padding);
      display: flex;
      flex-direction: column;
      gap: var(--space-3);
      padding: var(--section-padding);
      background: var(--color-surface);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-m);
      box-shadow: var(--shadow-section);
    }
    :host(.danger) { border-color: var(--color-danger); }
    :host(.danger) :is(h1, h2, h3) { color: var(--color-danger); }
    :host(.empty) { color: var(--color-text-muted); background: var(--color-surface-sunken); border-style: dashed; box-shadow: none; }
    :host(.empty) :is(h1, h2, h3) { color: var(--color-text-muted); }
    .head { display: flex; align-items: center; gap: var(--space-2); min-height: var(--control-height); }
    .head > kt-icon { color: var(--color-text-muted); }
    h1, h2, h3 { flex: 1; margin: 0; font-size: var(--font-size-l); }
    .actions { display: flex; flex-wrap: wrap; gap: var(--space-2); }
    .actions:empty { display: none; }
    /* A wrapper projected as [actions] (<div actions>…</div>) lays its children out like the slot does. */
    .actions > ::ng-deep [actions] { display: flex; flex-wrap: wrap; gap: var(--space-2); margin: 0; }
    :host > :last-child { margin-bottom: 0; }
  `,
})
export class Section {
  readonly heading = input.required<string>();
  readonly icon = input<IconName>();
  readonly tone = input<'neutral' | 'danger'>('neutral');
  readonly empty = input(false, { transform: booleanAttribute });
  /** `headingLevel="3"` works as a plain attribute; anything but 1 or 3 renders an h2. 1: the section
   * is the whole page (sign-in, sign-up: pages without kt-page), so its heading is the page's h1. */
  readonly headingLevel = input<1 | 2 | 3, unknown>(2, { transform: (v: unknown) => (Number(v) === 3 ? 3 : Number(v) === 1 ? 1 : 2) });
  protected readonly id = `kt-section-${nextId++}`;
}
