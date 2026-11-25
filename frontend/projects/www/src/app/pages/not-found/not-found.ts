import { Component } from '@angular/core';
import { RouterLink } from '@angular/router';

/** Route `**`, and shown inline by pages whose api answers 404: `<kt-not-found />`. */
@Component({
  selector: 'kt-not-found',
  imports: [RouterLink],
  template: `
    <section class="stack">
      <h1>Nothing here.</h1>
      <p class="cluster"><a routerLink="/">Home</a> <a routerLink="/katas">Katas</a></p>
    </section>
  `,
})
export class NotFoundPage {}
