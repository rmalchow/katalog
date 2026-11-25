import { ChangeDetectionStrategy, Component, ElementRef, effect, inject, input } from '@angular/core';
import { createElement } from 'lucide';
import { ICONS, type IconName } from './icons';

/**
 * <kt-icon name="delete" />: a lucide icon at the size and colour of the surrounding text.
 * Decorative (aria-hidden) unless `label` is given; `solid` fills it (status discs).
 */
@Component({
  selector: 'kt-icon',
  template: '',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: {
    '[attr.data-icon]': 'name()',
    '[attr.aria-hidden]': 'label() ? null : "true"',
    '[attr.role]': 'label() ? "img" : null',
    '[attr.aria-label]': 'label() || null',
    '[class.solid]': 'solid()',
  },
  styles: `
    :host {
      display: inline-flex;
      flex: none;
      width: 1.1em;
      height: 1.1em;
      vertical-align: -0.15em;
    }
    :host ::ng-deep svg { width: 100%; height: 100%; stroke: currentColor; }
    :host(.solid) { width: 1.35em; height: 1.35em; vertical-align: -0.3em; }
    :host(.solid) ::ng-deep svg { fill: currentColor; stroke: var(--color-on-solid); }
  `,
})
export class Icon {
  readonly name = input.required<IconName | string>();
  readonly label = input<string>();
  readonly solid = input(false);

  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;

  constructor() {
    effect(() => {
      const node = ICONS[this.name() as IconName] ?? ICONS.info;
      const svg = createElement(node, { 'stroke-width': 2, 'aria-hidden': 'true', focusable: 'false' });
      this.host.replaceChildren(svg);
    });
  }
}
