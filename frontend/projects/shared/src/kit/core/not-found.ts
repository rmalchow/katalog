import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import { RouterLink, TitleStrategy } from '@angular/router';
import { Action } from './action';
import { Page } from './page';

/**
 * <kt-not-found><a ktAction routerLink="/katas">Browse katas</a></kt-not-found>: the shared 404 body.
 * Also titles the document "Not found" through the app's TitleStrategy, when it offers `set(page)`
 * (both apps' PageTitle do), so a page that turns into a 404 after loading needs no code for it.
 */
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
export class NotFound {
  constructor() {
    const strategy = inject(TitleStrategy, { optional: true }) as (TitleStrategy & { set?: (page: string) => void }) | null;
    strategy?.set?.('Not found');
  }
}
