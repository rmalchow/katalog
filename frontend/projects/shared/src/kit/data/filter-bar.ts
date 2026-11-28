import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  OnDestroy,
  ViewEncapsulation,
  booleanAttribute,
  input,
  model,
  output,
  viewChild,
} from '@angular/core';
import { Action } from '../core/action';
import { Icon } from '../icon';

/** Typing commits this long after the last keystroke. */
export const SEARCH_DEBOUNCE_MS = 300;

/**
 * <kt-filter-bar band [active]="hasFilters()" (clear)="clearFilters()">: a wrapping row of filter
 * controls with a trailing "Clear" that is always rendered (hidden while not active, so nothing shifts) and,
 * when given, a `kt-pager top` that always ends at the right edge.
 * Comboboxes in it share the free width (flex 1 1 10rem) and keep it whatever their value or focus.
 * Unencapsulated so projected selects get the compact look; rules are scoped under kt-filter-bar.
 */
@Component({
  selector: 'kt-filter-bar',
  imports: [Action],
  changeDetection: ChangeDetectionStrategy.OnPush,
  encapsulation: ViewEncapsulation.None,
  host: { role: 'search' },
  template: `
    <ng-content />
    <button ktAction class="kt-filter-clear" kind="text" type="button" icon="close"
            [style.visibility]="active() ? null : 'hidden'" [attr.tabindex]="active() ? null : -1"
            [attr.aria-hidden]="active() ? null : 'true'" (click)="clear.emit()">Clear</button>
  `,
  styles: `
    kt-filter-bar { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2) var(--space-3); }
    kt-filter-bar select { width: auto; }
    /* Comboboxes share the free width equally and never size to their value: committing, clearing,
       focusing or blurring one leaves every control in the bar where it was. */
    kt-filter-bar kt-combobox { flex: 1 1 10rem; }
    /* Toggles, segmented choices and labelled fields (dates) keep their full width: never squeezed or clipped. */
    kt-filter-bar > [ktToggle], kt-filter-bar > kt-segmented, kt-filter-bar > label { flex: none; max-width: 100%; }
    /* Clear follows the filters; without a top pager it sits at the right end of the bar. */
    kt-filter-bar .kt-filter-clear { order: 1; }
    kt-filter-bar:not(:has(> kt-pager[top])) .kt-filter-clear { margin-left: auto; }
    /* The list's page controls, at the right end of the bar, clearly apart from the filters: on the filters'
       row while it has room, otherwise at the right end of a row of their own (drop-bulk-recheck Decision 4). */
    kt-filter-bar kt-pager[top] {
      order: 2; flex: none; margin-left: auto; padding-left: var(--space-4); border-left: 1px solid var(--color-border);
    }
  `,
})
export class FilterBar {
  readonly active = input(false, { transform: booleanAttribute });
  readonly clear = output<void>();
}

/**
 * <kt-search-input label="Search users" [(value)]="q" (committed)="apply()" />: a search box that
 * commits on Enter or 300 ms after typing stops; Escape and × clear it (and commit).
 */
@Component({
  selector: 'kt-search-input',
  imports: [Action, Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kt-icon name="search" />
    <input #box type="text" enterkeyhint="search" autocomplete="off" [attr.aria-label]="label()" [placeholder]="placeholder()"
           [value]="value()" (input)="typed(box.value)" (keydown.enter)="$event.preventDefault(); commit()"
           (keydown.escape)="reset($event)" />
    @if (value()) {
      <button ktAction kind="icon" type="button" icon="close" [aria-label]="'Clear ' + label()" (click)="reset()"></button>
    }
  `,
  styles: `
    :host { position: relative; display: inline-flex; align-items: center; min-width: min(16rem, 100%); }
    kt-icon { position: absolute; left: var(--space-2); color: var(--color-text-muted); pointer-events: none; }
    input { width: 100%; padding-left: calc(var(--space-2) + 1.5rem); padding-right: var(--control-height); }
    button { position: absolute; right: 0; }
  `,
})
export class SearchInput implements OnDestroy {
  readonly label = input.required<string>();
  readonly placeholder = input('');
  readonly value = model('');
  readonly committed = output<string>();
  private readonly box = viewChild.required<ElementRef<HTMLInputElement>>('box');
  private timer: ReturnType<typeof setTimeout> | undefined;

  protected typed(v: string): void {
    this.value.set(v);
    clearTimeout(this.timer);
    this.timer = setTimeout(() => this.commit(), SEARCH_DEBOUNCE_MS);
  }

  protected commit(): void {
    clearTimeout(this.timer);
    this.committed.emit(this.value());
  }

  protected reset(e?: Event): void {
    if (!this.value()) return;
    e?.stopPropagation(); // an Escape that clears must not also close a surrounding dialog
    this.value.set('');
    this.commit();
    this.box().nativeElement.focus();
  }

  ngOnDestroy(): void {
    clearTimeout(this.timer);
  }
}

/**
 * <button ktToggle [(pressed)]="notPassed">Not passed yet</button>: an independent on/off filter with
 * aria-pressed. For one choice out of several use kt-segmented instead.
 */
@Component({
  selector: 'button[ktToggle]',
  imports: [Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    type: 'button',
    '[attr.aria-pressed]': 'pressed() ? "true" : "false"',
    '(click)': 'pressed.set(!pressed())',
  },
  template: `<span class="box">@if (pressed()) { <kt-icon name="check" /> }</span><ng-content />`,
  styles: `
    :host {
      display: inline-flex;
      align-items: center;
      gap: var(--space-2);
      min-height: var(--control-height);
      padding: 0 var(--space-3);
      font: inherit;
      color: var(--color-text);
      background: var(--color-surface);
      border: 1px solid var(--color-border-strong);
      border-radius: var(--radius-m);
      cursor: pointer;
    }
    :host:hover { background: var(--color-surface-hover); }
    :host:focus-visible { outline: 2px solid var(--color-primary); outline-offset: 1px; }
    :host([aria-pressed='true']) { background: var(--color-primary-selected); border-color: var(--color-primary); }
    .box {
      display: inline-flex;
      align-items: center;
      justify-content: center;
      width: 1rem;
      height: 1rem;
      border: 1px solid var(--color-border-strong);
      border-radius: var(--radius-s);
      background: var(--color-surface);
    }
    :host([aria-pressed='true']) .box { color: var(--color-on-solid); background: var(--color-primary); border-color: var(--color-primary); }
    .box kt-icon { width: 0.75rem; height: 0.75rem; }
  `,
})
export class Toggle {
  readonly pressed = model(false);
}
