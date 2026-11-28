import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { TECH_ACCENT_HOST, TechIcon, techAccent, techFor } from '@katalog/shared';

/**
 * <a ktLangChip value="go" routerLink="/katas" [queryParams]="{ language: 'go' }">: a language of the
 * catalogue as a chip in its tint with its ink (landing-story design.md Decision 1; the mockup's `.chip`).
 * The ink reads on the tint at ≥ 4.6:1 by construction (tech-accent.ts); the name is always written.
 */
@Component({
  selector: 'a[ktLangChip]',
  imports: [TechIcon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: TECH_ACCENT_HOST,
  template: `<kt-tech-icon decorative [value]="value()" [backdrop]="accent()?.tint ?? null" />{{ label() }}`,
  styles: `
    :host {
      display: inline-flex;
      align-items: center;
      gap: var(--space-1);
      height: 1.5rem;
      padding: 0 var(--space-2) 0 var(--space-1);
      font-size: var(--font-size-xs);
      font-weight: 500;
      white-space: nowrap;
      color: var(--tech-ink, var(--tone-neutral));
      background: var(--tech-tint, var(--tone-neutral-bg));
      border-radius: var(--radius-pill);
      text-decoration: none;
    }
    :host(:hover) { text-decoration: underline; }
    kt-tech-icon { width: 1rem; height: 1rem; }
  `,
})
export class LangChip {
  readonly value = input.required<string>();
  protected readonly label = computed(() => techFor(this.value()).label);
  protected readonly accent = techAccent(() => this.value());
}
