import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';

/** <kt-avatar handle="alice" size="l" />: the handle's first letter in a circle; decorative (the handle is always written next to it). */
@Component({
  selector: 'kt-avatar',
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { 'aria-hidden': 'true', '[class.l]': 'size() === "l"' },
  template: `{{ letter() }}`,
  styles: `
    :host {
      display: inline-grid;
      place-items: center;
      flex: none;
      width: 2rem;
      height: 2rem;
      font-weight: 600;
      color: var(--color-primary);
      background: var(--color-primary-subtle);
      border-radius: var(--radius-pill);
      user-select: none;
    }
    :host(.l) { width: 3.5rem; height: 3.5rem; font-size: var(--font-size-xl); }
  `,
})
export class Avatar {
  readonly handle = input.required<string>();
  readonly size = input<'s' | 'l'>('s');
  protected readonly letter = computed(() => (this.handle().trim()[0] ?? '?').toUpperCase());
}
