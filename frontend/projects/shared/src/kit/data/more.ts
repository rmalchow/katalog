import { ChangeDetectionStrategy, Component, booleanAttribute, input, output } from '@angular/core';
import { Action } from '../core/action';

/** <kt-more foot [shown]="n" [total]="t" [hasMore]="more()" [busy]="busy()" (more)="load(true)" />: the cursor pager ("Showing n"), or the offset pager with a total ("Showing n of t"). */
@Component({
  selector: 'kt-more',
  imports: [Action],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <span class="muted" aria-live="polite">Showing {{ shown() }}@if (total() !== null) { of {{ total() }} }</span>
    @if (hasMore()) {
      <button ktAction type="button" [busy]="busy()" (click)="more.emit()">Load more</button>
    }
  `,
  styles: `:host { display: flex; flex-wrap: wrap; align-items: center; justify-content: space-between; gap: var(--space-3); min-height: var(--control-height); }`,
})
export class More {
  readonly shown = input(0);
  readonly total = input<number | null>(null);
  readonly hasMore = input(false, { transform: booleanAttribute });
  readonly busy = input(false, { transform: booleanAttribute });
  readonly more = output<void>();
}
