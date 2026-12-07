import { Injectable, inject, provideAppInitializer, signal, type EnvironmentProviders } from '@angular/core';
import { Router, type CanActivateFn } from '@angular/router';
import { ApiClient } from './api';
import type { Me } from './models';

/** Who is signed in: `me()` is undefined while loading, null when signed out. */
@Injectable({ providedIn: 'root' })
export class Session {
  private readonly api = inject(ApiClient);
  private readonly router = inject(Router);

  readonly me = signal<Me | null | undefined>(undefined);

  constructor() {
    // A 401 later (session expired) means signed out; pages show their sign-in state.
    this.api.onUnauthorized = () => this.me.set(null);
  }

  async load(): Promise<void> {
    try {
      this.me.set(await this.api.get<Me>('/api/v1/me'));
    } catch {
      // ponytail: any failure (401, api unreachable) counts as signed out; pages that need the
      // api show its own error on their next request.
      this.me.set(null);
    }
  }

  /**
   * Asked before signing out; resolving false keeps the session (the www workbench's leave check when work is not
   * on Katalog, workbench-machine design.md Decision 7). Null: nothing to ask.
   */
  beforeSignOut: (() => Promise<boolean>) | null = null;

  async signOut(): Promise<void> {
    if (this.beforeSignOut && !(await this.beforeSignOut())) return;
    try {
      await this.api.post('/api/v1/auth/logout');
    } finally {
      this.me.set(null);
      await this.router.navigateByUrl('/');
    }
  }
}

/** Loads the session once before the app starts. */
export function provideSession(): EnvironmentProviders {
  return provideAppInitializer(() => inject(Session).load());
}

/** Signed-out visitors go to /signin?returnTo=<the requested url>. */
export const authGuard: CanActivateFn = async (_route, state) => {
  const session = inject(Session);
  if (session.me() === undefined) await session.load();
  return session.me() ? true : inject(Router).createUrlTree(['/signin'], { queryParams: { returnTo: state.url } });
};
