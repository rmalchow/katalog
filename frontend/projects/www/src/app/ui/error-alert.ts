import { Component, computed, input } from '@angular/core';
import { messageFor } from '@katalog/shared';

/** The sentence for an error (ApiError, code string, anything); renders nothing for null/undefined. */
@Component({
  selector: 'kt-error-alert',
  template: `@if (message(); as m) { <p class="alert" role="alert">{{ m }}</p> }`,
})
export class ErrorAlert {
  readonly error = input<unknown>(null);
  protected readonly message = computed(() => {
    const e = this.error();
    return e == null ? null : messageFor(e);
  });
}
