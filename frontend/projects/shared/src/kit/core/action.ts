import { ChangeDetectionStrategy, Component, ElementRef, booleanAttribute, effect, inject, input } from '@angular/core';
import { Icon } from '../icon';
import type { IconName } from '../icons';
import { Tooltip } from '../tooltip';

/** `ember`: the warm accent, for starting an attempt (colour-accents design.md Decision 5). */
export type ActionTone = 'neutral' | 'primary' | 'ember' | 'danger';
export type ActionKind = 'button' | 'text' | 'icon';

/**
 * <button ktAction tone="primary" icon="add">Add</button>, also on <a>: the kit's button.
 * `busy` shows a spinner and swallows clicks; `disabledReason` sets aria-disabled (the control stays
 * focusable), swallows clicks and explains itself as tooltip and description. `kind="icon"` needs an
 * aria-label, which also becomes the tooltip. Do not add [ktTooltip] to it: it has one built in.
 */
@Component({
  selector: 'button[ktAction], a[ktAction]',
  imports: [Icon],
  hostDirectives: [Tooltip],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    '[attr.data-tone]': 'tone()',
    '[attr.data-kind]': 'kind()',
    '[attr.aria-label]': 'ariaLabel() || null',
    '[attr.aria-busy]': 'busy() ? "true" : null',
    '[attr.aria-disabled]': 'disabledReason() ? "true" : null',
  },
  template: `
    @if (busy()) {
      <kt-icon name="loader" class="spin" />
    } @else if (icon(); as i) {
      <kt-icon [name]="i" />
    }
    <ng-content />
  `,
  styles: `
    :host {
      display: inline-flex;
      align-items: center;
      justify-content: center;
      gap: var(--space-2);
      min-height: var(--control-height);
      padding: 0 var(--space-3);
      font: inherit;
      font-size: var(--font-size-m);
      font-weight: 500;
      line-height: 1;
      white-space: nowrap;
      text-decoration: none;
      cursor: pointer;
      color: var(--color-text);
      background: var(--color-surface);
      border: 1px solid var(--color-border-strong);
      border-radius: var(--radius-m);
      transition: background-color var(--transition-fast), border-color var(--transition-fast), box-shadow var(--transition-fast);
    }
    :host(:hover) { color: var(--color-text); background: var(--color-surface-hover); }
    :host(:focus-visible) {
      outline: none;
      border-color: var(--color-primary);
      box-shadow: 0 0 0 3px color-mix(in srgb, var(--color-primary) 30%, transparent);
    }
    :host([data-tone='primary']) { color: var(--color-text-inverse); background: var(--color-primary); border-color: var(--color-primary); }
    :host([data-tone='primary']:hover) { background: var(--color-primary-hover); border-color: var(--color-primary-hover); }
    :host([data-tone='ember']) { color: var(--color-on-ember); background: var(--color-ember); border-color: var(--color-ember); }
    :host([data-tone='ember']:hover) { color: var(--color-on-ember); background: var(--color-ember-hover); border-color: var(--color-ember-hover); }
    :host([data-tone='ember']:focus-visible) { border-color: var(--color-ember); box-shadow: 0 0 0 3px color-mix(in srgb, var(--color-ember) 35%, transparent); }
    :host([data-tone='danger']) { color: var(--color-text-inverse); background: var(--color-danger); border-color: var(--color-danger); }
    :host([data-tone='danger']:hover) { background: var(--color-danger-hover); border-color: var(--color-danger-hover); }
    :host([data-kind='text']) { padding: 0 var(--space-1); color: var(--color-link); background: transparent; border-color: transparent; }
    :host([data-kind='text']:hover) { color: var(--color-primary-hover); text-decoration: underline; }
    :host([data-kind='text'][data-tone='danger']) { color: var(--color-danger); }
    :host([data-kind='text'][data-tone='danger']:hover) { color: var(--color-danger-hover); }
    :host([data-kind='icon']) {
      width: var(--control-height);
      padding: 0;
      color: var(--color-text-muted);
      background: transparent;
      border-color: transparent;
    }
    :host([data-kind='icon']:hover) { color: var(--color-text); background: var(--color-surface-hover); }
    :host(:disabled), :host([aria-disabled='true']) { opacity: 0.55; cursor: not-allowed; }
    :host([aria-busy='true']) { cursor: progress; }
    .spin { animation: kit-spin 0.8s linear infinite; }
  `,
})
export class Action {
  readonly tone = input<ActionTone>('neutral');
  readonly kind = input<ActionKind>('button');
  readonly icon = input<IconName>();
  readonly busy = input(false, { transform: booleanAttribute });
  readonly disabledReason = input<string | null | undefined>();
  /** Taken as an input (not a plain attribute) so an icon action can show it as its tooltip. */
  readonly ariaLabel = input<string | null | undefined>(undefined, { alias: 'aria-label' });

  constructor() {
    const tip = inject(Tooltip);
    effect(() => tip.setText(this.disabledReason() || (this.kind() === 'icon' ? (this.ariaLabel() ?? '') : '')));
    // Capture phase on the target runs before every bubble listener, including (click) and routerLink.
    inject<ElementRef<HTMLElement>>(ElementRef).nativeElement.addEventListener(
      'click',
      (e) => {
        if (this.busy() || this.disabledReason()) {
          e.preventDefault();
          e.stopImmediatePropagation();
        }
      },
      true,
    );
  }
}
