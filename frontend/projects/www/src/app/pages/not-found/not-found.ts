import { Component } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Action, NotFound } from '@katalog/shared';

/** Route `**`, and shown inline by pages whose api answers 404: `<kt-not-found-page />`. */
@Component({
  selector: 'kt-not-found-page',
  imports: [NotFound, Action, RouterLink],
  template: `<kt-not-found><a ktAction routerLink="/katas">Browse katas</a></kt-not-found>`,
})
export class NotFoundPage {}
