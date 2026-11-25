import { Injectable } from '@angular/core';

/** Wraps window.location so specs can observe full-page navigations. */
@Injectable({ providedIn: 'root' })
export class PageLocation {
  assign(url: string): void {
    location.assign(url);
  }
}
