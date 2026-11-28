import { Component, inject, signal, viewChild } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { Action, ApiClient, ApiError, Field, InstanceInfo, Notice, Page, Section, Toasts, type AdminInstance, messageFor, VISIBILITY_LABEL, type Visibility } from '@katalog/shared';
import { SettingsHistory } from '../../history';

// Texts for codes only this page produces (design.md Decision 5).
const texts: Record<string, string> = {
  last_sign_in_method: 'No admin could sign in afterwards: link an OIDC identity to an admin account first.',
  semantic_search_off: 'Semantic search is not configured on this instance.',
  search_unavailable: 'The vector database is not reachable.',
};

function textFor(e: unknown): string {
  return (e instanceof ApiError && texts[e.code]) || messageFor(e);
}

@Component({
  selector: 'kt-settings-page',
  imports: [ReactiveFormsModule, Page, Section, Field, Action, Notice, SettingsHistory],
  template: `
    <kt-page heading="Settings">
      @if (loadError(); as m) { <kt-notice tone="bad" icon="alert">{{ m }}</kt-notice> }
      @if (current()) {
        <form [formGroup]="form" (ngSubmit)="save()" class="kit-form">
          <kt-section heading="Instance" icon="settings">
            <div class="kit-grid">
              <kt-field label="Name" wide><input formControlName="name" /></kt-field>
              <kt-field label="Imprint URL"><input formControlName="imprint" /></kt-field>
              <kt-field label="Privacy URL"><input formControlName="privacy" /></kt-field>
            </div>
          </kt-section>
          <kt-section heading="Sign-in" icon="key">
            <label><input type="checkbox" class="kit-switch" role="switch" formControlName="passwordAuth" /> Password sign-in</label>
            <label><input type="checkbox" class="kit-switch" role="switch" formControlName="selfSignup" /> Self-signup (needs password sign-in)</label>
          </kt-section>
          <kt-section heading="Profiles" icon="user">
            <fieldset class="kit-choices">
              <legend>Default profile visibility</legend>
              <label><input type="radio" formControlName="profileVisibility" value="public" /><span>{{ labels.public }}</span></label>
              <label><input type="radio" formControlName="profileVisibility" value="signed_in" /><span>{{ labels.signed_in }}</span></label>
              <label><input type="radio" formControlName="profileVisibility" value="private" /><span>{{ labels.private }}</span></label>
            </fieldset>
            <p class="muted">Users who did not choose follow this, also after a change.</p>
          </kt-section>
          @if (error(); as m) { <kt-notice tone="bad" icon="alert">{{ m }}</kt-notice> }
          <div class="kit-form-actions">
            <button ktAction tone="primary" [busy]="busy()">Save</button>
          </div>
        </form>
      }
      <kt-section heading="Search index" icon="search">
        <p>Rebuild the semantic search index from the published katas.</p>
        <div>
          <button ktAction type="button" id="reindex" [busy]="reindexing()" (click)="reindex()">Rebuild index</button>
        </div>
        @if (queued() !== null) { <kt-notice tone="ok" icon="ok">{{ queued() }} katas queued.</kt-notice> }
        @if (reindexError(); as m) { <kt-notice tone="bad" icon="alert">{{ m }}</kt-notice> }
      </kt-section>
      <kt-settings-history area="instance" />
    </kt-page>
  `,
})
export class SettingsPage {
  private readonly api = inject(ApiClient);
  private readonly info = inject(InstanceInfo);
  private readonly toasts = inject(Toasts);
  protected readonly labels = VISIBILITY_LABEL;
  protected readonly current = signal<AdminInstance | null>(null);
  protected readonly loadError = signal<string | null>(null);
  protected readonly error = signal<string | null>(null);
  protected readonly busy = signal(false);
  protected readonly reindexing = signal(false);
  protected readonly queued = signal<number | null>(null);
  protected readonly reindexError = signal<string | null>(null);
  private readonly history = viewChild(SettingsHistory);
  protected readonly form = new FormGroup({
    name: new FormControl('', { nonNullable: true }),
    passwordAuth: new FormControl(false, { nonNullable: true }),
    selfSignup: new FormControl(false, { nonNullable: true }),
    profileVisibility: new FormControl<Visibility>('public', { nonNullable: true }),
    imprint: new FormControl('', { nonNullable: true }),
    privacy: new FormControl('', { nonNullable: true }),
  });

  constructor() {
    // Without password sign-in self-signup cannot be on (the api rejects the combination).
    this.form.controls.passwordAuth.valueChanges.subscribe((on) => this.syncSelfSignup(on));
    this.api.get<AdminInstance>('/api/v1/admin/instance').then(
      (s) => this.fill(s),
      (e: unknown) => this.loadError.set(textFor(e)),
    );
  }

  private syncSelfSignup(passwordAuth: boolean): void {
    const c = this.form.controls.selfSignup;
    if (passwordAuth) c.enable({ emitEvent: false });
    else {
      c.setValue(false, { emitEvent: false });
      c.disable({ emitEvent: false });
    }
  }

  private fill(s: AdminInstance): void {
    this.current.set(s);
    this.form.reset({
      name: s.name,
      passwordAuth: s.passwordAuth,
      selfSignup: s.selfSignup,
      profileVisibility: s.profileVisibility,
      imprint: s.legal.imprint,
      privacy: s.legal.privacy,
    });
    this.syncSelfSignup(s.passwordAuth);
  }

  protected async save(): Promise<void> {
    const s = this.current();
    if (!s) return;
    const v = this.form.getRawValue();
    const body: Record<string, unknown> = {};
    if (v.name !== s.name) body['name'] = v.name;
    if (v.passwordAuth !== s.passwordAuth) body['passwordAuth'] = v.passwordAuth;
    if (v.selfSignup !== s.selfSignup) body['selfSignup'] = v.selfSignup;
    if (v.profileVisibility !== s.profileVisibility) body['profileVisibility'] = v.profileVisibility;
    const legal: Record<string, string> = {};
    if (v.imprint !== s.legal.imprint) legal['imprint'] = v.imprint;
    if (v.privacy !== s.legal.privacy) legal['privacy'] = v.privacy;
    if (Object.keys(legal).length) body['legal'] = legal;
    this.error.set(null);
    if (!Object.keys(body).length) return;
    this.busy.set(true);
    try {
      this.fill(await this.api.patch<AdminInstance>('/api/v1/admin/instance', body));
      this.toasts.success('Settings saved');
      void this.history()?.load();
      await this.info.load();
    } catch (e) {
      this.error.set(textFor(e));
    } finally {
      this.busy.set(false);
    }
  }

  protected async reindex(): Promise<void> {
    this.reindexing.set(true);
    this.queued.set(null);
    this.reindexError.set(null);
    try {
      this.queued.set((await this.api.post<{ queued: number }>('/api/v1/admin/search/reindex', {})).queued);
    } catch (e) {
      this.reindexError.set(textFor(e));
    } finally {
      this.reindexing.set(false);
    }
  }
}
