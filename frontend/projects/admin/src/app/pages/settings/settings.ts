import { Component, inject, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { ApiClient, ApiError, InstanceInfo, type AdminInstance, messageFor, type Visibility } from '@katalog/shared';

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
  imports: [ReactiveFormsModule],
  template: `
    <h1>Settings</h1>
    @if (loadError(); as m) { <p class="alert" role="alert">{{ m }}</p> }
    @if (current()) {
      <form [formGroup]="form" (ngSubmit)="save()" class="stack">
        <h2>Instance</h2>
        <label>Name <input formControlName="name" /></label>
        <label><input type="checkbox" formControlName="passwordAuth" /> Password sign-in</label>
        <label><input type="checkbox" formControlName="selfSignup" /> Self-signup (needs password sign-in)</label>
        <label>Default profile visibility
          <select formControlName="profileVisibility">
            <option value="public">public</option>
            <option value="signed_in">signed_in</option>
            <option value="private">private</option>
          </select>
        </label>
        <p class="muted">Users who did not choose follow this, also after a change.</p>
        <label>Imprint URL <input formControlName="imprint" /></label>
        <label>Privacy URL <input formControlName="privacy" /></label>
        @if (error(); as m) { <p class="alert" role="alert">{{ m }}</p> }
        @if (saved()) { <p class="alert ok" role="status">Saved.</p> }
        <p><button [disabled]="busy()">Save</button></p>
      </form>
    }
    <section class="stack">
      <h2>Search index</h2>
      <p>Rebuild the semantic search index from the published katas.</p>
      <p><button type="button" id="reindex" [disabled]="reindexing()" (click)="reindex()">Rebuild index</button></p>
      @if (queued() !== null) { <p class="alert ok" role="status">{{ queued() }} katas queued.</p> }
      @if (reindexError(); as m) { <p class="alert" role="alert">{{ m }}</p> }
    </section>
  `,
})
export class SettingsPage {
  private readonly api = inject(ApiClient);
  private readonly info = inject(InstanceInfo);
  protected readonly current = signal<AdminInstance | null>(null);
  protected readonly loadError = signal<string | null>(null);
  protected readonly error = signal<string | null>(null);
  protected readonly busy = signal(false);
  protected readonly saved = signal(false);
  protected readonly reindexing = signal(false);
  protected readonly queued = signal<number | null>(null);
  protected readonly reindexError = signal<string | null>(null);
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
    this.saved.set(false);
    if (!Object.keys(body).length) return;
    this.busy.set(true);
    try {
      this.fill(await this.api.patch<AdminInstance>('/api/v1/admin/instance', body));
      this.saved.set(true);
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
