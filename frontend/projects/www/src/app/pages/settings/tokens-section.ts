import { Component, ElementRef, Injector, afterNextRender, inject, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { Action, ApiClient, Badge, Confirm, Dialog, ErrorAlert, Field, Identifier, List, Row, Section, Time, UnsavedInput, type Token } from '@katalog/shared';

@Component({
  selector: 'kt-settings-tokens',
  imports: [ReactiveFormsModule, ErrorAlert, Section, List, Row, Badge, Time, Confirm, Dialog, Field, Action, Identifier],
  template: `
    @if (created(); as t) {
      <kt-section heading="Your new token" icon="key" class="new-token">
        <p role="status"><kt-badge tone="ok" icon="ok">Created</kt-badge> Copy your new token now. It is shown only once.</p>
        <div><kt-identifier [value]="t" label="token" copy /></div>
      </kt-section>
    }

    <kt-section heading="Tokens" icon="key">
      <button actions ktAction tone="primary" icon="add" type="button" (click)="created.set(null); open.set(true)">New token</button>
      <p class="muted">Personal access tokens: for git over HTTPS and scripts. Treat them like passwords.</p>
      <kt-error-alert [error]="listError()" />
      <kt-list label="Tokens" [state]="loaded() ? 'ready' : 'loading'" [count]="tokens().length" emptyText="No tokens yet.">
        @for (t of tokens(); track t.id) {
          <li ktRow>
            {{ t.name }}
            <span secondary>
              created <kt-time [value]="t.createdAt" mode="date" />
              · last used @if (t.lastUsedAt) { <kt-time [value]="t.lastUsedAt" /> } @else { never }
              · expires <kt-time [value]="t.expiresAt" mode="date" />
            </span>
            <span end>
              @for (s of t.scopes; track s) { <kt-badge>{{ s }}</kt-badge> }
              <kt-confirm label="Delete" [confirmLabel]="'Delete token ' + t.name" (confirmed)="remove(t.id)" />
            </span>
          </li>
        }
      </kt-list>
    </kt-section>

    <kt-dialog [(open)]="open" heading="New token">
      <form id="token-form" [formGroup]="form" (ngSubmit)="create()" class="kit-form" novalidate>
        <kt-field label="Name" required><input formControlName="name" maxlength="100" autocomplete="off" /></kt-field>
        <fieldset>
          <legend>Scopes</legend>
          @for (s of scopes; track s.id) {
            <label><input type="checkbox" [formControlName]="s.id" /> <code>{{ s.name }}</code> <span class="muted">{{ s.help }}</span></label>
          }
        </fieldset>
        <kt-field label="Expires in (days)"><input type="number" formControlName="days" min="1" max="366" /></kt-field>
        <kt-error-alert [error]="error()" />
      </form>
      <div actions class="kit-inline">
        <button ktAction type="button" (click)="open.set(false)">Cancel</button>
        <button ktAction tone="primary" type="submit" form="token-form" [busy]="busy()" [disabledReason]="form.invalid ? 'Enter a name and a valid expiry' : null">Create token</button>
      </div>
    </kt-dialog>
  `,
  styles: `:host { display: contents; }`,
})
export class TokensSection {
  private readonly api = inject(ApiClient);
  private readonly host = inject<ElementRef<HTMLElement>>(ElementRef).nativeElement;
  private readonly injector = inject(Injector);
  protected readonly scopes = [
    { id: 'katalog', name: 'katalog', help: 'use the api as you (CLI, scripts)' },
    { id: 'gitRead', name: 'git:read', help: 'clone and fetch' },
    { id: 'gitWrite', name: 'git:write', help: 'also push' },
  ] as const;
  protected readonly tokens = signal<Token[]>([]);
  protected readonly loaded = signal(false);
  /** The once-only value: lives in this signal only. */
  protected readonly created = signal<string | null>(null);
  protected readonly open = signal(false);
  protected readonly listError = signal<unknown>(null);
  protected readonly error = signal<unknown>(null);
  protected readonly busy = signal(false);
  protected readonly form = new FormGroup({
    name: new FormControl('', { nonNullable: true, validators: [Validators.required] }),
    katalog: new FormControl(true, { nonNullable: true }),
    gitRead: new FormControl(false, { nonNullable: true }),
    gitWrite: new FormControl(false, { nonNullable: true }),
    days: new FormControl(90, { nonNullable: true, validators: [Validators.required, Validators.min(1), Validators.max(366)] }),
  });

  constructor() {
    void this.load();
    // The open "New token" dialog with typed input is unsaved input (follow-agent design.md Decision 6).
    inject(UnsavedInput).track(() => this.open() && this.form.dirty && !this.busy());
  }

  private async load(): Promise<void> {
    try {
      this.tokens.set((await this.api.get<{ tokens: Token[] }>('/api/v1/me/tokens')).tokens);
    } catch (e) {
      this.listError.set(e);
    } finally {
      this.loaded.set(true);
    }
  }

  protected async create(): Promise<void> {
    const v = this.form.getRawValue();
    const scopes = this.scopes.filter((s) => v[s.id]).map((s) => s.name);
    if (!scopes.length) {
      this.error.set('invalid_scope');
      return;
    }
    this.error.set(null);
    this.busy.set(true);
    try {
      const t = await this.api.post<Token>('/api/v1/me/tokens', { name: v.name.trim(), scopes, expiresInDays: v.days });
      this.created.set(t.token ?? null);
      this.open.set(false);
      // After the dialog has handed focus back to "New token": on to the copy button of the new token.
      afterNextRender(() => this.host.querySelector<HTMLElement>('.new-token kt-identifier button')?.focus(), { injector: this.injector });
      this.form.controls.name.reset();
      await this.load();
    } catch (e) {
      this.error.set(e);
    } finally {
      this.busy.set(false);
    }
  }

  protected async remove(id: string): Promise<void> {
    try {
      await this.api.delete(`/api/v1/me/tokens/${id}`);
      this.tokens.update((l) => l.filter((t) => t.id !== id));
    } catch (e) {
      this.listError.set(e);
    }
  }
}
