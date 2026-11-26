import { Injectable, inject } from '@angular/core';
import { Title } from '@angular/platform-browser';
import { TitleStrategy, type RouterStateSnapshot } from '@angular/router';

export const APP_NAME = 'Katalog admin';

/**
 * Document title "<page title> · Katalog admin" from the route `title`; a page whose state changes
 * the title after loading (a 404 from the api) calls `inject(PageTitle).set('Not found')`.
 */
@Injectable({ providedIn: 'root' })
export class PageTitle extends TitleStrategy {
  private readonly title = inject(Title);

  override updateTitle(snapshot: RouterStateSnapshot): void {
    this.set(this.buildTitle(snapshot));
  }

  set(page?: string): void {
    this.title.setTitle(page ? `${page} · ${APP_NAME}` : APP_NAME);
  }
}
