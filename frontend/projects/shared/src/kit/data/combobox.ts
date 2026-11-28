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
import { Avatar } from '../core/avatar';
import { Icon } from '../icon';
import { TechIcon } from '../tech/tech-icon';
import { techFor } from '../tech/registry';

export interface ComboOption {
  value: string;
  label?: string;
  count?: number;
  /** Options with the same group are shown under its label; ungrouped options come after the groups. */
  group?: string;
  /** A technology logo or a handle's avatar before the label. */
  icon?: { tech: string } | { avatar: string };
  /** Muted text after the label (e.g. `@alice`). */
  meta?: string;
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
 * While set the box is a chip: the visible label hides (it stays the accessible name and becomes the
 * title) and the value shows as `prefix` + `display(value)`, focused or not, until the text is edited.
 * Opening the list on an unedited chip asks the source for every option (term ''), not for the value.
 * The box never sizes to its text: its width comes from the host's (the page's or filter bar's) flex
 * rules, so committing, clearing, focusing or blurring never moves the controls around it.
 */
@Component({
  selector: 'kt-combobox',
  imports: [CdkConnectedOverlay, CdkOverlayOrigin, Avatar, Icon, TechIcon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  providers: [{ provide: NG_VALUE_ACCESSOR, useExisting: forwardRef(() => Combobox), multi: true }],
  host: { '[class.filled]': '!!value()' },
  template: `
    <div class="box" cdkOverlayOrigin #origin="cdkOverlayOrigin" [class.filled]="value()" [class.disabled]="disabled()"
         [attr.title]="value() ? label() + ': ' + shownValue() : null">
      <label [attr.for]="id + '-input'" [class.visually-hidden]="value()">{{ label() }}</label>
      @if (tech() && value()) { <kt-tech-icon decorative [value]="value()" /> }
      @if (value() && !edited() && prefix()) { <span class="prefix" aria-hidden="true">{{ prefix() }}</span> }
      <input #box [id]="id + '-input'" type="text" role="combobox" aria-autocomplete="list"
             autocomplete="off" autocapitalize="none" spellcheck="false" enterkeyhint="done"
             [attr.inputmode]="inputMode()" [attr.aria-expanded]="open()" [attr.aria-controls]="id + '-list'"
             [attr.aria-activedescendant]="open() && active() >= 0 ? id + '-list-' + active() : null"
             [placeholder]="placeholder()" [value]="edited() ? text() : shown()" [disabled]="disabled()"
             (input)="typed(box.value)" (keydown)="onKey($event)" (click)="open() || fetch(null)"
             (blur)="blurred()" />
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
        @for (s of sections(); track $index; let g = $index) {
          <div [attr.role]="s.group ? 'group' : 'none'" [attr.aria-labelledby]="s.group ? id + '-g' + g : null">
            @if (s.group) { <div class="grp" role="presentation" [id]="id + '-g' + g">{{ s.group }}</div> }
            @for (r of s.rows; track r.i) {
              <div class="opt" role="option" [id]="id + '-list-' + r.i" [attr.aria-selected]="r.i === active()"
                   (click)="choose(r.i)">
                <span class="lbl">@if (tech()) { <kt-tech-icon decorative [value]="r.value" /> } @else if (r.icon; as ic) {
                  @if ('tech' in ic) { <kt-tech-icon decorative [value]="ic.tech" /> } @else { <kt-avatar [handle]="ic.avatar" /> }
                }<span class="txt">{{ r.pre }}@if (r.hit) {<mark>{{ r.hit }}</mark>}{{ r.post }}</span>@if (r.meta) { <span class="meta"> {{ r.meta }}</span> }</span>
                @if (r.count !== undefined) { <span class="kit-num count">{{ r.count }}</span> }
              </div>
            }
          </div>
        }
      </div>
    </ng-template>
    <span class="visually-hidden" aria-live="polite">{{ announcement() }}</span>
  `,
  styles: `
    /* A fixed default width; pages and kt-filter-bar size it with flex rules. Never from its text. */
    :host { display: inline-flex; width: 12rem; min-width: 0; }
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
    /* The label gives way (ellipsis) before the box would overflow its border; the input shrinks first. */
    label {
      flex: 0 0.1 auto;
      min-width: 0;
      margin: 0;
      overflow: hidden;
      font-size: var(--font-size-xs);
      font-weight: 500;
      color: var(--color-text-muted);
      white-space: nowrap;
      text-overflow: ellipsis;
    }
    input {
      flex: 1 1 2rem;
      width: 0;
      min-width: 1.5rem;
      text-overflow: ellipsis;
      height: 100%;
      padding: 0;
      background: transparent;
      border: 0;
      border-radius: 0;
    }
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
    /* The overlay pane gets the box's width as min-width; the list fills the pane, so it is never narrower than the box. */
    .list {
      flex: 1 1 auto;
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
    .state, .count, .meta, .grp { color: var(--color-text-muted); }
    .grp { padding: var(--space-2) var(--space-3) var(--space-1); font-size: var(--font-size-xs); font-weight: 600; }
    .lbl { display: inline-flex; align-items: center; gap: var(--space-2); min-width: 0; }
    .txt, .meta { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
    .meta { flex: none; max-width: 50%; font-size: var(--font-size-xs); }
    .lbl kt-avatar { width: 1.5rem; height: 1.5rem; font-size: var(--font-size-xs); }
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
  /** Enter without an active option, with the trimmed text (also when empty or unchanged), after its commit. */
  readonly submitted = output<string>();

  protected readonly id = `kt-combobox-${nextId++}`;
  protected readonly positions = POSITIONS;
  protected readonly value = signal('');
  /** Typed text; shown only while `edited()`. */
  protected readonly text = signal('');
  private readonly dirty = signal(false);
  protected readonly open = signal(false);
  protected readonly options = signal<readonly ComboOption[]>([]);
  protected readonly active = signal(-1);
  protected readonly status = signal<'pending' | 'done' | 'error'>('done');
  protected readonly loading = signal(false);
  protected readonly announcement = signal('');
  protected readonly disabled = signal(false);
  protected readonly boxWidth = signal(0);
  /** The committed value as displayed: `display(value)`, the tech registry's name, or the value. */
  protected readonly shownValue = computed(() => {
    const v = this.value();
    const f = this.display();
    return f ? f(v) : this.tech() ? techFor(v).label : v;
  });
  /** What the input shows while not edited: the display form of the value, or nothing. */
  protected readonly shown = computed(() => (this.value() ? this.shownValue() : ''));
  /** The user has typed text that differs from the shown value. */
  protected readonly edited = computed(() => this.dirty() && this.text() !== this.shown());
  /** The source's term: the edited text, or '' (every option) while the chip is unedited. */
  private readonly term = computed(() => (this.edited() ? this.text().trim() : ''));
  protected readonly rows = computed(() => {
    const term = this.term().toLowerCase();
    return this.options().map((o, i) => {
      const label = o.label ?? o.value;
      const at = term ? label.toLowerCase().indexOf(term) : -1;
      const row = { i, value: o.value, count: o.count, group: o.group, icon: o.icon, meta: o.meta };
      return at < 0
        ? { ...row, pre: label, hit: '', post: '' }
        : { ...row, pre: label.slice(0, at), hit: label.slice(at, at + term.length), post: label.slice(at + term.length) };
    });
  });
  /** Consecutive rows of one group; options are kept in display order, so arrow keys cross groups. */
  protected readonly sections = computed(() => {
    const all = this.rows();
    const out: { group?: string; rows: typeof all }[] = [];
    for (const r of all) {
      const last = out.at(-1);
      if (last && last.group === r.group) last.rows.push(r);
      else out.push({ group: r.group, rows: [r] });
    }
    return out;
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
    // The list keeps at least the box's width, also when the box changes width while open (the top bar's
    // search box expands on phones once focused).
    afterRenderEffect(() => {
      if (!this.open() || this.resize || typeof ResizeObserver === 'undefined') return;
      const box = this.host.firstElementChild as HTMLElement;
      this.resize = new ResizeObserver(() => this.boxWidth.set(box.getBoundingClientRect().width));
      this.resize.observe(box);
    });
  }
  private resize: ResizeObserver | undefined;

  writeValue(v: string | null): void {
    this.value.set(v ?? '');
    this.text.set('');
    this.dirty.set(false);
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
    this.dirty.set(true);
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
    new Promise<readonly ComboOption[]>((resolve) => resolve(this.source()(this.term()))).then(
      (opts) => this.answer(id, opts, want),
      () => this.answer(id, null, null),
    );
  }

  private answer(id: number, opts: readonly ComboOption[] | null, want: 'first' | 'last' | null): void {
    if (id !== this.seq) return;
    clearTimeout(this.loadingTimer);
    this.loading.set(false);
    this.status.set(opts ? 'done' : 'error');
    // Display order: groups in order of first appearance, ungrouped options last.
    const all = opts ?? [];
    const groups = [...new Set(all.map((o) => o.group))].sort((x, y) => +(x === undefined) - +(y === undefined));
    this.options.set(groups.flatMap((g) => all.filter((o) => o.group === g)));
    const n = all.length;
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
    if (v !== null && v !== this.value()) {
      this.value.set(v);
      this.onChange(v);
      this.committed.emit(v);
    }
    this.reset();
  }

  /** Drops the typed text and shows the value's display form, in the input at once: the [value]
   * binding skips a write when the typed text never reached it (Enter before change detection ran),
   * which would leave rejected text behind. */
  private reset(): void {
    this.text.set('');
    this.dirty.set(false);
    this.box().nativeElement.value = this.shown();
  }

  /** Closes without a commit; text typed back to the shown value is dropped. */
  private unedited(): void {
    this.close();
    if (this.dirty()) this.reset();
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
    if (this.edited()) this.commit(this.text());
    else this.unedited();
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
        else {
          const edited = this.edited();
          const t = edited ? this.text().trim() : this.value();
          if (edited) this.commit(t);
          else this.unedited();
          this.submitted.emit(t);
        }
        return;
      case 'Escape':
        if (open) this.close();
        else if (this.edited() || this.value()) this.commit('');
        else return; // nothing to do: let a surrounding dialog have it
        e.preventDefault();
        e.stopPropagation();
        return;
      case 'Tab': // never prevented: focus moves on
        if (open && a >= 0) this.choose(a);
        else if (this.edited()) this.commit(this.text());
        else this.unedited();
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
    this.resize?.disconnect();
  }
}
