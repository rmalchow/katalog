import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  afterRenderEffect,
  booleanAttribute,
  inject,
  input,
  viewChild,
} from '@angular/core';
import { Icon } from '../icon';

let nextId = 0;

/**
 * <kt-field label="Handle" hint="…" [error]="handleError()" required><input formControlName="handle" /></kt-field>:
 * a labelled form field around one native input, select or textarea. After each render it gives the
 * control an id (if it has none), points the label at it, and sets aria-describedby (hint, error),
 * aria-invalid (while error is set) and aria-required.
 */
@Component({
  selector: 'kt-field',
  imports: [Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '[class.wide]': 'wide()' },
  template: `
    <label #lbl>{{ label() }}@if (required()) { <span class="req" aria-hidden="true">*</span> }</label>
    <ng-content />
    @if (hint(); as h) { <p class="hint" [id]="id + '-hint'">{{ h }}</p> }
    @if (error(); as e) { <p class="error" [id]="id + '-error'"><kt-icon name="alert" />{{ e }}</p> }
  `,
  styles: `
    :host { display: flex; flex-direction: column; gap: var(--space-1); min-width: 0; }
    label { color: var(--color-text-muted); font-size: var(--font-size-s); font-weight: 500; }
    .req { margin-left: 2px; color: var(--color-danger); }
    p { margin: 0; font-size: var(--font-size-s); }
    .hint { color: var(--color-text-muted); }
    .error { display: flex; align-items: center; gap: var(--space-1); color: var(--color-danger); }
  `,
})
export class Field {
  readonly label = input.required<string>();
  readonly hint = input<string | null>();
  readonly error = input<string | null>();
  readonly required = input(false, { transform: booleanAttribute });
  readonly wide = input(false, { transform: booleanAttribute });

  protected readonly id = `kt-field-${nextId++}`;
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly lbl = viewChild.required<ElementRef<HTMLLabelElement>>('lbl');

  constructor() {
    afterRenderEffect({
      write: () => {
        const hint = this.hint();
        const error = this.error();
        const required = this.required();
        const control = this.host.querySelector<HTMLElement>('input, select, textarea');
        if (!control) return;
        control.id ||= `${this.id}-control`;
        this.lbl().nativeElement.htmlFor = control.id;
        const describedBy = [hint && `${this.id}-hint`, error && `${this.id}-error`].filter(Boolean).join(' ');
        setAttr(control, 'aria-describedby', describedBy || null);
        setAttr(control, 'aria-invalid', error ? 'true' : null);
        setAttr(control, 'aria-required', required ? 'true' : null);
      },
    });
  }
}

function setAttr(el: HTMLElement, name: string, value: string | null): void {
  if (value === null) el.removeAttribute(name);
  else el.setAttribute(name, value);
}
