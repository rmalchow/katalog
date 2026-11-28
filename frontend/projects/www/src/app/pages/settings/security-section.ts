import { Component, computed, inject, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { Action, ApiClient, Badge, Confirm, ErrorAlert, Field, InstanceInfo, List, Row, Section, Session, UnsavedInput, type Me, type Provider } from '@katalog/shared';

@Component({
  selector: 'kt-settings-security',
  imports: [ReactiveFormsModule, ErrorAlert, Section, Field, Action, Badge, List, Row, Confirm],
  template: `
    @if (me(); as m) {
      <kt-section heading="Email" icon="mail">
        @if (m.email) {
          <p>{{ m.email }} <kt-badge [tone]="m.emailVerified ? 'ok' : 'warn'">{{ m.emailVerified ? 'Verified' : 'Not verified' }}</kt-badge></p>
          @if (!m.emailVerified) {
            <div><button ktAction type="button" (click)="resend(m.email)">Send verification link</button></div>
            @if (resent()) { <p role="status">If the address needs verifying, we sent a link.</p> }
          }
        } @else {
          <p class="muted">No email address.</p>
        }
      </kt-section>

      <kt-section heading="Password" icon="lock">
        @if (m.hasPassword || canSetPassword()) {
          <form [formGroup]="pw" (ngSubmit)="changePassword(m)" class="kit-form" novalidate>
            @if (m.hasPassword) {
              <kt-field label="Current password"><input type="password" formControlName="current" autocomplete="current-password" /></kt-field>
            }
            <kt-field label="New password" hint="10 or more characters.">
              <input type="password" formControlName="next" autocomplete="new-password" />
            </kt-field>
            <kt-error-alert [error]="pwError()" />
            @if (pwDone()) { <p role="status">Password saved.</p> }
            <div class="kit-form-actions">
              <button ktAction tone="primary" type="submit" [busy]="pwBusy()" [disabledReason]="pw.invalid ? 'Enter a new password of 10 or more characters' : null">
                {{ m.hasPassword ? 'Change password' : 'Set password' }}
              </button>
            </div>
          </form>
        } @else {
          <p class="muted">Password sign-in is not available for this account.</p>
        }
      </kt-section>

      <kt-section heading="Linked sign-in methods" icon="shield">
        <kt-error-alert [error]="unlinkError()" />
        @if (m.identities.length) {
          <kt-list label="Linked sign-in methods" [count]="m.identities.length">
            @for (i of m.identities; track i.id) {
              <li ktRow>
                {{ providerName(i.provider) }}
                <span secondary>{{ i.email }}</span>
                <kt-confirm end label="Unlink" [confirmLabel]="'Unlink ' + providerName(i.provider)" (confirmed)="unlink(i.id)" />
              </li>
            }
          </kt-list>
        } @else {
          <p class="muted">No linked sign-in methods.</p>
        }
        @for (p of unlinked(); track p.id) {
          <div><a ktAction [href]="linkHref(p.id)">Link {{ p.name }}</a></div>
        }
      </kt-section>
    }
  `,
  styles: `:host { display: contents; }`,
})
export class SecuritySection {
  private readonly api = inject(ApiClient);
  private readonly session = inject(Session);
  private readonly info = inject(InstanceInfo);
  protected readonly me = computed(() => this.session.me() ?? null);
  protected readonly providers = signal<Provider[]>([]);
  protected readonly resent = signal(false);
  protected readonly pwError = signal<unknown>(null);
  protected readonly pwDone = signal(false);
  protected readonly pwBusy = signal(false);
  protected readonly unlinkError = signal<unknown>(null);
  protected readonly pw = new FormGroup({
    current: new FormControl('', { nonNullable: true }),
    next: new FormControl('', { nonNullable: true, validators: [Validators.required, Validators.minLength(10)] }),
  });
  protected readonly canSetPassword = computed(() => !!this.info.instance()?.passwordAuth && !!this.me()?.email);
  protected readonly unlinked = computed(() => {
    const linked = new Set(this.me()?.identities.map((i) => i.provider));
    return this.providers().filter((p) => !linked.has(p.id));
  });

  constructor() {
    this.info.providers().then((p) => this.providers.set(p), () => undefined);
    inject(UnsavedInput).track(() => this.pw.dirty && !this.pwBusy()); // follow-agent design.md Decision 6
  }

  protected providerName(id: string): string {
    return this.providers().find((p) => p.id === id)?.name ?? id;
  }

  protected linkHref(id: string): string {
    return `/api/v1/auth/oidc/${encodeURIComponent(id)}/start?mode=link&returnTo=${encodeURIComponent(`/${this.me()?.handle}/settings/security`)}`;
  }

  protected async resend(email: string): Promise<void> {
    try {
      await this.api.post('/api/v1/auth/verify/resend', { email });
      this.resent.set(true);
    } catch {
      this.resent.set(false);
    }
  }

  protected async changePassword(m: Me): Promise<void> {
    const v = this.pw.getRawValue();
    this.pwError.set(null);
    this.pwDone.set(false);
    this.pwBusy.set(true);
    try {
      await this.api.post('/api/v1/me/password', m.hasPassword ? { currentPassword: v.current, newPassword: v.next } : { newPassword: v.next });
      this.pw.reset();
      this.pwDone.set(true);
      if (!m.hasPassword) this.session.me.set({ ...m, hasPassword: true });
    } catch (e) {
      this.pwError.set(e);
    } finally {
      this.pwBusy.set(false);
    }
  }

  protected async unlink(id: string): Promise<void> {
    this.unlinkError.set(null);
    try {
      await this.api.delete(`/api/v1/me/identities/${id}`);
      const m = this.me();
      if (m) this.session.me.set({ ...m, identities: m.identities.filter((i) => i.id !== id) });
    } catch (e) {
      this.unlinkError.set(e);
    }
  }
}
