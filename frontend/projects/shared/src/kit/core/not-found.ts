import { ChangeDetectionStrategy, Component } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Action } from './action';
import { Page } from './page';

/** <kt-not-found><a ktAction routerLink="/katas">Browse katas</a></kt-not-found>: the shared 404 body. */
@Component({
  selector: 'kt-not-found',
  imports: [Action, Page, RouterLink],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kt-page heading="Page not found" lede="There is nothing at this address.">
      <p class="actions">
        <a ktAction tone="primary" icon="home" routerLink="/">Home</a>
        <ng-content />
      </p>
    </kt-page>
  `,
  styles: `.actions { display: flex; flex-wrap: wrap; gap: var(--space-2); margin: 0; }`,
})
export class NotFound {}
