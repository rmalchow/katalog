import { ChangeDetectionStrategy, Component, booleanAttribute, input, output } from '@angular/core';
import { ErrorAlert } from '../../ui/error-alert';
import { Action } from './action';
import { Illustration, type IllustrationName } from './illustration';

/**
 * <kt-state kind="loading|empty|error" [error]="e" (retry)="load()">: the one way to show a load in
 * progress (skeleton bars after 300 ms), an empty result (message or default slot), or a failure
 * (error alert for `error`, generic sentence without one, plus Retry unless `retryable` is false). `message`
 * is the empty text; `illustration` puts a line drawing above it, centred (line-art-illustrations design.md
 * Decision 4).
 */
@Component({
  selector: 'kt-state',
  imports: [Action, ErrorAlert, Illustration],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @switch (kind()) {
      @case ('loading') {
        <div class="skeleton kit-reveal" aria-busy="true" aria-label="Loading" role="status">
          <span></span><span></span><span></span><span></span>
        </div>
      }
      @case ('empty') {
        <div class="empty" [class.illustrated]="!!illustration()">
          @if (illustration(); as name) { <kt-illustration [name]="name" /> }
          <div class="text">{{ message() }}<ng-content /></div>
        </div>
      }
      @case ('error') {
        <div class="error">
          <kt-error-alert [error]="error() ?? true" />
          @if (retryable()) {
            <button ktAction type="button" icon="refresh" (click)="retry.emit()">Retry</button>
          }
        </div>
      }
    }
  `,
  styles: `
    :host { display: block; }
    .skeleton { display: flex; flex-direction: column; gap: var(--space-2); }
    .skeleton span { height: 1.25rem; border-radius: var(--radius-s); background: var(--color-skeleton); animation: kit-pulse 1.4s ease-in-out infinite; }
    .skeleton span:nth-child(even) { width: 70%; }
    .empty { color: var(--color-text-muted); }
    .illustrated { display: flex; flex-direction: column; align-items: center; gap: var(--space-3); padding-block: var(--space-2); text-align: center; }
    .illustrated kt-illustration { width: clamp(7rem, 28vw, 10rem); }
    .illustrated .text { max-width: 40ch; }
    .error { display: flex; flex-direction: column; align-items: flex-start; gap: var(--space-3); }
    .error kt-error-alert { align-self: stretch; }
  `,
})
export class State {
  readonly kind = input.required<'loading' | 'empty' | 'error'>();
  readonly message = input<string | null | undefined>();
  readonly error = input<unknown>();
  /** A line drawing above the empty text; none by default. */
  readonly illustration = input<IllustrationName | null>(null);
  readonly retry = output<void>();

  /** Whether the error state offers Retry; set false where retrying makes no sense. */
  readonly retryable = input(true, { transform: booleanAttribute });
}
