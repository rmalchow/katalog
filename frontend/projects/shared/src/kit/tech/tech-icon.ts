import { ChangeDetectionStrategy, Component, ElementRef, booleanAttribute, computed, effect, inject, input } from '@angular/core';
import { Theme, type ThemeMode } from '../../theme';
import { Icon } from '../icon';
import { Tooltip } from '../tooltip';
import { techFor } from './registry';
import { TechColours } from './tech-colours';

const SVG = 'http://www.w3.org/2000/svg';

/**
 * <kt-tech-icon [value]="'golang'" />: a language's or tool's logo alone (design.md Decision 8), named
 * "Go" with a tooltip; `decorative` when its name is printed next to it. Logos are filled in their
 * brand colour where it has the contrast (TechColours), else currentColor; vendored art keeps its own
 * colours; glyph entries and unknown values show a kit glyph. The box is a fixed square, so labels next
 * to it line up whatever the logo's aspect ratio. `mode` overrides the page theme (only /_kit sets it); `backdrop`
 * names a background beyond the theme's (kt-tech-tile's tint).
 */
@Component({
  selector: 'kt-tech-icon',
  imports: [Icon],
  hostDirectives: [Tooltip],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    '[attr.data-tech]': 'tech().key',
    '[attr.data-known]': 'tech().known ? null : "false"',
    '[attr.role]': 'decorative() ? null : "img"',
    '[attr.aria-label]': 'decorative() ? null : tech().label',
    '[attr.aria-hidden]': 'decorative() ? "true" : null',
  },
  template: `@if (!tech().entry?.brand && !tech().entry?.art) { <kt-icon [name]="tech().entry?.glyph ?? 'code'" /> }`,
  styles: `
    :host { display: inline-flex; flex: none; width: 1.25em; height: 1.25em; vertical-align: -0.25em; }
    :host ::ng-deep svg { width: 100%; height: 100%; }
    /* A glyph entry (SQL, Shell, C#…) fills the box like a logo does, instead of staying at text size. */
    kt-icon { width: 100%; height: 100%; }
  `,
})
export class TechIcon {
  readonly value = input.required<string>();
  readonly decorative = input(false, { transform: booleanAttribute });
  readonly mode = input<ThemeMode>();
  /** A further background the logo sits on (a tile's tint): the brand colour needs 3:1 there too. */
  readonly backdrop = input<string | null>();

  protected readonly tech = computed(() => techFor(this.value()));

  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly theme = inject(Theme);
  private readonly colours = inject(TechColours);
  private svg: SVGSVGElement | null = null;

  constructor() {
    const tip = inject(Tooltip);
    effect(() => tip.setText(this.decorative() ? '' : this.tech().label));
    effect(() => {
      const t = this.tech();
      this.svg?.remove();
      this.svg = null;
      const brand = t.entry?.brand;
      const art = t.entry?.art;
      if (!brand && !art) return;
      const svg = document.createElementNS(SVG, 'svg');
      svg.setAttribute('viewBox', art?.viewBox ?? '0 0 24 24');
      svg.setAttribute('aria-hidden', 'true');
      svg.setAttribute('focusable', 'false');
      if (art) {
        svg.innerHTML = art.svg; // static, vendored and reviewed markup (registry.ts Art), never user data
      } else if (brand) {
        const path = document.createElementNS(SVG, 'path');
        path.setAttribute('d', brand.path);
        path.setAttribute('fill', this.colours.colour(t.entry, this.mode() ?? this.theme.mode(), this.backdrop()) ?? 'currentColor');
        svg.appendChild(path);
      }
      this.host.appendChild(svg);
      this.svg = svg;
    });
  }
}

/** <kt-tech [value]="'postgres'" />: a neutral pill with the decorative logo and the display name. */
@Component({
  selector: 'kt-tech',
  imports: [TechIcon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '[attr.data-tech]': 'tech().key' },
  template: `<kt-tech-icon decorative [value]="value()" [mode]="mode()" />{{ tech().label }}`,
  styles: `
    :host {
      display: inline-flex;
      align-items: center;
      gap: var(--space-1);
      padding: 0 var(--space-2);
      font-size: var(--font-size-xs);
      font-weight: 500;
      line-height: 1.5rem;
      white-space: nowrap;
      color: var(--tone-neutral);
      background: var(--tone-neutral-bg);
      border-radius: var(--radius-pill);
    }
  `,
})
export class TechPill {
  readonly value = input.required<string>();
  readonly mode = input<ThemeMode>();

  protected readonly tech = computed(() => techFor(this.value()));
}
