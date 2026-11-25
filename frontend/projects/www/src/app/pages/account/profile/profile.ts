import { Component, computed, inject, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { ApiClient, Session, type Me, type Visibility } from '@katalog/shared';
import { ErrorAlert } from '../../../ui/error-alert';

// Same rule as backend/internal/identity/handle.go (2-39 chars, hyphen-separated [a-z0-9]).
export const HANDLE_PATTERN = /^[a-z0-9]+(-[a-z0-9]+)*$/;

const labels: Record<Visibility, string> = { public: 'Everyone', signed_in: 'Signed-in users', private: 'Only me and admins' };

@Component({
  selector: 'kt-account-profile-page',
  imports: [ReactiveFormsModule, ErrorAlert],
  template: `
    <h1>Profile</h1>
    @if (me(); as m) {
      <form [formGroup]="form" (ngSubmit)="save(m)" class="stack">
        <label>Handle
          <input formControlName="handle" autocomplete="username" [attr.aria-invalid]="form.controls.handle.invalid && form.controls.handle.touched" />
        </label>
        @if (form.controls.handle.invalid && form.controls.handle.touched) {
          <p class="field-error">2 to 39 lowercase letters, digits and single hyphens.</p>
        }
        <p class="alert">Changing it changes your profile URL and the git URLs of your repositories (/git/{{ m.handle }}/...).</p>
        <label>Display name <input formControlName="displayName" autocomplete="name" /></label>
        <fieldset>
          <legend>Profile visible to</legend>
          <label><input type="radio" formControlName="visibility" value="default" /> Instance default ({{ label(m.profileVisibilityDefault) }})</label>
          @for (v of visibilities; track v) {
            <label><input type="radio" formControlName="visibility" [value]="v" /> {{ label(v) }}</label>
          }
        </fieldset>
        <kt-error-alert [error]="error()" />
        @if (saved()) { <p class="alert ok" role="status">Saved.</p> }
        <p><button [disabled]="busy() || form.invalid">Save</button></p>
      </form>
    }
  `,
})
export class AccountProfilePage {
  private readonly api = inject(ApiClient);
  private readonly session = inject(Session);
  protected readonly me = computed(() => this.session.me() ?? null);
  protected readonly visibilities: Visibility[] = ['public', 'signed_in', 'private'];
  protected readonly error = signal<unknown>(null);
  protected readonly busy = signal(false);
  protected readonly saved = signal(false);
  protected readonly form = new FormGroup({
    handle: new FormControl('', { nonNullable: true, validators: [Validators.minLength(2), Validators.maxLength(39), Validators.pattern(HANDLE_PATTERN)] }),
    displayName: new FormControl('', { nonNullable: true }),
    visibility: new FormControl<Visibility | 'default'>('default', { nonNullable: true }),
  });

  constructor() {
    const m = this.me();
    if (m) this.fill(m);
  }

  protected label(v: Visibility): string {
    return labels[v];
  }

  private fill(m: Me): void {
    this.form.reset({ handle: m.handle, displayName: m.displayName, visibility: m.profileVisibility ?? 'default' });
  }

  protected async save(m: Me): Promise<void> {
    const v = this.form.getRawValue();
    const body: Record<string, unknown> = {};
    if (v.handle !== m.handle) body['handle'] = v.handle;
    if (v.displayName !== m.displayName) body['displayName'] = v.displayName;
    const vis = v.visibility === 'default' ? null : v.visibility;
    if (vis !== m.profileVisibility) body['profileVisibility'] = vis;
    this.error.set(null);
    this.saved.set(false);
    if (!Object.keys(body).length) return;
    this.busy.set(true);
    try {
      const updated = await this.api.patch<Me>('/api/v1/me', body);
      this.session.me.set(updated);
      this.fill(updated);
      this.saved.set(true);
    } catch (e) {
      this.error.set(e);
    } finally {
      this.busy.set(false);
    }
  }
}
