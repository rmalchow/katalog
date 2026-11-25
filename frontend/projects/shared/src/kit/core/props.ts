import { ChangeDetectionStrategy, Component, input } from '@angular/core';
import { Identifier } from './identifier';

export interface Prop {
  label: string;
  value: string | number | null | undefined;
  mono?: boolean;
  copy?: boolean;
}

/** <kt-props [items]="…" [columns]="2" />: a label/value grid; one column below 32rem; null shows "—". */
@Component({
  selector: 'kt-props',
  imports: [Identifier],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '[style.--kit-props-cols]': 'columns()' },
  template: `
    <dl>
      @for (p of items(); track p.label) {
        <div>
          <dt>{{ p.label }}</dt>
          <dd>
            @if (p.value == null || p.value === '') {
              —
            } @else if (p.copy) {
              <kt-identifier [value]="'' + p.value" [label]="p.label" copy />
            } @else {
              <span [class.kit-mono]="p.mono">{{ p.value }}</span>
            }
          </dd>
        </div>
      }
    </dl>
  `,
  styles: `
    :host { display: block; container-type: inline-size; }
    dl { display: grid; grid-template-columns: repeat(var(--kit-props-cols, 2), minmax(0, 1fr)); gap: var(--space-3) var(--space-4); margin: 0; }
    dt { font-size: var(--font-size-s); color: var(--color-text-muted); }
    dd { margin: 0; overflow-wrap: anywhere; }
    @container (max-width: 32rem) { dl { grid-template-columns: minmax(0, 1fr); } }
  `,
})
export class Props {
  readonly items = input.required<readonly Prop[]>();
  readonly columns = input<1 | 2 | 3>(2);
}
