import { Component } from '@angular/core';
import { NotFound } from '@katalog/shared';

/** Route `**`, and shown inline by pages whose api answers 404. */
@Component({
  selector: 'kt-not-found-page',
  imports: [NotFound],
  template: `<kt-not-found />`,
})
export class NotFoundPage {}
