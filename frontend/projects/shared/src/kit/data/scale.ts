import { ChangeDetectionStrategy, Component, ElementRef, booleanAttribute, computed, inject, input, model } from '@angular/core';

let nextId = 0;

/**
 * <kt-scale label="How confident are you?" [min]="1" [max]="5" minLabel="Not at all" maxLabel="Very" [(value)]="n" />:
 * a radio group of the integers `min`…`max` as joined buttons. Keyboard as `kt-segmented`: one tabbable
 * button (the chosen one, else the first), arrow keys move and select (wrapping), Home/End jump to the
 * ends. The end labels sit under the ends and describe the group (`aria-describedby`). The buttons wrap
 * on narrow screens.
 */
@Component({
  selector: 'kt-scale',
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="steps" role="radiogroup" [attr.aria-label]="label()" [attr.aria-describedby]="describedBy()"
         [attr.aria-disabled]="disabled() || null" (keydown)="onKey($event)">
      @for (n of values(); track n) {
        <button type="button" role="radio" [attr.aria-checked]="n === value()" [tabIndex]="$index === tabbable() ? 0 : -1"
                [disabled]="disabled()" (click)="select($index)">{{ n }}</button>
      }
    </div>
    @if (minLabel() || maxLabel()) {
      <div class="ends">
        <span [id]="id + '-min'">@if (minLabel()) { <span class="visually-hidden">{{ min() }}: </span>{{ minLabel() }} }</span>
        <span [id]="id + '-max'">@if (maxLabel()) { <span class="visually-hidden">{{ max() }}: </span>{{ maxLabel() }} }</span>
      </div>
    }
  `,
  styles: `
    :host { display: inline-block; max-width: 100%; }
    .steps { display: flex; }
    button {
      flex: 1 0 auto;
      min-width: calc(var(--control-height) + var(--space-2));
      min-height: var(--control-height);
      padding: 0 var(--space-2);
      font-variant-numeric: tabular-nums;
      color: var(--color-text);
      background: var(--color-surface);
      border: 1px solid var(--color-border-strong);
      border-radius: 0;
    }
    button + button { margin-left: -1px; }
    button:first-child { border-radius: var(--radius-m) 0 0 var(--radius-m); }
    button:last-child { border-radius: 0 var(--radius-m) var(--radius-m) 0; }
    button:hover { background: var(--color-surface-hover); }
    button[aria-checked='true'] { position: relative; z-index: 1; color: var(--color-primary); background: var(--color-primary-selected); border-color: var(--color-primary); }
    button:focus-visible {
      position: relative;
      z-index: 2;
      outline: none;
      border-color: var(--color-primary);
      box-shadow: 0 0 0 3px color-mix(in srgb, var(--color-primary) 30%, transparent);
    }
    .ends { display: flex; justify-content: space-between; gap: var(--space-3); margin-top: var(--space-1); font-size: var(--font-size-s); color: var(--color-text-muted); }
    .ends > span:last-child { text-align: right; }
    @media (max-width: 30rem) {
      :host { display: block; }
      .steps { flex-wrap: wrap; gap: var(--space-1); }
      button, button:first-child, button:last-child { border-radius: var(--radius-m); }
      button + button { margin-left: 0; }
    }
  `,
})
export class Scale {
  readonly label = input.required<string>();
  readonly min = input.required<number>();
  readonly max = input.required<number>();
  readonly minLabel = input<string | null>();
  readonly maxLabel = input<string | null>();
  readonly disabled = input(false, { transform: booleanAttribute });
  readonly value = model<number | null>(null);

  protected readonly id = `kt-scale-${nextId++}`;
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;

  protected readonly values = computed(() => {
    const out: number[] = [];
    for (let n = this.min(); n <= this.max(); n++) out.push(n);
    return out;
  });

  /** The chosen button, else the first: the one in the tab order. */
  protected readonly tabbable = computed(() => Math.max(0, this.values().indexOf(this.value() ?? NaN)));

  protected readonly describedBy = computed(() => {
    const ids = [this.minLabel() && `${this.id}-min`, this.maxLabel() && `${this.id}-max`].filter(Boolean);
    return ids.length ? ids.join(' ') : null;
  });

  protected select(i: number): void {
    const n = this.values()[i];
    if (n !== undefined && n !== this.value()) this.value.set(n);
  }

  protected onKey(e: KeyboardEvent): void {
    if (this.disabled()) return;
    const n = this.values().length;
    const buttons = [...this.host.querySelectorAll<HTMLButtonElement>('button')];
    const from = Math.max(0, buttons.indexOf(document.activeElement as HTMLButtonElement));
    const step: Record<string, number> = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 };
    let i: number;
    if (e.key in step) i = (from + step[e.key]! + n) % n;
    else if (e.key === 'Home') i = 0;
    else if (e.key === 'End') i = n - 1;
    else return;
    e.preventDefault();
    this.select(i);
    buttons[i]?.focus();
  }
}
