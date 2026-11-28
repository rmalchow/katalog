import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { Progress } from './progress';

/**
 * <kt-objectives-progress [met]="0" [total]="3" [hint]="'not reviewed yet'" />: an attempt's progress as a bar
 * with its label beside it ("0 of 3 objectives met", tabular digits in a stable width), review-on-submit
 * design.md Decision 10. With nothing met and a `hint`, the hint takes the empty bar's place. `compact` reads
 * "0 of 3 met" for list rows.
 */
@Component({
  selector: 'kt-objectives-progress',
  imports: [Progress],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (showBar()) {
      <kt-progress [value]="met()" [max]="total()" [label]="text()" [tone]="tone()" />
    }
    <span class="label kit-num" data-testid="objectives-progress-label" [style.min-width.ch]="labelWidth()">{{ text() }}</span>
    @if (!showBar()) {
      <span class="hint" data-testid="objectives-progress-hint">· {{ hint() }}</span>
    }
  `,
  styles: `
    :host { display: inline-flex; align-items: center; gap: var(--space-2); min-width: 0; font-size: var(--font-size-s); }
    kt-progress { flex: none; width: var(--objectives-progress-bar, 6rem); }
    .label { white-space: nowrap; }
    .hint { color: var(--color-text-muted); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
  `,
})
export class ObjectivesProgress {
  readonly met = input.required<number>();
  readonly total = input.required<number>();
  /** Shown instead of the bar while nothing is met, e.g. "not reviewed yet" or "submit to get a review". */
  readonly hint = input<string | null>(null);
  readonly compact = input(false);
  readonly tone = input<'primary' | 'ember'>('primary');

  protected readonly showBar = computed(() => !(this.met() === 0 && this.hint()));
  protected readonly text = computed(() => `${this.met()} of ${this.total()} ${this.compact() ? 'met' : 'objectives met'}`);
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
