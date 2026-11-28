import { Component, computed, inject } from '@angular/core';
import { RouterOutlet } from '@angular/router';
import { Action, Section, Session, Subnav, type SubnavLink } from '@katalog/shared';

/**
 * `/<me>/settings` (settings-tabs design.md Decisions 1, 3, 6): a second, smaller tab row and the routed section.
 * No heading of its own: the profile's h1 names the user, the shown section carries its h2.
 */
@Component({
  selector: 'kt-settings-page',
  imports: [RouterOutlet, Subnav],
  template: `
    <kt-subnav label="Settings" [links]="tabs()" />
    <router-outlet />
  `,
  styles: `
    :host { display: flex; flex-direction: column; gap: var(--space-4); }
    /* Secondary to the profile's tab row: same component, smaller (inherited into its encapsulated styles). */
    kt-subnav { --control-height: 2rem; font-size: var(--font-size-s); }
    router-outlet { display: none; }
  `,
})
export class SettingsPage {
  private readonly session = inject(Session);
  protected readonly tabs = computed<SubnavLink[]>(() => {
    const me = this.session.me();
    const admin = me?.role === 'admin';
    return ['Profile', 'Security', 'Tokens', 'Applications', 'Notifications', ...(admin ? ['Administration'] : [])].map((label) => ({
      label,
      link: ['/', me?.handle, 'settings', label.toLowerCase()],
    }));
  });
}

/** The Administration tab, for admins (its route's `canMatch`). /admin is the admin app on this origin (admin-path). */
@Component({
  selector: 'kt-settings-administration',
  imports: [Action, Section],
  template: `
    <kt-section heading="Administration" icon="shield">
      <p>You are an administrator of this instance.</p>
      <p><a ktAction icon="external" href="/admin">Open the admin application</a></p>
    </kt-section>
  `,
})
export class AdministrationSection {}
