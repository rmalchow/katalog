import { ChangeDetectionStrategy, Component, output } from '@angular/core';
import { Icon } from '../icon';

/**
 * "Following your agent": shown in the top bar while the tab follows the user's agent; its ✕ ends
 * it (follow-agent design.md Decision 9). `role="status"` announces it when it appears. Below 30rem
 * only the dot and ✕ show; the text stays the accessible name.
 */
@Component({
  selector: 'kt-follow-pill',
  imports: [Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { role: 'status' },
  template: `
    <span class="dot" aria-hidden="true"></span>
    <span class="text">Following your agent</span>
    <button type="button" aria-label="Stop following your agent" (click)="stop.emit()"><kt-icon name="close" /></button>
  `,
  styles: `
    :host {
      position: relative;
      display: inline-flex;
      align-items: center;
      gap: var(--space-2);
      min-width: 0;
      padding-left: var(--space-3);
      background: var(--color-ember-subtle);
      color: var(--color-ember);
      border-radius: var(--radius-pill);
      font-size: var(--font-size-s);
      font-weight: 600;
      white-space: nowrap;
    }
    .dot {
      flex: none;
      width: 0.5rem;
      height: 0.5rem;
      border-radius: 50%;
      background: currentColor;
      animation: pulse 2s ease-in-out infinite;
    }
    @keyframes pulse {
      0%, 100% { opacity: 1; }
      50% { opacity: 0.35; }
    }
    @media (prefers-reduced-motion: reduce) {
      .dot { animation: none; }
    }
    button {
      flex: none;
      display: inline-flex;
      align-items: center;
      justify-content: center;
      width: calc(var(--control-height) - 0.5rem);
      height: calc(var(--control-height) - 0.5rem);
      padding: 0;
      color: inherit;
      background: transparent;
      border-color: transparent;
      border-radius: var(--radius-pill);
    }
    button:hover { background: color-mix(in srgb, currentColor 12%, transparent); }
    @media (max-width: 30rem) {
      .text {
        position: absolute;
        width: 1px;
        height: 1px;
        margin: -1px;
        padding: 0;
        overflow: hidden;
        clip-path: inset(50%);
        white-space: nowrap;
        border: 0;
      }
    }
  `,
})
export class FollowPill {
  /** The ✕: the caller turns following off. */
  readonly stop = output<void>();
}
