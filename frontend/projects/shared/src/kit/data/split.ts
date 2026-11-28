import { ChangeDetectionStrategy, Component, input } from '@angular/core';

/** Which slot a narrow split shows: both stacked, or only one of them. */
export type SplitNarrow = 'both' | 'start' | 'end';

/**
 * <kt-split [narrow]="id ? 'end' : 'start'"><div start>list</div><div end>detail</div></kt-split>:
 * two columns, the [start] one `startWidth` wide. Below 48rem of its own width one column: both
 * slots stacked, or only the one `narrow` names. Each slot is a flex column that may shrink, so a
 * consumer giving the split a height gets two panes that scroll inside it. The split is the
 * container `kt-split`: slot content adapts at the same width with `@container kt-split (max-width: 48rem)`.
 */
@Component({
  selector: 'kt-split',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="split" [attr.data-narrow]="narrow()" [style.--split-start]="startWidth()">
      <div class="start"><ng-content select="[start]" /></div>
      <div class="end"><ng-content select="[end]" /></div>
    </div>
  `,
  styles: `
    :host { display: block; container: kt-split / inline-size; }
    .split {
      display: grid; grid-template-columns: minmax(0, var(--split-start)) minmax(0, 1fr); gap: var(--space-3);
      height: 100%;
    }
    .start, .end { display: flex; flex-direction: column; min-width: 0; min-height: 0; }
    @container kt-split (max-width: 48rem) {
      .split { grid-template-columns: minmax(0, 1fr); height: auto; }
      .split[data-narrow='start'] > .end, .split[data-narrow='end'] > .start { display: none; }
    }
  `,
})
export class Split {
  readonly narrow = input<SplitNarrow>('both');
  readonly startWidth = input('22rem');
}
