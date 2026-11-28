import {
  ChangeDetectionStrategy, Component, ElementRef, Injector, afterNextRender, booleanAttribute, computed, inject, input, model,
} from '@angular/core';

export interface ChoiceOption {
  value: string;
  /** Plain text, never HTML or Markdown. */
  label: string;
}

/**
 * A choice group's value: one option's value (radios), the free text of "Other" as `{other}` (radios
 * with `other`), the chosen values in option order (checkboxes), or null for nothing chosen.
 */
export type ChoiceValue = string | { other: string } | string[] | null;

let nextId = 0;

/**
 * <kt-choice-group legend="Which have you used?" [options]="opts" multiple [max]="2" [(value)]="v" />: a
 * `fieldset` of native radios (one choice) or checkboxes (`multiple`), styled as `.kit-choices` rows.
 * Keyboard behaviour is the browser's. With `max`, once that many boxes are ticked the others are
 * disabled; a hint "Choose up to 2" describes the group. `other` (radios only) adds an "Other" choice
 * with a text field; its value is `{other: text}`.
 */
@Component({
  selector: 'kt-choice-group',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <fieldset class="kit-choices" [disabled]="disabled()" [attr.aria-describedby]="maxHint() ? id + '-hint' : null">
      <legend [class.visually-hidden]="hideLegend()">{{ legend() }}</legend>
      @if (maxHint(); as h) { <p class="hint" [id]="id + '-hint'">{{ h }}</p> }
      @for (o of options(); track o.value) {
        <label>
          <input [type]="multiple() ? 'checkbox' : 'radio'" [name]="id" [value]="o.value" [checked]="chosen().includes(o.value)"
                 [disabled]="full() && !chosen().includes(o.value)" (change)="toggle(o.value, $event)" />
          <span>{{ o.label }}</span>
        </label>
      }
      @if (other() && !multiple()) {
        <label>
          <input type="radio" [name]="id" value="" [checked]="otherText() !== null" (change)="chooseOther()" />
          <span>{{ otherLabel() }}</span>
        </label>
        @if (otherText() !== null) {
          <input type="text" class="other" autocomplete="off" [attr.aria-label]="otherLabel() + ': your answer'"
                 [maxLength]="otherMaxLength()" [value]="otherText()" (input)="setOther($event)" />
        }
      }
    </fieldset>
  `,
  styles: `
    :host { display: block; }
    .hint { margin: 0; font-size: var(--font-size-s); color: var(--color-text-muted); }
    fieldset > label:has(input:disabled) { cursor: not-allowed; opacity: 0.55; }
    fieldset > label:has(input:disabled):hover { background: var(--color-surface); }
    .other { margin-left: calc(var(--space-3) + 1rem + var(--space-2)); width: calc(100% - var(--space-3) - 1rem - var(--space-2)); }
  `,
})
export class ChoiceGroup {
  readonly legend = input.required<string>();
  /** Keeps the legend for screen readers only, when a heading above already says it. */
  readonly hideLegend = input(false, { transform: booleanAttribute });
  readonly options = input.required<ChoiceOption[]>();
  readonly multiple = input(false, { transform: booleanAttribute });
  /** Checkboxes only: at most this many may be ticked. */
  readonly max = input<number | null>(null);
  /** Radios only: an "Other" choice with a free-text field. */
  readonly other = input(false, { transform: booleanAttribute });
  readonly otherLabel = input('Other');
  readonly otherMaxLength = input(500);
  /** Read-only: every control disabled (the value still shows). */
  readonly disabled = input(false, { transform: booleanAttribute });
  readonly value = model<ChoiceValue>(null);

  protected readonly id = `kt-choice-${nextId++}`;
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly injector = inject(Injector);

  /** The chosen option values (the "Other" text is not one). */
  protected readonly chosen = computed((): string[] => {
    const v = this.value();
    if (Array.isArray(v)) return v;
    return typeof v === 'string' ? [v] : [];
  });

  protected readonly otherText = computed((): string | null => {
    const v = this.value();
    return v !== null && typeof v === 'object' && !Array.isArray(v) ? v.other : null;
  });

  /** Shown only when `max` actually limits the choice. */
  protected readonly maxHint = computed(() => {
    const max = this.max();
    return this.multiple() && max != null && max < this.options().length ? `Choose up to ${max}` : null;
  });

  protected readonly full = computed(() => {
    const max = this.max();
    return this.multiple() && max != null && this.chosen().length >= max;
  });

  protected toggle(value: string, e: Event): void {
    const on = (e.target as HTMLInputElement).checked;
    if (!this.multiple()) {
      if (on) this.value.set(value);
      return;
    }
    const set = new Set(this.chosen());
    if (on) set.add(value);
    else set.delete(value);
    this.value.set(this.options().map((o) => o.value).filter((v) => set.has(v)));
  }

  protected chooseOther(): void {
    if (this.otherText() === null) this.value.set({ other: '' });
    afterNextRender(() => this.host.querySelector<HTMLInputElement>('input.other')?.focus(), { injector: this.injector });
  }

  protected setOther(e: Event): void {
    this.value.set({ other: (e.target as HTMLInputElement).value });
  }
}
