import { DatePipe } from '@angular/common';
import { Component, inject, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { ApiClient, type Token } from '@katalog/shared';
import { ConfirmDialog } from '../../../ui/confirm-dialog';
import { CopyCommand } from '../../../ui/copy-command';
import { ErrorAlert } from '../../../ui/error-alert';

@Component({
  selector: 'kt-account-tokens-page',
  imports: [ReactiveFormsModule, DatePipe, ErrorAlert, ConfirmDialog, CopyCommand],
  template: `
    <h1>Tokens</h1>
    <p>Personal access tokens: for git over HTTPS and scripts. Treat them like passwords.</p>
    <form [formGroup]="form" (ngSubmit)="create()" class="stack">
      <label>Name <input formControlName="name" maxlength="100" /></label>
      <fieldset>
        <legend>Scopes</legend>
        @for (s of scopes; track s.id) {
          <label><input type="checkbox" [formControlName]="s.id" /> <code>{{ s.name }}</code> <span class="muted">{{ s.help }}</span></label>
        }
      </fieldset>
      <label>Expires in (days) <input type="number" formControlName="days" min="1" max="366" /></label>
      <kt-error-alert [error]="error()" />
      <p><button [disabled]="form.invalid || busy()">Create token</button></p>
    </form>

    @if (created(); as t) {
      <div class="card stack" role="status">
        <p>Copy your new token now. It is shown only once.</p>
        <kt-copy-command [command]="t" />
      </div>
    }

    @if (tokens().length) {
      <table>
        <thead><tr><th>Name</th><th>Scopes</th><th>Created</th><th>Expires</th><th>Last used</th><th></th></tr></thead>
        <tbody>
          @for (t of tokens(); track t.id) {
            <tr>
              <td>{{ t.name }}</td>
              <td>{{ t.scopes.join(', ') }}</td>
              <td>{{ t.createdAt | date: 'yyyy-MM-dd' }}</td>
              <td>{{ t.expiresAt | date: 'yyyy-MM-dd' }}</td>
              <td>{{ t.lastUsedAt ? (t.lastUsedAt | date: 'yyyy-MM-dd') : 'never' }}</td>
              <td><button type="button" class="danger" (click)="pending.set(t.id); dlg.open()">Delete</button></td>
            </tr>
          }
        </tbody>
      </table>
    } @else if (loaded()) {
      <p class="muted">No tokens yet.</p>
    }
    <kt-confirm-dialog #dlg heading="Delete token?" confirmLabel="Delete" danger (confirmed)="remove()">
      <p>Anything using it stops working.</p>
    </kt-confirm-dialog>
  `,
})
export class AccountTokensPage {
  private readonly api = inject(ApiClient);
  protected readonly scopes = [
    { id: 'katalog', name: 'katalog', help: 'use the api as you (CLI, scripts)' },
    { id: 'gitRead', name: 'git:read', help: 'clone and fetch' },
    { id: 'gitWrite', name: 'git:write', help: 'also push' },
  ] as const;
  protected readonly tokens = signal<Token[]>([]);
  protected readonly loaded = signal(false);
  /** The once-only value: lives in this signal only. */
  protected readonly created = signal<string | null>(null);
  protected readonly pending = signal<string | null>(null);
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
  }

  private async load(): Promise<void> {
    try {
      this.tokens.set((await this.api.get<{ tokens: Token[] }>('/api/v1/me/tokens')).tokens);
    } catch (e) {
      this.error.set(e);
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
      this.form.controls.name.reset();
      await this.load();
    } catch (e) {
      this.error.set(e);
    } finally {
      this.busy.set(false);
    }
  }

  protected async remove(): Promise<void> {
    const id = this.pending();
    if (!id) return;
    try {
      await this.api.delete(`/api/v1/me/tokens/${id}`);
      this.tokens.update((l) => l.filter((t) => t.id !== id));
    } catch (e) {
      this.error.set(e);
    }
  }
}
