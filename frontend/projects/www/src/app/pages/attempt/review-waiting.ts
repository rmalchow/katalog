import { ChangeDetectionStrategy, Component, computed, input, output } from '@angular/core';
import { Action, Icon } from '@katalog/shared';

/** What the strip shows (review-on-submit design.md Decision 7); null shows nothing. */
export type ReviewStrip =
  | { kind: 'queued' | 'running'; seconds: number }
  | { kind: 'failed'; message: string; canRequest: boolean }
  | { kind: 'done'; verdict: string; met: number; total: number };

/** "12 s", "2 min 05 s". */
export function elapsed(seconds: number): string {
  const s = Math.max(0, Math.floor(seconds));
  if (s < 60) return `${s} s`;
  return `${Math.floor(s / 60)} min ${String(s % 60).padStart(2, '0')} s`;
}

/**
 * `kt-review-waiting`: the platform review strip over the attempt's objectives. While a review is queued or
 * running it shows a moving ring and an indeterminate bar (still striped and labelled when reduced motion is
 * requested), the state and the elapsed time; it ends as "done" or "Review failed — request again", never
 * spinning on. Its polite live region announces state changes only, not the ticking seconds.
 */
@Component({
  selector: 'kt-review-waiting',
  imports: [Action, Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @let s = strip();
    @if (s) {
      <div class="strip" [class]="'strip tone-' + s.kind" data-testid="ai-review-state" [attr.data-state]="s.kind">
        @switch (s.kind) {
          @case ('done') {
            <kt-icon name="ok" class="lead" />
            <div class="body">
              <strong class="headline">Your submission has been reviewed</strong>
              <span>{{ s.verdict }} · {{ s.met }} of {{ s.total }} objectives met. The platform review is shown below.</span>
            </div>
          }
          @case ('failed') {
            <kt-icon name="alert" class="lead" />
            <div class="body">
              <strong class="headline">Review failed — request again</strong>
              <span>{{ s.message }}</span>
            </div>
            @if (s.canRequest) {
              <button ktAction type="button" icon="agent" data-testid="ai-review-retry" [busy]="busy()" (click)="request.emit()">Request again</button>
            }
          }
          @default {
            <span class="ring lead" aria-hidden="true"></span>
            <div class="body">
              <strong class="headline">{{ headline() }}</strong>
              <span>
                <span class="state" data-testid="ai-review-phase">{{ s.kind === 'queued' ? 'Queued' : 'Running' }}</span>
                · <span class="kit-num" data-testid="ai-review-elapsed">{{ seconds() }}</span>
              </span>
              <span class="muted">The result appears here by itself.</span>
              <span class="bar" role="progressbar" aria-label="Platform review in progress"><span></span></span>
            </div>
          }
        }
      </div>
    }
    <p class="visually-hidden" aria-live="polite" data-testid="ai-review-announce">{{ announcement() }}</p>
  `,
  styles: `
    :host { display: block; }
    .strip {
      display: flex;
      align-items: flex-start;
      gap: var(--space-3);
      margin-bottom: var(--space-4);
      padding: var(--space-3) var(--space-4);
      border: 1px solid var(--tone-info);
      border-inline-start-width: 4px;
      border-radius: var(--radius-m);
      background: var(--tone-info-bg);
      color: var(--color-text);
    }
    .tone-done { border-color: var(--tone-ok); background: var(--tone-ok-bg); }
    .tone-done .lead { color: var(--tone-ok); }
    .tone-failed { border-color: var(--tone-bad); background: var(--tone-bad-bg); }
    .tone-failed .lead { color: var(--tone-bad); }
    .lead { flex: none; margin-top: 2px; }
    .body { display: grid; gap: var(--space-1); flex: 1; min-width: 0; }
    .headline { font-size: var(--font-size-l); }
    .state { font-weight: 600; color: var(--tone-info); }
    .ring {
      width: 1.25rem;
      height: 1.25rem;
      border-radius: 50%;
      border: 3px solid color-mix(in srgb, var(--tone-info) 25%, transparent);
      border-top-color: var(--tone-info);
      animation: kit-spin 0.9s linear infinite;
    }
    .bar {
      position: relative;
      display: block;
      height: 6px;
      margin-top: var(--space-1);
      overflow: hidden;
      border-radius: var(--radius-pill);
      background: color-mix(in srgb, var(--tone-info) 18%, transparent);
    }
    .bar > span {
      position: absolute;
      inset-block: 0;
      width: 40%;
      border-radius: inherit;
      background: var(--tone-info);
      animation: slide 1.4s ease-in-out infinite;
    }
    @keyframes slide {
      from { left: -40%; }
      to { left: 100%; }
    }
    /* Reduced motion: nothing moves, but the state stays obvious: a full striped bar and a solid ring. */
    @media (prefers-reduced-motion: reduce) {
      .ring { animation: none; border-color: var(--tone-info); border-right-color: transparent; }
      .bar > span {
        animation: none;
        left: 0;
        width: 100%;
        background: repeating-linear-gradient(-45deg, var(--tone-info) 0 8px, color-mix(in srgb, var(--tone-info) 55%, transparent) 8px 16px);
      }
    }
    button { flex: none; align-self: center; }
  `,
})
export class ReviewWaiting {
  readonly strip = input<ReviewStrip | null>(null);
  /** Whether the viewer is the learner ("Your submission…"). */
  readonly learner = input(true);
  readonly busy = input(false);
  readonly request = output<void>();

  protected readonly headline = computed(() => (this.learner() ? 'Your submission is being reviewed' : 'This submission is being reviewed'));
  protected readonly seconds = computed(() => {
    const s = this.strip();
    return s && (s.kind === 'queued' || s.kind === 'running') ? elapsed(s.seconds) : '';
  });
  /** Changes with the state only, so screen readers hear each step once. */
  protected readonly announcement = computed(() => {
    const s = this.strip();
    switch (s?.kind) {
      case 'queued':
        return `${this.headline()}: queued.`;
      case 'running':
        return `${this.headline()}: running.`;
      case 'done':
        return `Review done: ${s.verdict}, ${s.met} of ${s.total} objectives met.`;
      case 'failed':
        return 'Review failed — request again.';
      default:
        return '';
    }
  });
}
