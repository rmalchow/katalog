import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

/** <kt-progress [value]="2" [max]="3" label="Steps done" />: a thin pill bar, read as "2 of 3". `tone="ember"` marks your own open attempt, `ok` a passed one; `warn`/`bad` a meter near or at its limit. */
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
    '[attr.data-tone]': 'tone()',
  },
  template: `<span class="fill" [style.width.%]="percent()"></span>`,
  styles: `
    :host { display: block; height: 6px; overflow: hidden; background: var(--color-surface-sunken); border: 1px solid var(--color-border-strong); border-radius: var(--radius-pill); }
    .fill { display: block; height: 100%; background: var(--color-primary); border-radius: inherit; transition: width var(--transition-fast); }
    :host([data-tone='ember']) .fill { background: var(--color-ember); }
    :host([data-tone='ok']) .fill { background: var(--tone-ok); }
    :host([data-tone='warn']) .fill { background: var(--tone-warn); }
    :host([data-tone='bad']) .fill { background: var(--tone-bad); }
  `,
})
export class Progress {
  readonly value = input.required<number>();
  readonly max = input.required<number>();
  readonly label = input<string>();
  /** `warn` / `bad`: a meter near or at its limit (the AI budget caps, ai-usage-limits Decision 12). */
  readonly tone = input<'primary' | 'ember' | 'ok' | 'warn' | 'bad'>('primary');
  protected readonly percent = computed(() => (this.max() > 0 ? Math.min(100, Math.max(0, (this.value() / this.max()) * 100)) : 0));
}
