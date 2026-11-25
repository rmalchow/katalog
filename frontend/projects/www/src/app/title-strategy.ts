import { Injectable, inject } from '@angular/core';
import { Title } from '@angular/platform-browser';
import { TitleStrategy, type RouterStateSnapshot } from '@angular/router';
import { InstanceInfo } from '@katalog/shared';

/**
 * Document title "<page title> · <instance name>". Routes set `title` (a string or a ResolveFn);
 * a page whose title is only known after loading calls `inject(PageTitle).set(kata.title)`.
 */
@Injectable({ providedIn: 'root' })
export class PageTitle extends TitleStrategy {
  private readonly title = inject(Title);
  private readonly info = inject(InstanceInfo);

  override updateTitle(snapshot: RouterStateSnapshot): void {
    this.set(this.buildTitle(snapshot));
  }

  set(page?: string): void {
    const name = this.info.instance()?.name ?? 'Katalog';
    this.title.setTitle(page ? `${page} · ${name}` : name);
  }
}
