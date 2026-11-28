import { inject } from '@angular/core';
import { type CanMatchFn, Router } from '@angular/router';
import { ApiClient, Session, type Kata, type Me } from '@katalog/shared';

/** The browser's guess at "may write the kata" (repos.CanWrite); the api decides and answers `forbidden`. */
export function mayWriteKata(k: Pick<Kata, 'owner'>, me: Me | null | undefined): boolean {
  return !!me && (k.owner.toLowerCase() === me.handle.toLowerCase() || (k.owner === 'katalog' && me.role === 'admin'));
}

/**
 * canMatch of the Settings tab (kata-settings-tab design.md Decision 2): for a user who may not write the
 * kata it does not match, so `/katas/<owner>/<name>/settings` falls through to `**`, the not-found page
 * without the kata's header, and the tab is never created. Signed out it matches, and the route's
 * `authGuard` sends to sign-in. Only when the owner segment is not the user's handle (admins, an old handle)
 * does it ask the api.
 */
export const kataWriter: CanMatchFn = () => matchKata(mayWriteKata, false);

/** "May see the kata's pending and held versions" (kata-checks design.md Decisions 11, 20): writers and admins. */
export function maySeeKataChecks(k: Pick<Kata, 'owner'>, me: Me | null | undefined): boolean {
  return mayWriteKata(k, me) || me?.role === 'admin';
}

/** Only when the owner segment is not the user's handle (and, with `admins`, the user is no admin) does it ask the api. */
async function matchKata(may: (k: Pick<Kata, 'owner'>, me: Me) => boolean, admins: boolean): Promise<boolean> {
  // Everything injected before the first await: the injection context ends there.
  const session = inject(Session);
  const api = inject(ApiClient);
  const seg = inject(Router).getCurrentNavigation()?.extractedUrl.root.children['primary']?.segments.map((s) => s.path) ?? [];
  const [owner, name] = [seg[1] ?? '', seg[2] ?? ''];
  if (session.me() === undefined) await session.load();
  const me = session.me();
  if (!me) return true;
  if (owner.toLowerCase() === me.handle.toLowerCase() || (admins && me.role === 'admin')) return true;
  try {
    const k = await api.get<Kata>(`/api/v1/katas/${encodeURIComponent(owner)}/${encodeURIComponent(name)}`);
    return may(k, me);
  } catch {
    return false;
  }
}
