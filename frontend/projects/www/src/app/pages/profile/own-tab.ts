import { inject } from '@angular/core';
import { type CanMatchFn, Router } from '@angular/router';
import { Session } from '@katalog/shared';

/**
 * canMatch of the own-only tabs (profile-hub design.md Decision 3): another user's own-only tab does not
 * match, so it falls through to the `**` child, the not-found page, exactly like `/nobody/inbox`, and its
 * component is never created. Signed out it matches, and the tab's `authGuard` sends to sign-in.
 */
export const ownTab: CanMatchFn = async () => {
  const session = inject(Session);
  if (session.me() === undefined) await session.load();
  const me = session.me();
  const handle = inject(Router).getCurrentNavigation()?.extractedUrl.root.children['primary']?.segments[0]?.path ?? '';
  return !me || handle.toLowerCase() === me.handle;
};
