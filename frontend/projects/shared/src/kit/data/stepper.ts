import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';
import { Icon } from '../icon';
import { Menu } from '../shell/menu';
import type { MenuItem } from '../shell/nav';

export interface StepperStep {
  label: string;
  /** Answered or otherwise complete: a tick instead of an empty circle. */
  done?: boolean;
  /** Marked `*` (and "required" for screen readers). */
  required?: boolean;
  /** A closing step such as "Review": no number, not counted in "3 of 4", set off by a rule. */
  unnumbered?: boolean;
}

/**
 * <kt-stepper label="Questions" noun="Question" [steps]="steps" [current]="i" (select)="go($event)" />:
 * an ordered list of steps as a `nav`, the current one marked `aria-current="step"`. Steps can be
 * visited in any order; `select` emits the chosen index and the parent moves `current`. Below 48rem the
 * list collapses into one "Question 3 of 4" button opening the same steps as a `kt-menu`.
 */
@Component({
  selector: 'kt-stepper',
  imports: [Icon, Menu],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <nav class="list" [attr.aria-label]="label()">
      <ol>
        @for (s of steps(); track $index) {
          <li [class.closing]="s.unnumbered">
            <button type="button" [class.current]="$index === current()" [attr.aria-current]="$index === current() ? 'step' : null"
                    (click)="select.emit($index)">
              <kt-icon class="mark" [class.done]="s.done" [name]="s.done ? 'ok' : 'circle'" />
              @if (s.done) { <span class="visually-hidden">Done: </span> }
              @if (!s.unnumbered) { <span class="num">{{ numbers()[$index] }} </span> }
              <span class="text">{{ s.label }}</span>
              @if (s.required) { <span class="req" aria-hidden="true">*</span><span class="visually-hidden"> (required)</span> }
            </button>
          </li>
        }
      </ol>
    </nav>
    <nav class="compact" [attr.aria-label]="label()">
      <kt-menu [items]="menuItems()" [label]="summary()">
        <span>{{ summary() }}</span><kt-icon name="chevron-down" />
      </kt-menu>
    </nav>
  `,
  styles: `
    :host { display: block; }
    ol { display: flex; flex-direction: column; gap: 2px; margin: 0; padding: 0; list-style: none; }
    li.closing { margin-top: var(--space-2); padding-top: var(--space-2); border-top: 1px solid var(--color-border); }
    button {
      display: flex;
      align-items: center;
      justify-content: flex-start;
      gap: var(--space-2);
      width: 100%;
      min-height: var(--control-height);
      padding: var(--space-1) var(--space-3);
      font-weight: 400;
      text-align: left;
      white-space: normal;
      line-height: 1.3;
      color: var(--color-text);
      background: transparent;
      border-color: transparent;
    }
    button:hover { background: var(--color-surface-hover); }
    button.current { font-weight: 600; color: var(--color-primary); background: var(--color-primary-selected); border-color: var(--color-primary); }
    .mark { color: var(--color-text-muted); }
    .mark.done { color: var(--tone-ok); }
    .num { min-width: 1.25em; color: var(--color-text-muted); font-variant-numeric: tabular-nums; }
    button.current .num { color: inherit; }
    .text { min-width: 0; overflow-wrap: anywhere; }
    .req { color: var(--color-danger); }
    .compact { display: none; }
    .compact kt-menu { display: flex; }
    .compact kt-menu ::ng-deep .trigger { gap: var(--space-2); border-color: var(--color-border-strong); background: var(--color-surface); }
    @media (max-width: 48rem) {
      .list { display: none; }
      .compact { display: block; }
    }
  `,
})
export class Stepper {
  /** The nav's accessible name, e.g. "Questions". */
  readonly label = input('Steps');
  /** The word in the compact button: "Question 3 of 4". */
  readonly noun = input('Step');
  readonly steps = input.required<StepperStep[]>();
  /** Index of the current step in `steps`. */
  readonly current = input(0);
  readonly select = output<number>();

  /** 1-based number per step, counting only numbered steps (unnumbered ones get 0). */
  protected readonly numbers = computed(() => {
    let n = 0;
    return this.steps().map((s) => (s.unnumbered ? 0 : ++n));
  });

  /** "Question 3 of 4", or the label of an unnumbered current step ("Review"). */
  protected readonly summary = computed(() => {
    const steps = this.steps();
    const cur = steps[this.current()];
    const total = steps.filter((s) => !s.unnumbered).length;
    if (!cur) return `${this.noun()}s: ${total}`;
    if (cur.unnumbered) return cur.label;
    return `${this.noun()} ${this.numbers()[this.current()]} of ${total}`;
  });

  protected readonly menuItems = computed((): MenuItem[] =>
    this.steps().map((s, i) => ({
      label: `${s.unnumbered ? '' : `${this.numbers()[i]} `}${s.label}${s.required ? ' *' : ''}`,
      icon: s.done ? 'ok' : 'circle',
      group: this.label(),
      checked: i === this.current(),
      run: () => this.select.emit(i),
    })),
  );
}
