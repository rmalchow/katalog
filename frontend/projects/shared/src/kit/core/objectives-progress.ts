import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { Progress } from './progress';

/**
 * <kt-objectives-progress [met]="0" [total]="3" [hint]="'not reviewed yet'" />: an attempt's progress as a bar
 * with its label beside it ("0 of 3 objectives met", tabular digits in a stable width), review-on-submit
 * design.md Decision 10. With nothing met and a `hint`, the hint takes the empty bar's place. `compact` reads
 * "0 of 3 met" for list rows. `size="lg"` (the attempt page's summary card, attempt-summary design.md Decision 3,
 * made compact by attempt-summary-compact) draws a small ring (2.5rem) with the count in it instead of the bar,
 * the label in semibold beside it and the hint under the label; the ring stays, empty, while nothing is met.
 */
@Component({
  selector: 'kt-objectives-progress',
  imports: [Progress],
  changeDetection: ChangeDetectionStrategy.OnPush,
  host: { '[attr.data-size]': 'size()', '[attr.data-tone]': 'tone()' },
  template: `
    @if (size() === 'lg') {
      <span
        class="ring"
        role="progressbar"
        aria-valuemin="0"
        [attr.aria-valuenow]="met()"
        [attr.aria-valuemax]="total()"
        [attr.aria-valuetext]="met() + ' of ' + total()"
        [attr.aria-label]="text()"
      >
        <svg viewBox="0 0 40 40" focusable="false" aria-hidden="true">
          <circle class="track" cx="20" cy="20" r="17" />
          @if (percent() > 0) {
            <circle class="fill" cx="20" cy="20" r="17" pathLength="100" [attr.stroke-dasharray]="percent() + ' 100'" transform="rotate(-90 20 20)" />
          }
        </svg>
        <span class="count kit-num" aria-hidden="true">{{ met() }}<span class="of">/{{ total() }}</span></span>
      </span>
      <span class="words">
        <span class="label kit-num" data-testid="objectives-progress-label" [style.min-width.ch]="labelWidth()">{{ text() }}</span>
        @if (hint()) {
          <span class="hint" data-testid="objectives-progress-hint">{{ hint() }}</span>
        }
      </span>
    } @else {
      @if (showBar()) {
        <kt-progress [value]="met()" [max]="total()" [label]="text()" [tone]="tone()" />
      }
      <span class="label kit-num" data-testid="objectives-progress-label" [style.min-width.ch]="labelWidth()">{{ text() }}</span>
      @if (!showBar()) {
        <span class="hint" data-testid="objectives-progress-hint">· {{ hint() }}</span>
      }
    }
  `,
  styles: `
    :host { display: inline-flex; align-items: center; gap: var(--space-2); min-width: 0; font-size: var(--font-size-s); }
    kt-progress { flex: none; width: var(--objectives-progress-bar, 6rem); }
    .label { white-space: nowrap; }
    .hint { color: var(--color-text-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }

    :host([data-size='lg']) { gap: var(--space-2); font-size: var(--font-size-s); }
    .ring { position: relative; flex: none; display: grid; place-items: center; width: 2.5rem; height: 2.5rem; }
    .ring svg { position: absolute; inset: 0; width: 100%; height: 100%; }
    .track, .fill { fill: none; stroke-width: 5; }
    .track { stroke: var(--color-border-strong); opacity: 0.55; }
    .fill { stroke: var(--color-primary); stroke-linecap: round; transition: stroke-dasharray var(--transition-fast); }
    :host([data-tone='ember']) .fill { stroke: var(--color-ember); }
    :host([data-tone='ok']) .fill { stroke: var(--tone-ok); }
    .count { position: relative; font-size: var(--font-size-xs); font-weight: 700; line-height: 1; color: var(--color-text); }
    .of { font-size: 0.6875rem; font-weight: 600; color: var(--color-text-muted); }
    .words { display: flex; flex-direction: column; gap: 0; min-width: 0; line-height: 1.3; }
    :host([data-size='lg']) .label { font-size: var(--font-size-s); font-weight: 600; color: var(--color-text); white-space: normal; }
    :host([data-size='lg']) .hint { font-size: var(--font-size-xs); white-space: normal; }
    @media (prefers-reduced-motion: reduce) { .fill { transition: none; } }
  `,
})
export class ObjectivesProgress {
  readonly met = input.required<number>();
  readonly total = input.required<number>();
  /** Shown instead of the bar while nothing is met, e.g. "not reviewed yet" or "submit to get a review"; under the label with `size="lg"`. */
  readonly hint = input<string | null>(null);
  readonly compact = input(false);
  /** `ember`: the viewer's own open attempt; `ok`: a passed attempt. */
  readonly tone = input<'primary' | 'ember' | 'ok'>('primary');
  /** `lg`: a small ring with the count in it and a semibold label, for the attempt page's summary card. */
  readonly size = input<'m' | 'lg'>('m');

  protected readonly showBar = computed(() => !(this.met() === 0 && this.hint()));
  protected readonly text = computed(() => `${this.met()} of ${this.total()} ${this.compact() ? 'met' : 'objectives met'}`);
  protected readonly percent = computed(() => (this.total() > 0 ? Math.min(100, Math.max(0, (this.met() / this.total()) * 100)) : 0));
  /** Room for the widest count of this total, so the label does not jump as objectives are met. */
  protected readonly labelWidth = computed(() => {
    const digits = String(this.total()).length;
    return 2 * digits + (this.compact() ? 8 : 19);
  });
}

/** The hint for an attempt with nothing met: "submit to get a review" before any submission, "not reviewed yet" while waiting. */
export function progressHint(a: { progress: { met: number }; submissionCount: number; status: string }): string | null {
  if (a.progress.met > 0) return null;
  if (a.submissionCount === 0) return 'submit to get a review';
  if (a.status === 'submitted') return 'not reviewed yet';
  return null;
}
