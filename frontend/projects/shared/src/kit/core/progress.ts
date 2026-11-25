import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

/** <kt-progress [value]="2" [max]="3" label="Steps done" />: a thin pill bar, read as "2 of 3". */
@Component({
  selector: 'kt-progress',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    role: 'progressbar',
    'aria-valuemin': '0',
    '[attr.aria-valuenow]': 'value()',
    '[attr.aria-valuemax]': 'max()',
    '[attr.aria-valuetext]': 'value() + " of " + max()',
    '[attr.aria-label]': 'label() || null',
  },
  template: `<span class="fill" [style.width.%]="percent()"></span>`,
  styles: `
    :host { display: block; height: 6px; overflow: hidden; background: var(--color-surface-sunken); border: 1px solid var(--color-border); border-radius: var(--radius-pill); }
    .fill { display: block; height: 100%; background: var(--color-primary); border-radius: inherit; transition: width var(--transition-fast); }
  `,
})
export class Progress {
  readonly value = input.required<number>();
  readonly max = input.required<number>();
  readonly label = input<string>();
  protected readonly percent = computed(() => (this.max() > 0 ? Math.min(100, Math.max(0, (this.value() / this.max()) * 100)) : 0));
}
