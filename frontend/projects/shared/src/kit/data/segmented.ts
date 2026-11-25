import { ChangeDetectionStrategy, Component, ElementRef, computed, inject, input, model } from '@angular/core';

export interface SegmentedOption<T> {
  value: T;
  label: string;
}

/**
 * <kt-segmented label="Show" [options]="[{ value: null, label: 'All' }, …]" [(value)]="state" />:
 * one choice out of a few, as joined buttons with radio-group semantics. Use it when exactly one
 * option applies; use `ktToggle` for independent on/off filters. Roving tabindex: only the checked
 * segment is tabbable; arrow keys move and select (wrapping), Home/End jump to the ends.
 */
@Component({
  selector: 'kt-segmented',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { role: 'radiogroup', '[attr.aria-label]': 'label()', '(keydown)': 'onKey($event)' },
  template: `
    @for (o of options(); track $index) {
      <button type="button" role="radio" [attr.aria-checked]="$index === current()" [tabIndex]="$index === current() ? 0 : -1"
              (click)="select($index)">{{ o.label }}</button>
    }
  `,
  styles: `
    :host { display: inline-flex; }
    button {
      min-height: var(--control-height);
      padding: 0 var(--space-3);
      font: inherit;
      font-size: var(--font-size-m);
      font-weight: 500;
      color: var(--color-text);
      background: var(--color-surface);
      border: 1px solid var(--color-border-strong);
      border-radius: 0;
      cursor: pointer;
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
  `,
})
export class Segmented<T> {
  readonly label = input.required<string>();
  readonly options = input.required<SegmentedOption<T>[]>();
  readonly value = model<T>();

  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  /** Index of the checked option; the first one when the value matches none (it stays tabbable). */
  protected readonly current = computed(() => Math.max(0, this.options().findIndex((o) => o.value === this.value())));

  protected select(i: number): void {
    const o = this.options()[i];
    if (o && o.value !== this.value()) this.value.set(o.value);
  }

  protected onKey(e: KeyboardEvent): void {
    const n = this.options().length;
    const step: Record<string, number> = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 };
    let i: number;
    if (e.key in step) i = (this.current() + step[e.key]! + n) % n;
    else if (e.key === 'Home') i = 0;
    else if (e.key === 'End') i = n - 1;
    else return;
    e.preventDefault();
    this.select(i);
    this.host.querySelectorAll('button')[i]?.focus();
  }
}
