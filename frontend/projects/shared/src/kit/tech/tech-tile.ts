import { ChangeDetectionStrategy, Component, booleanAttribute, computed, effect, inject, input, type Signal } from '@angular/core';
import { Theme, type ThemeMode } from '../../theme';
import { Icon } from '../icon';
import { Tooltip } from '../tooltip';
import { techFor } from './registry';
import type { TechAccent } from './tech-accent';
import { TechColours } from './tech-colours';
import { TechIcon } from './tech-icon';

/**
 * The accent of a technology value in the current theme (or `mode`), for binding as the CSS custom properties
 * `--tech-hue`, `--tech-tint` and `--tech-ink` (colour-accents design.md Decision 3). Null for no value, glyph
 * entries and unknown values: consumers fall back to the neutral tokens. Call in an injection context.
 */
export function techAccent(value: () => string | null | undefined, mode: () => ThemeMode | undefined = () => undefined): Signal<TechAccent | null> {
  const colours = inject(TechColours);
  const theme = inject(Theme);
  return computed(() => {
    const v = value();
    return v ? colours.accent(techFor(v).entry, mode() ?? theme.mode()) : null;
  });
}

/** Host bindings that set the three accent properties from a component's `accent` signal. */
export const TECH_ACCENT_HOST = {
  '[style.--tech-hue]': 'accent()?.hue ?? null',
  '[style.--tech-tint]': 'accent()?.tint ?? null',
  '[style.--tech-ink]': 'accent()?.ink ?? null',
} as const;

/**
 * <kt-tech-tile [value]="'go'" size="lg" />: a technology as a tinted tile (colour-accents design.md Decision 4):
 * its logo on its tint, the glyph for entries without a logo, a two-letter monogram for unrecognised values,
 * the kata glyph without a value. Decorative by default (the name is written next to it or nearby); with
 * `labelled` it is an image named by the display name, with a tooltip.
 */
@Component({
  selector: 'kt-tech-tile',
  imports: [Icon, TechIcon],
  hostDirectives: [Tooltip],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    ...TECH_ACCENT_HOST,
    '[attr.data-size]': 'size()',
    '[attr.data-tech]': 'tech()?.key ?? null',
    '[attr.role]': 'labelled() && tech() ? "img" : null',
    '[attr.aria-label]': 'labelled() && tech() ? tech()!.label : null',
    '[attr.aria-hidden]': 'labelled() && tech() ? null : "true"',
  },
  template: `
    @if (tech(); as t) {
      @if (t.known) {
        <kt-tech-icon decorative [value]="value()!" [mode]="mode()" [backdrop]="accent()?.tint" />
      } @else {
        <span class="mono">{{ monogram() }}</span>
      }
    } @else {
      <kt-icon name="kata" />
    }
  `,
  styles: `
    :host {
      display: inline-grid;
      place-items: center;
      flex: none;
      width: 2.5rem;
      height: 2.5rem;
      border-radius: 10px;
      color: var(--tech-ink, var(--tone-neutral));
      background: var(--tech-tint, var(--tone-neutral-bg));
      box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--tech-hue, var(--color-border-strong)) 25%, transparent);
    }
    kt-tech-icon, kt-icon { width: 1.5rem; height: 1.5rem; vertical-align: 0; }
    kt-icon { font-size: 1.5rem; }
    .mono { font: 700 var(--font-size-m) / 1 var(--font-mono); font-feature-settings: var(--font-mono-features); letter-spacing: -0.02em; }
    :host([data-size='lg']) { width: 4rem; height: 4rem; border-radius: 14px; }
    :host([data-size='lg']) kt-tech-icon, :host([data-size='lg']) kt-icon { width: 2.25rem; height: 2.25rem; }
    :host([data-size='lg']) kt-icon { font-size: 2.25rem; }
    :host([data-size='lg']) .mono { font-size: var(--font-size-xl); }
  `,
})
export class TechTile {
  readonly value = input<string | null | undefined>();
  readonly size = input<'m' | 'lg'>('m');
  readonly labelled = input(false, { transform: booleanAttribute });
  /** Overrides the page theme (only /_kit sets it). */
  readonly mode = input<ThemeMode>();

  protected readonly tech = computed(() => {
    const v = this.value()?.trim();
    return v ? techFor(v) : null;
  });
  protected readonly accent = techAccent(() => this.value(), () => this.mode());
  protected readonly monogram = computed(() => {
    const l = this.tech()?.label.replace(/[^\p{L}\p{N}]/gu, '') ?? '';
    return l.slice(0, 1).toUpperCase() + l.slice(1, 2).toLowerCase();
  });

  constructor() {
    const tip = inject(Tooltip);
    effect(() => tip.setText(this.labelled() && this.tech() ? this.tech()!.label : ''));
  }
}
