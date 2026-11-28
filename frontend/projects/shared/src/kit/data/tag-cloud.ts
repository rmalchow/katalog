import { NgTemplateOutlet } from '@angular/common';
import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { RouterLink, type Params } from '@angular/router';
import { TechIcon } from '../tech/tech-icon';

export interface TagCategory {
  key: string;
  /** Legend text, e.g. "Languages and tools". */
  label: string;
  /** Read out after a tag's label, e.g. "language"; a tag may override it. */
  kind: string;
  /** Any CSS colour; defaults to `var(--chart-N)` by position (validated order, never cycled). */
  color?: string;
}

export interface Tag {
  category: string;
  label: string;
  count: number;
  /** Technology slug: shows its icon before the label. */
  tech?: string;
  /** Visual only, e.g. "#" for topics; not read out. */
  prefix?: string;
  /** Overrides the category's kind in the accessible text, e.g. "tool". */
  kind?: string;
  /** Router link; without it the tag is plain text. */
  link?: string;
  query?: Params;
}

/**
 * <kt-tag-cloud [categories]="cats" [tags]="tags" unit="kata" />: one tag per value, all the same
 * size, coloured by category, its count inline, ordered by count descending (ties: category order,
 * then input order), with a legend. Each tag reads "Go, language, 3 katas" to assistive technology.
 */
@Component({
  selector: 'kt-tag-cloud',
  imports: [NgTemplateOutlet, RouterLink, TechIcon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <ul class="cloud">
      @for (t of shown(); track t.category + '/' + t.label) {
        <li [attr.data-category]="t.category" [style.--tag-color]="t.color">
          @if (t.link) {
            <a class="tag" [routerLink]="t.link" [queryParams]="t.query">
              <ng-container *ngTemplateOutlet="body; context: { $implicit: t }" />
            </a>
          } @else {
            <span class="tag"><ng-container *ngTemplateOutlet="body; context: { $implicit: t }" /></span>
          }
        </li>
      }
    </ul>
    <ng-template #body let-t>
      <span class="face" aria-hidden="true">
        @if (t.tech) { <kt-tech-icon decorative [value]="t.tech" /> }{{ t.prefix }}{{ t.label }}<span class="count kit-num">{{ t.count }}</span>
      </span>
      <span class="visually-hidden">{{ t.name }}</span>
    </ng-template>
    @if (legend().length) {
      <ul class="legend">
        @for (c of legend(); track c.key) { <li><span class="swatch" [style.background]="c.color"></span>{{ c.label }}</li> }
      </ul>
    }
  `,
  styles: `
    :host { display: block; min-width: 0; }
    ul { margin: 0; padding: 0; list-style: none; }
    .cloud { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); font-size: var(--font-size-s); }
    .tag { display: inline-flex; align-items: center; border-left: 3px solid var(--tag-color);
           border-radius: 4px; padding: 0.15em 0.5em; line-height: 1.25; color: var(--color-text); text-decoration: none;
           background: color-mix(in srgb, var(--tag-color) 14%, var(--color-surface)); }
    a.tag:hover { background: color-mix(in srgb, var(--tag-color) 26%, var(--color-surface)); text-decoration: underline; }
    .face { display: inline-flex; align-items: center; gap: 0.3em; }
    .count { font-size: var(--font-size-xs); color: var(--color-text-muted); margin-left: 0.15em; }
    .legend { display: flex; flex-wrap: wrap; gap: var(--space-1) var(--space-3); margin-top: var(--space-3);
              font-size: var(--font-size-s); color: var(--color-text); }
    .legend li { display: inline-flex; align-items: center; gap: var(--space-1); }
    .swatch { display: inline-block; width: 10px; height: 10px; border-radius: 2px; }
  `,
})
export class TagCloud {
  readonly categories = input.required<readonly TagCategory[]>();
  readonly tags = input.required<readonly Tag[]>();
  /** Singular noun of what is counted; "s" is appended for other counts than 1. */
  readonly unit = input('kata');

  protected readonly colored = computed(() => this.categories().map((c, i) => ({ ...c, color: c.color ?? `var(--chart-${i + 1})` })));

  protected readonly shown = computed(() => {
    const cats = this.colored();
    const order = new Map(cats.map((c, i) => [c.key, i]));
    const tags = this.tags()
      .filter((t) => t.count > 0 && order.has(t.category))
      .map((t, i) => ({ t, i }))
      .sort((a, b) => b.t.count - a.t.count || order.get(a.t.category)! - order.get(b.t.category)! || a.i - b.i)
      .map(({ t }) => t);
    const unit = this.unit();
    return tags.map((t) => {
      const c = cats[order.get(t.category)!];
      return {
        ...t,
        color: c.color,
        name: `${t.label}, ${t.kind ?? c.kind}, ${t.count} ${t.count === 1 ? unit : unit + 's'}`,
      };
    });
  });

  /** Only categories that have a tag. */
  protected readonly legend = computed(() => {
    const used = new Set(this.shown().map((t) => t.category));
    return this.colored().filter((c) => used.has(c.key));
  });
}
