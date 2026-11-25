import { ChangeDetectionStrategy, Component, computed, input } from '@angular/core';
import { Notice } from '../kit/core/notice';
import { messageFor } from '../messages';

/** The sentence for an error (ApiError, code string, anything); renders nothing for null/undefined. */
@Component({
  selector: 'kt-error-alert',
  imports: [Notice],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `@if (message(); as m) { <kt-notice tone="bad" icon="alert">{{ m }}</kt-notice> }`,
  styles: `:host { display: block; } :host:empty { display: none; }`,
})
export class ErrorAlert {
  readonly error = input<unknown>(null);
  protected readonly message = computed(() => {
    const e = this.error();
    return e == null ? null : messageFor(e);
  });
}
