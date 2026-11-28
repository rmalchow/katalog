import { ChangeDetectionStrategy, Component, ElementRef, Injector, afterNextRender, inject, signal, viewChild } from '@angular/core';
import { Router } from '@angular/router';
import { ApiClient, Combobox, Icon, type ComboOption, type ComboSource, type KataSummary, type QuickSearch } from '@katalog/shared';

const kataOption = (k: KataSummary): ComboOption => {
  const tech = k.languages?.[0] ?? k.tools?.[0];
  return { value: `/katas/${k.owner}/${k.name}`, label: k.title || k.name, meta: `@${k.owner}`, group: 'Katas', icon: tech ? { tech } : undefined };
};

/**
 * <kt-global-search />: the top bar's search for katas and people (global-search design.md Decision 4).
 * Options are paths; choosing one opens it, Enter without one opens the catalogue search. `/` focuses
 * it from anywhere but text fields and dialogs. Below 40rem it collapses to a Search button. The box shows just
 * "Search" (placeholder); the label stays the accessible name, hidden from view (top-bar design.md Decision 8).
 */
@Component({
  selector: 'kt-global-search',
  imports: [Combobox, Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '[class.expanded]': 'expanded()', '(document:keydown)': 'slash($event)' },
  template: `
    <button #toggle type="button" class="toggle" aria-label="Search" aria-controls="kt-global-search"
            [attr.aria-expanded]="expanded()" (click)="open()"><kt-icon name="search" /></button>
    <div class="box" id="kt-global-search" (keydown.escape)="escape($event)" (focusout)="left($event)">
      <kt-combobox label="Search katas and people" placeholder="Search" [source]="source"
                   (committed)="picked($event)" (submitted)="search($event)" />
    </div>
  `,
  styles: `
    /* The flexible middle of the top bar, up to about 36rem. */
    :host { display: flex; flex: 1; align-items: center; max-width: 36rem; margin-inline: auto; }
    .box { display: flex; flex: 1; min-width: 0; }
    kt-combobox { flex: 1; min-width: 14rem; }
    kt-combobox ::ng-deep label { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); white-space: nowrap; }
    .toggle { display: none; width: var(--control-height); padding: 0; color: inherit; background: transparent; border-color: transparent; }
    .toggle:hover { background: var(--color-surface-hover); }
    @media (max-width: 40rem) {
      :host { flex: none; margin-inline: 0; }
      .toggle { display: inline-flex; align-items: center; justify-content: center; }
      .box { display: none; }
      /* Across the whole top bar (.top is sticky, so it is the containing block). */
      :host(.expanded) .box {
        position: absolute; inset: 0; z-index: 1; display: flex; align-items: center;
        padding: 0 var(--space-4); background: var(--color-topbar-bg);
      }
      :host(.expanded) kt-combobox { flex: 1; width: auto; }
    }
  `,
})
export class GlobalSearch {
  private readonly api = inject(ApiClient);
  private readonly router = inject(Router);
  private readonly injector = inject(Injector);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly combo = viewChild.required(Combobox);
  private readonly toggle = viewChild.required<ElementRef<HTMLButtonElement>>('toggle');
  /** Phone form: the box is open across the top bar. */
  protected readonly expanded = signal(false);
  /** Every path offered since the last navigation; a committed value is opened only when it is one.
   * ponytail: a union (not just the last answer), since a superseded answer may land after the shown one. */
  private paths = new Set<string>();

  protected readonly source: ComboSource = async (term) => {
    if (!term) return [];
    const r = await this.api.get<QuickSearch>('/api/v1/search', { q: term });
    const opts: ComboOption[] = [
      ...r.katas.map(kataOption),
      ...r.users.map((u) => ({ value: `/${u.handle}`, label: `@${u.handle}`, meta: u.displayName, group: 'People', icon: { avatar: u.handle } })),
      { value: `/katas?q=${encodeURIComponent(term)}`, label: `Search all katas for “${term}”` },
    ];
    for (const o of opts) this.paths.add(o.value);
    return opts;
  };

  private input(): HTMLInputElement | null {
    return this.host.querySelector('input');
  }

  protected picked(v: string): void {
    if (this.paths.has(v)) this.go(v);
  }

  protected search(text: string): void {
    this.go(text ? `/katas?q=${encodeURIComponent(text)}` : '/katas');
  }

  private go(url: string): void {
    this.paths = new Set();
    this.combo().writeValue('');
    const i = this.input();
    if (i) i.value = ''; // the [value] binding may not see a change (Combobox.show)
    this.expanded.set(false);
    void this.router.navigateByUrl(url);
  }

  protected open(): void {
    this.expanded.set(true);
    const i = this.input();
    i?.focus();
    // The phone box is display:none until the next render.
    if (i && document.activeElement !== i) afterNextRender(() => i.focus(), { injector: this.injector });
  }

  /** Reaches here only when the combobox had nothing to close or clear, i.e. the box is empty. */
  protected escape(e: Event): void {
    if (e.defaultPrevented || !this.expanded()) return;
    this.expanded.set(false);
    this.toggle().nativeElement.focus();
  }

  protected left(e: FocusEvent): void {
    if (!this.host.contains(e.relatedTarget as Node | null) && !this.input()?.value) this.expanded.set(false);
  }

  protected slash(e: KeyboardEvent): void {
    if (e.key !== '/' || e.ctrlKey || e.metaKey || e.altKey || e.defaultPrevented) return;
    const t = e.target as Element | null;
    if (t?.closest?.('input, textarea, select, [contenteditable]') || document.querySelector('[role=dialog], dialog[open]')) return;
    e.preventDefault();
    this.open();
  }
}
