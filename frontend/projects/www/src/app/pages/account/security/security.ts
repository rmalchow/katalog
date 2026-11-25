import { Component, computed, inject, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { ApiClient, InstanceInfo, Session, type Me, type Provider } from '@katalog/shared';
import { ConfirmDialog } from '../../../ui/confirm-dialog';
import { ErrorAlert } from '../../../ui/error-alert';

@Component({
  selector: 'kt-account-security-page',
  imports: [ReactiveFormsModule, ErrorAlert, ConfirmDialog],
  template: `
    <h1>Security</h1>
    @if (me(); as m) {
      <section class="stack">
        <h2>Email</h2>
        @if (m.email) {
          <p>{{ m.email }} <span class="badge" [class.ok]="m.emailVerified">{{ m.emailVerified ? 'verified' : 'not verified' }}</span></p>
          @if (!m.emailVerified) {
            <p><button type="button" class="secondary" (click)="resend(m.email)">Send verification link</button></p>
            @if (resent()) { <p class="alert ok" role="status">If the address needs verifying, we sent a link.</p> }
          }
        } @else {
          <p class="muted">No email address.</p>
        }
      </section>

      <section class="stack">
        <h2>Password</h2>
        @if (m.hasPassword || canSetPassword()) {
          <form [formGroup]="pw" (ngSubmit)="changePassword(m)" class="stack">
            @if (m.hasPassword) {
              <label>Current password <input type="password" formControlName="current" autocomplete="current-password" /></label>
            }
            <label>New password (10+ characters)
              <input type="password" formControlName="next" autocomplete="new-password" [attr.aria-invalid]="pw.controls.next.invalid && pw.controls.next.touched" />
            </label>
            <kt-error-alert [error]="pwError()" />
            @if (pwDone()) { <p class="alert ok" role="status">Password saved.</p> }
            <p><button [disabled]="pw.invalid || pwBusy()">{{ m.hasPassword ? 'Change password' : 'Set password' }}</button></p>
          </form>
        } @else {
          <p class="muted">Password sign-in is not available for this account.</p>
        }
      </section>

      <section class="stack">
        <h2>Linked sign-in methods</h2>
        @if (m.identities.length) {
          <ul class="stack">
            @for (i of m.identities; track i.id) {
              <li class="cluster">
                <span>{{ providerName(i.provider) }} <span class="muted">{{ i.email }}</span></span>
                <button type="button" class="secondary" (click)="pending.set(i.id); dlg.open()">Unlink</button>
              </li>
            }
          </ul>
        }
        <kt-error-alert [error]="unlinkError()" />
        @for (p of unlinked(); track p.id) {
          <p><a class="button secondary" [href]="linkHref(p.id)">Link {{ p.name }}</a></p>
        }
      </section>

      <kt-confirm-dialog #dlg heading="Unlink sign-in method?" confirmLabel="Unlink" danger (confirmed)="unlink()">
        <p>You will no longer be able to sign in with it.</p>
      </kt-confirm-dialog>
    }
  `,
})
export class AccountSecurityPage {
  private readonly api = inject(ApiClient);
  private readonly session = inject(Session);
  private readonly info = inject(InstanceInfo);
  protected readonly me = computed(() => this.session.me() ?? null);
  protected readonly providers = signal<Provider[]>([]);
  protected readonly pending = signal<string | null>(null);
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
  }

  protected providerName(id: string): string {
    return this.providers().find((p) => p.id === id)?.name ?? id;
  }

  protected linkHref(id: string): string {
    return `/api/v1/auth/oidc/${encodeURIComponent(id)}/start?mode=link&returnTo=${encodeURIComponent('/account/security')}`;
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

  protected async unlink(): Promise<void> {
    const id = this.pending();
    if (!id) return;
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
