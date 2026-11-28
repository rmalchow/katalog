import { Component, computed, inject, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { Router } from '@angular/router';
import { Action, ApiClient, ErrorAlert, Field, Section, Session, Toasts, UnsavedInput, VISIBILITY_LABEL, type Me, type Visibility } from '@katalog/shared';

// Same rule as backend/internal/identity/handle.go (2-39 chars, hyphen-separated [a-z0-9]).
export const HANDLE_PATTERN = /^[a-z0-9]+(-[a-z0-9]+)*$/;


@Component({
  selector: 'kt-settings-profile',
  imports: [ReactiveFormsModule, ErrorAlert, Section, Field, Action],
  template: `
    @if (me(); as m) {
      <form [formGroup]="form" (ngSubmit)="save(m)" class="kit-form" novalidate>
        <kt-section heading="Profile" icon="user">
          <div class="kit-form">
            <kt-field label="Handle" [error]="form.controls.handle.invalid && form.controls.handle.touched ? '2 to 39 lowercase letters, digits and single hyphens.' : null"
              [hint]="'Changing it changes your profile URL and the git URLs of your repositories (/git/' + m.handle + '/...).'">
              <input formControlName="handle" autocomplete="username" />
            </kt-field>
            <kt-field label="Display name">
              <input formControlName="displayName" autocomplete="name" />
            </kt-field>
            <kt-field label="Tagline" hint="One line, at most 80 characters.">
              <input formControlName="tagline" maxlength="80" />
            </kt-field>
            <fieldset class="kit-choices">
              <legend>Profile visible to</legend>
              <label><input type="radio" formControlName="visibility" value="default" />
                <span>Instance default<small>{{ label(m.profileVisibilityDefault) }}</small></span></label>
              @for (v of visibilities; track v) {
                <label><input type="radio" formControlName="visibility" [value]="v" /> <span>{{ label(v) }}</span></label>
              }
            </fieldset>
            <fieldset class="kit-choices">
              <legend>Activity</legend>
              <label><input type="checkbox" formControlName="showActivity" />
                <span>Show my activity on my profile<small>Days and how much you did on each, without kata names, for everyone who can see your profile.</small></span></label>
            </fieldset>
            <kt-error-alert [error]="error()" />
            <div class="kit-form-actions">
              <button ktAction tone="primary" type="submit" [busy]="busy()" [disabledReason]="form.invalid ? 'Fix the handle first' : null">Save</button>
            </div>
          </div>
        </kt-section>
      </form>
    }
  `,
  styles: `:host { display: contents; }`,
})
export class ProfileSection {
  private readonly api = inject(ApiClient);
  private readonly session = inject(Session);
  private readonly router = inject(Router);
  protected readonly me = computed(() => this.session.me() ?? null);
  protected readonly visibilities: Visibility[] = ['public', 'signed_in', 'private'];
  protected readonly error = signal<unknown>(null);
  protected readonly busy = signal(false);
  private readonly toasts = inject(Toasts);
  protected readonly form = new FormGroup({
    handle: new FormControl('', { nonNullable: true, validators: [Validators.minLength(2), Validators.maxLength(39), Validators.pattern(HANDLE_PATTERN)] }),
    displayName: new FormControl('', { nonNullable: true }),
    tagline: new FormControl('', { nonNullable: true }),
    visibility: new FormControl<Visibility | 'default'>('default', { nonNullable: true }),
    showActivity: new FormControl(true, { nonNullable: true }),
  });

  constructor() {
    const m = this.me();
    if (m) this.fill(m);
    inject(UnsavedInput).track(() => this.form.dirty && !this.busy()); // follow-agent design.md Decision 6
  }

  protected label(v: Visibility): string {
    return VISIBILITY_LABEL[v];
  }

  private fill(m: Me): void {
    this.form.reset({ handle: m.handle, displayName: m.displayName, tagline: m.tagline ?? '', visibility: m.profileVisibility ?? 'default', showActivity: m.showActivity });
  }

  protected async save(m: Me): Promise<void> {
    const v = this.form.getRawValue();
    const body: Record<string, unknown> = {};
    if (v.handle !== m.handle) body['handle'] = v.handle;
    if (v.displayName !== m.displayName) body['displayName'] = v.displayName;
    if (v.tagline !== (m.tagline ?? '')) body['tagline'] = v.tagline;
    const vis = v.visibility === 'default' ? null : v.visibility;
    if (vis !== m.profileVisibility) body['profileVisibility'] = vis;
    if (v.showActivity !== m.showActivity) body['showActivity'] = v.showActivity;
    this.error.set(null);
    if (!Object.keys(body).length) return;
    this.busy.set(true);
    try {
      const updated = await this.api.patch<Me>('/api/v1/me', body);
      this.session.me.set(updated);
      this.fill(updated);
      this.toasts.success('Profile saved');
      // /<old>/settings would now be another user's own-only tab (profile-hub Decision 4).
      if (updated.handle !== m.handle) await this.router.navigate(['/', updated.handle, 'settings', 'profile'], { replaceUrl: true });
    } catch (e) {
      this.error.set(e);
    } finally {
      this.busy.set(false);
    }
  }
}
