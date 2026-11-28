import { Injectable, inject } from '@angular/core';
import { LocationStrategy } from '@angular/common';
import { Router, type CanActivateFn } from '@angular/router';
import { Session } from '@katalog/shared';

/** Wraps window.location so specs can observe full-page navigations. */
@Injectable({ providedIn: 'root' })
export class PageLocation {
  assign(url: string): void {
    location.assign(url);
  }
}

/**
 * admin-app design.md Decision 5, admin-path; the session is loaded before the first navigation.
 * Signed out: sign in on the public app of this origin and come back here. The app is served below
 * its base href (/admin/), so the return path is the router URL with that prefix, a local path.
 * Signed in but not an admin: /forbidden, before any admin endpoint is called.
 */
export const adminGuard: CanActivateFn = (_route, state) => {
  const me = inject(Session).me();
  if (!me) {
    const back = inject(LocationStrategy).prepareExternalUrl(state.url);
    inject(PageLocation).assign(`/signin?returnTo=${encodeURIComponent(back)}`);
    return false;
  }
  return me.role === 'admin' ? true : inject(Router).createUrlTree(['/forbidden']);
};
