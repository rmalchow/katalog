import { Injectable, inject } from '@angular/core';
import { Router, type CanActivateFn } from '@angular/router';
import { InstanceInfo, Session } from '@katalog/shared';

/** Wraps window.location so specs can observe full-page navigations. */
@Injectable({ providedIn: 'root' })
export class PageLocation {
  assign(url: string): void {
    location.assign(url);
  }
}

/**
 * admin-app design.md Decision 5; the session and instance are loaded before the first navigation.
 * Signed out: sign in on the public site and come back here (needs `urls.admin`, else the
 * configuration page: without it the session cannot reach this host and a sign-in would loop).
 * Signed in but not an admin: /forbidden, before any admin endpoint is called.
 */
export const adminGuard: CanActivateFn = (_route, state) => {
  const me = inject(Session).me();
  const urls = inject(InstanceInfo).instance()?.urls;
  if (!me) {
    if (!urls?.admin) return inject(Router).createUrlTree(['/not-configured']);
    inject(PageLocation).assign(`${urls.public}/signin?returnTo=${encodeURIComponent(urls.admin + state.url)}`);
    return false;
  }
  return me.role === 'admin' ? true : inject(Router).createUrlTree(['/forbidden']);
};
