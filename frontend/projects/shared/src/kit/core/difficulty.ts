import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

/** The known levels in order; the meter fills one dot per level (colour-accents design.md Decision 2). */
export const DIFFICULTY_LEVELS = ['beginner', 'intermediate', 'advanced'] as const;

/**
 * <kt-difficulty value="intermediate" />: a kata's difficulty as a pill in the level's tone with a three-dot
 * meter ("Intermediate", two dots filled). The text carries the meaning; the dots are decoration. A value
 * outside the known levels is shown as written, neutral and without dots.
 */
@Component({
  selector: 'kt-difficulty',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '[attr.data-level]': 'known() ? key() : null' },
  template: `
    @if (known()) {
      <span class="dots" aria-hidden="true">
        @for (n of dots; track n) { <i [class.on]="n <= level()"></i> }
      </span>
    }
    {{ label() }}
  `,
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
    :host([data-level='beginner']) { color: var(--tone-beginner); background: var(--tone-beginner-bg); }
    :host([data-level='intermediate']) { color: var(--tone-intermediate); background: var(--tone-intermediate-bg); }
    :host([data-level='advanced']) { color: var(--tone-advanced); background: var(--tone-advanced-bg); }
    .dots { display: inline-flex; gap: 2px; }
    i { width: 5px; height: 5px; border-radius: 50%; background: currentColor; opacity: 0.3; }
    i.on { opacity: 1; }
  `,
})
export class Difficulty {
  readonly value = input.required<string>();
  protected readonly dots = [1, 2, 3];
  protected readonly key = computed(() => this.value().trim().toLowerCase());
  protected readonly level = computed(() => DIFFICULTY_LEVELS.indexOf(this.key() as (typeof DIFFICULTY_LEVELS)[number]) + 1);
  protected readonly known = computed(() => this.level() > 0);
  protected readonly label = computed(() => (this.known() ? this.key()[0].toUpperCase() + this.key().slice(1) : this.value().trim()));
}
