import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { ApiClient, ErrorAlert, Notice, Section, Session, State, type NotificationPreference } from '@katalog/shared';

type Channel = 'inbox' | 'email';

/** The Notifications section of `/<me>/settings`: a switch per type and channel, each saved on change (notifications design.md Decision 9). */
@Component({
  selector: 'kt-settings-notifications',
  imports: [RouterLink, ErrorAlert, Notice, Section, State],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kt-section heading="Notifications" icon="bell">
      <p class="muted">What reaches your <a [routerLink]="['/', session.me()?.handle, 'inbox']">inbox</a> and your email. Changes are saved at once.</p>
      @if (!verified()) {
        <kt-notice tone="warn" icon="mail">
          Emails are sent only to a verified address. Until you <a [routerLink]="['/', session.me()?.handle, 'settings', 'security']">verify one</a>, no email is sent.
        </kt-notice>
      }
      <kt-error-alert [error]="error()" />
      @if (loadError()) {
        <kt-state kind="error" [error]="loadError()" (retry)="load()" />
      } @else if (!prefs()) {
        <kt-state kind="loading" />
      } @else {
        <table>
          <thead><tr><th scope="col">Notification</th><th scope="col">Inbox</th><th scope="col">Email</th></tr></thead>
          <tbody>
            @for (p of prefs(); track p.type) {
              <tr>
                <th scope="row"><span class="label">{{ p.label }}</span><span class="muted">{{ p.description }}</span></th>
                @for (c of channels; track c) {
                  <td>
                    <input type="checkbox" role="switch" class="kit-switch" [checked]="p[c]"
                           [attr.aria-label]="(c === 'inbox' ? 'Inbox: ' : 'Email: ') + p.label" (change)="save(p.type, c, $any($event.target))" />
                  </td>
                }
              </tr>
            }
          </tbody>
        </table>
      }
      <p class="muted" role="status">{{ status() }}</p>
    </kt-section>
  `,
  styles: `
    :host { display: contents; }
    p { margin: 0; }
    table { width: 100%; border-collapse: collapse; }
    th, td { padding: var(--space-2) var(--space-2); text-align: start; vertical-align: middle; border-top: 1px solid var(--color-border); }
    thead th { border-top: 0; color: var(--color-text-muted); font-size: var(--font-size-s); font-weight: 600; }
    thead th + th, td { width: 5rem; text-align: center; }
    th[scope='row'] { font-weight: 400; }
    .label { display: block; font-weight: 500; }
    th .muted { display: block; font-size: var(--font-size-s); }
  `,
})
export class NotificationsSection {
  private readonly api = inject(ApiClient);
  protected readonly session = inject(Session);
  protected readonly channels: Channel[] = ['inbox', 'email'];
  protected readonly prefs = signal<NotificationPreference[] | null>(null);
  protected readonly loadError = signal<unknown>(null);
  protected readonly error = signal<unknown>(null);
  protected readonly status = signal('');
  protected readonly verified = computed(() => {
    const me = this.session.me();
    return !!me?.email && me.emailVerified;
  });

  constructor() {
    void this.load();
  }

  protected async load(): Promise<void> {
    this.loadError.set(null);
    try {
      this.prefs.set((await this.api.get<{ types: NotificationPreference[] }>('/api/v1/me/notification-preferences')).types);
    } catch (e) {
      this.loadError.set(e);
    }
  }

  /** Saves the type's row (both channels, as the api requires); on failure the switch goes back. */
  protected async save(type: string, channel: Channel, input: HTMLInputElement): Promise<void> {
    const on = input.checked;
    const set = (v: boolean) => this.prefs.update((l) => l?.map((p) => (p.type === type ? { ...p, [channel]: v } : p)) ?? l);
    set(on);
    const p = this.prefs()?.find((x) => x.type === type);
    if (!p) return;
    this.error.set(null);
    this.status.set('');
    try {
      await this.api.put('/api/v1/me/notification-preferences', { types: [{ type, inbox: p.inbox, email: p.email }] });
      this.status.set(`Saved: ${channel === 'inbox' ? 'inbox' : 'email'} ${on ? 'on' : 'off'} for ${p.label}.`);
    } catch (e) {
      set(!on);
      input.checked = !on; // the binding may not see a change if no render ran in between
      this.error.set(e);
    }
  }
}
