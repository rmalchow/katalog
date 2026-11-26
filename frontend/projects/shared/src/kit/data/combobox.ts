import {
  ChangeDetectionStrategy,
  Component,
  ElementRef,
  OnDestroy,
  afterRenderEffect,
  booleanAttribute,
  computed,
  forwardRef,
  inject,
  input,
  output,
  signal,
  viewChild,
} from '@angular/core';
import { NG_VALUE_ACCESSOR, type ControlValueAccessor } from '@angular/forms';
import { CdkConnectedOverlay, CdkOverlayOrigin, type ConnectedPosition } from '@angular/cdk/overlay';
import { Icon } from '../icon';
import { TechIcon } from '../tech/tech-icon';
import { techFor } from '../tech/registry';

export interface ComboOption {
  value: string;
  label?: string;
  count?: number;
}

/** term → options; may return synchronously or a Promise; a rejected Promise = "unavailable". */
export type ComboSource = (term: string) => readonly ComboOption[] | Promise<readonly ComboOption[]>;

/** The source is called this long after the last keystroke. */
export const COMBO_DEBOUNCE_MS = 200;
/** "Loading…" shows only when an answer takes longer than this. */
const LOADING_DELAY_MS = 150;

const POSITIONS: ConnectedPosition[] = [
  { originX: 'start', originY: 'bottom', overlayX: 'start', overlayY: 'top', offsetY: 4 },
  { originX: 'start', originY: 'top', overlayX: 'start', overlayY: 'bottom', offsetY: -4 },
];

let nextId = 0;

/**
 * <kt-combobox label="Language" [source]="languages" [normalize]="slug" formControlName="language"
 * (committed)="submit()" />: a WAI-ARIA combobox (focus stays in the input, the active option is
 * aria-activedescendant) with suggestions from `source` in a CDK overlay. The form value is the
 * committed value: it changes on choosing an option, Enter, Tab on an active option, blur with
 * edited text, Escape on a closed list, or ×; `normalize` returning null reverts the text.
 * writeValue never emits. Keyboard table: search-autocomplete design.md Decision 7.
 * While set and not focused the box is a chip: the visible label hides (it stays the accessible
 * name and becomes the title) and the value shows as `prefix` + `display(value)`; focus shows the raw value.
 */
@Component({
  selector: 'kt-combobox',
  imports: [CdkConnectedOverlay, CdkOverlayOrigin, Icon, TechIcon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  providers: [{ provide: NG_VALUE_ACCESSOR, useExisting: forwardRef(() => Combobox), multi: true }],
  host: { '[class.filled]': '!!value()' },
  template: `
    <div class="box" cdkOverlayOrigin #origin="cdkOverlayOrigin" [class.filled]="value()" [class.disabled]="disabled()"
         [attr.title]="value() ? label() + ': ' + shownValue() : null">
      <label [attr.for]="id + '-input'" [class.visually-hidden]="value()">{{ label() }}</label>
      @if (tech() && value()) { <kt-tech-icon decorative [value]="value()" /> }
      @if (chip() && prefix()) { <span class="prefix" aria-hidden="true">{{ prefix() }}</span> }
      <input #box [id]="id + '-input'" type="text" role="combobox" aria-autocomplete="list"
             autocomplete="off" autocapitalize="none" spellcheck="false" enterkeyhint="done"
             [attr.inputmode]="inputMode()" [attr.aria-expanded]="open()" [attr.aria-controls]="id + '-list'"
             [attr.aria-activedescendant]="open() && active() >= 0 ? id + '-list-' + active() : null"
             [placeholder]="placeholder()" [value]="chip() ? shownValue() : text()" [disabled]="disabled()"
             [attr.size]="value() ? (chip() ? shownValue() : text()).length || 1 : null"
             (input)="typed(box.value)" (keydown)="onKey($event)" (click)="open() || fetch(null)"
             (focus)="focused.set(true)" (blur)="blurred()" />
      @if (value() && !disabled()) {
        <button type="button" class="btn" [attr.aria-label]="'Remove ' + label() + ' filter'"
                (mousedown)="$event.preventDefault()" (click)="clear()"><kt-icon name="close" /></button>
      } @else {
        <button type="button" class="btn" tabindex="-1" [attr.aria-label]="label()" [disabled]="disabled()"
                (mousedown)="$event.preventDefault()" (click)="toggle()"><kt-icon name="chevron-down" /></button>
      }
    </div>
    <ng-template cdkConnectedOverlay [cdkConnectedOverlayOrigin]="origin" [cdkConnectedOverlayOpen]="open()"
                 [cdkConnectedOverlayPositions]="positions" [cdkConnectedOverlayMinWidth]="boxWidth()"
                 [cdkConnectedOverlayDisableClose]="true" (overlayOutsideClick)="outside($event)">
      <div class="list" role="listbox" [id]="id + '-list'" [attr.aria-label]="label()" (mousedown)="$event.preventDefault()">
        @if (loading()) {
          <div class="state">Loading…</div>
        } @else if (status() === 'error') {
          <div class="state">Suggestions unavailable</div>
        } @else if (status() === 'done' && !rows().length) {
          <div class="state">No suggestions</div>
        }
        @for (r of rows(); track $index) {
          <div class="opt" role="option" [id]="id + '-list-' + $index" [attr.aria-selected]="$index === active()"
               (click)="choose($index)">
            <span class="lbl">@if (tech()) { <kt-tech-icon decorative [value]="r.value" /> }<span>{{ r.pre }}@if (r.hit) {<mark>{{ r.hit }}</mark>}{{ r.post }}</span></span>
            @if (r.count !== undefined) { <span class="kit-num count">{{ r.count }}</span> }
          </div>
        }
      </div>
    </ng-template>
    <span class="visually-hidden" aria-live="polite">{{ announcement() }}</span>
  `,
  styles: `
    :host { display: inline-flex; min-width: 0; }
    .box {
      display: flex;
      flex: 1;
      align-items: center;
      gap: var(--space-2);
      min-width: 0;
      height: var(--control-height);
      box-sizing: border-box;
      padding-left: var(--space-3);
      background: var(--color-surface);
      border: 1px solid var(--color-border-strong);
      border-radius: var(--radius-m);
      transition: border-color var(--transition-fast), box-shadow var(--transition-fast);
    }
    .box:focus-within { border-color: var(--color-primary); box-shadow: 0 0 0 3px color-mix(in srgb, var(--color-primary) 30%, transparent); }
    .box.filled { background: var(--color-primary-selected); border-color: var(--color-primary); }
    .box.disabled { background: var(--color-surface-sunken); }
    label { margin: 0; font-size: var(--font-size-xs); font-weight: 500; color: var(--color-text-muted); white-space: nowrap; }
    input {
      flex: 1 1 3rem;
      width: auto;
      min-width: 3rem;
      height: 100%;
      padding: 0;
      background: transparent;
      border: 0;
      border-radius: 0;
    }
    /* A chip sizes to its value (size attribute where field-sizing is unsupported); the page caps it. */
    .filled input { flex: 0 1 auto; min-width: 1ch; field-sizing: content; text-overflow: ellipsis; }
    .prefix { color: var(--color-text-muted); margin-right: calc(-1 * var(--space-2)); }
    input:focus { box-shadow: none; }
    input:disabled { background: transparent; }
    .btn {
      flex: none;
      width: calc(var(--control-height) - 2px);
      height: 100%;
      min-height: 0;
      padding: 0;
      color: var(--color-text-muted);
      background: transparent;
      border: 0;
      border-radius: 0 var(--radius-m) var(--radius-m) 0;
    }
    .btn:hover { color: var(--color-text); background: transparent; }
    .list {
      box-sizing: border-box;
      min-width: 14rem;
      max-height: min(20rem, 50vh);
      overflow-y: auto;
      padding: var(--space-1);
      background: var(--color-surface);
      border: 1px solid var(--color-border);
      border-radius: var(--radius-m);
      box-shadow: var(--shadow-2);
    }
    .opt, .state { display: flex; align-items: center; justify-content: space-between; gap: var(--space-3); padding: var(--space-2) var(--space-3); }
    .opt { border-radius: var(--radius-s); cursor: pointer; }
    .opt:hover { background: var(--color-surface-hover); }
    .opt[aria-selected='true'] { background: var(--color-primary-selected); }
    .state, .count { color: var(--color-text-muted); }
    .lbl { display: inline-flex; align-items: center; gap: var(--space-2); min-width: 0; }
    mark { color: inherit; background: none; font-weight: 700; }
    @media (pointer: coarse) { .opt { min-height: 44px; box-sizing: border-box; } }
  `,
})
export class Combobox implements ControlValueAccessor, OnDestroy {
  readonly label = input.required<string>();
  readonly placeholder = input('Any');
  readonly source = input<ComboSource>(() => []);
  /** Typed text → the value to commit; null = not acceptable (the previous value's text comes back). */
  readonly normalize = input<(text: string) => string | null>((t) => t.trim());
  /** Show the technology logo of each option's value (and of the committed value). */
  readonly tech = input(false, { transform: booleanAttribute });
  readonly inputMode = input<'text' | 'numeric'>('text');
  /** The committed value as the chip shows it (display only, never the form value); default: the
   * tech registry's name with `tech`, else the value itself. */
  readonly display = input<((value: string) => string) | null>(null);
  /** Muted text before the chip's value, e.g. `#` or `@`. */
  readonly prefix = input('');
  /** The new value, whenever a commit changes it. */
  readonly committed = output<string>();

  protected readonly id = `kt-combobox-${nextId++}`;
  protected readonly positions = POSITIONS;
  protected readonly value = signal('');
  protected readonly text = signal('');
  protected readonly open = signal(false);
  protected readonly options = signal<readonly ComboOption[]>([]);
  protected readonly active = signal(-1);
  protected readonly status = signal<'pending' | 'done' | 'error'>('done');
  protected readonly loading = signal(false);
  protected readonly announcement = signal('');
  protected readonly disabled = signal(false);
  protected readonly boxWidth = signal(0);
  protected readonly focused = signal(false);
  /** Set, not focused and not being edited: show the formatted value. */
  protected readonly chip = computed(() => !!this.value() && !this.focused() && this.text() === this.value());
  protected readonly shownValue = computed(() => {
    const v = this.value();
    const f = this.display();
    return f ? f(v) : this.tech() ? techFor(v).label : v;
  });
  protected readonly rows = computed(() => {
    const term = this.text().trim().toLowerCase();
    return this.options().map((o) => {
      const label = o.label ?? o.value;
      const at = term ? label.toLowerCase().indexOf(term) : -1;
      return at < 0
        ? { value: o.value, pre: label, hit: '', post: '', count: o.count }
        : { value: o.value, pre: label.slice(0, at), hit: label.slice(at, at + term.length), post: label.slice(at + term.length), count: o.count };
    });
  });

  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly box = viewChild.required<ElementRef<HTMLInputElement>>('box');
  private seq = 0;
  private debounce: ReturnType<typeof setTimeout> | undefined;
  private loadingTimer: ReturnType<typeof setTimeout> | undefined;
  private onChange: (v: string) => void = () => {};
  private onTouched: () => void = () => {};

  constructor() {
    afterRenderEffect(() => {
      const i = this.active();
      if (this.open() && i >= 0) document.getElementById(`${this.id}-list-${i}`)?.scrollIntoView?.({ block: 'nearest' });
    });
  }

  writeValue(v: string | null): void {
    this.value.set(v ?? '');
    this.text.set(v ?? '');
  }
  registerOnChange(fn: (v: string) => void): void {
    this.onChange = fn;
  }
  registerOnTouched(fn: () => void): void {
    this.onTouched = fn;
  }
  setDisabledState(d: boolean): void {
    this.disabled.set(d);
    if (d) this.close();
  }

  protected typed(t: string): void {
    this.text.set(t);
    this.active.set(-1);
    this.seq++; // answers to earlier text are stale now
    clearTimeout(this.debounce);
    this.debounce = setTimeout(() => this.fetch(null), COMBO_DEBOUNCE_MS);
  }

  /** Opens the list and asks the source for the current text; `want` picks the active option. */
  protected fetch(want: 'first' | 'last' | null): void {
    if (this.disabled()) return;
    clearTimeout(this.debounce);
    clearTimeout(this.loadingTimer);
    const id = ++this.seq;
    this.boxWidth.set((this.host.firstElementChild as HTMLElement).getBoundingClientRect().width);
    this.open.set(true);
    this.status.set('pending');
    this.loadingTimer = setTimeout(() => id === this.seq && this.loading.set(true), LOADING_DELAY_MS);
    new Promise<readonly ComboOption[]>((resolve) => resolve(this.source()(this.text().trim()))).then(
      (opts) => this.answer(id, opts, want),
      () => this.answer(id, null, null),
    );
  }

  private answer(id: number, opts: readonly ComboOption[] | null, want: 'first' | 'last' | null): void {
    if (id !== this.seq) return;
    clearTimeout(this.loadingTimer);
    this.loading.set(false);
    this.status.set(opts ? 'done' : 'error');
    this.options.set(opts ?? []);
    const n = opts?.length ?? 0;
    this.active.set(!n || !want ? -1 : want === 'first' ? 0 : n - 1);
    this.announcement.set(!opts ? 'Suggestions unavailable' : n ? `${n} suggestion${n === 1 ? '' : 's'}` : 'No suggestions');
  }

  protected close(): void {
    clearTimeout(this.debounce);
    clearTimeout(this.loadingTimer);
    this.seq++;
    this.loading.set(false);
    this.open.set(false);
    this.active.set(-1);
  }

  protected toggle(): void {
    if (this.open()) this.close();
    else {
      this.box().nativeElement.focus();
      this.fetch(null);
    }
  }

  /** Normalises `raw` and makes it the value; empty always clears, null from normalize reverts. */
  private commit(raw: string): void {
    this.close();
    const t = raw.trim();
    const v = t ? this.normalize()(t) : '';
    if (v === null) {
      this.show(this.value());
      return;
    }
    this.show(v);
    if (v === this.value()) return;
    this.value.set(v);
    this.onChange(v);
    this.committed.emit(v);
  }

  /** Sets the text and the input at once: the [value] binding skips a write when the typed text
   * never reached it (Enter before change detection ran), which would leave rejected text behind. */
  private show(t: string): void {
    this.text.set(t);
    this.box().nativeElement.value = t;
  }

  private edited(): boolean {
    return this.text() !== this.value();
  }

  protected choose(i: number): void {
    const o = this.options()[i];
    if (o) this.commit(o.value);
  }

  protected clear(): void {
    this.commit('');
    this.box().nativeElement.focus();
  }

  protected blurred(): void {
    this.focused.set(false);
    if (this.edited()) this.commit(this.text());
    else this.close();
    this.onTouched();
  }

  protected outside(e: MouseEvent): void {
    if (!this.host.contains(e.target as Node)) this.close();
  }

  protected onKey(e: KeyboardEvent): void {
    const open = this.open();
    const n = this.options().length;
    const a = this.active();
    switch (e.key) {
      case 'ArrowDown':
      case 'ArrowUp':
        e.preventDefault();
        if (!open) this.fetch(e.altKey ? null : e.key === 'ArrowDown' ? 'first' : 'last');
        else if (n && !e.altKey) this.active.set(e.key === 'ArrowDown' ? (a + 1) % n : a <= 0 ? n - 1 : a - 1);
        return;
      case 'Enter':
        e.preventDefault();
        if (open && a >= 0) this.choose(a);
        else this.commit(this.text());
        return;
      case 'Escape':
        if (open) this.close();
        else if (this.text()) this.commit('');
        else return; // nothing to do: let a surrounding dialog have it
        e.preventDefault();
        e.stopPropagation();
        return;
      case 'Tab': // never prevented: focus moves on
        if (open && a >= 0) this.choose(a);
        else if (this.edited()) this.commit(this.text());
        else this.close();
        return;
      case 'Home':
      case 'End':
      case 'ArrowLeft':
      case 'ArrowRight':
        this.active.set(-1);
    }
  }

  ngOnDestroy(): void {
    clearTimeout(this.debounce);
    clearTimeout(this.loadingTimer);
  }
}
