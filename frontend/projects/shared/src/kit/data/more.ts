import { ChangeDetectionStrategy, Component, booleanAttribute, input, output } from '@angular/core';
import { Action } from '../core/action';

/** <kt-more foot [shown]="n" [hasMore]="more()" [busy]="busy()" (more)="load(true)" />: the cursor pager. */
@Component({
  selector: 'kt-more',
  imports: [Action],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <span class="muted" aria-live="polite">Showing {{ shown() }}</span>
    @if (hasMore()) {
      <button ktAction type="button" [busy]="busy()" (click)="more.emit()">Load more</button>
    }
  `,
  styles: `:host { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--space-3); min-height: var(--control-height); }`,
})
export class More {
  readonly shown = input(0);
  readonly hasMore = input(false, { transform: booleanAttribute });
  readonly busy = input(false, { transform: booleanAttribute });
  readonly more = output<void>();
}
