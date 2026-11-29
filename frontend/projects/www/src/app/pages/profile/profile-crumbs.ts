import { DestroyRef, Injectable, effect, inject, signal } from '@angular/core';
import type { Crumb } from '@katalog/shared';

/**
 * The breadcrumb a page below a profile tab gives the profile layout's band (page-breadcrumbs design.md):
 * provided by ProfileLayout, so the routed children of its outlet share it. null keeps the tab trail
 * `@bob / <Tab>` (profile-crumbs design.md).
 */
@Injectable()
export class ProfileCrumbs {
  readonly crumbs = signal<readonly Crumb[] | null>(null);
}

/**
 * Lets the calling page (an injection context below ProfileLayout) set the band's breadcrumb from
 * `crumbs`, and clears it when the page goes. Outside a ProfileLayout it does nothing.
 */
export function useProfileCrumbs(crumbs: () => readonly Crumb[]): void {
  const target = inject(ProfileCrumbs, { optional: true });
  if (!target) return;
  effect(() => target.crumbs.set(crumbs()));
  inject(DestroyRef).onDestroy(() => target.crumbs.set(null));
}
