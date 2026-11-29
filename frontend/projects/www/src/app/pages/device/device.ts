import { Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { Action, ApiClient, ApiError, Field, Notice, Page, Props, Section, Session, formatDate, formatRelative, messageFor, type DeviceAuthorization } from '@katalog/shared';

type State = 'enter' | 'confirm' | 'done' | 'problem';

// design.md Decisions 8 and 9 (one-step-setup): the page that approves a `katalog login` code (device grant).
@Component({
  selector: 'kt-device-page',
  imports: [FormsModule, Action, Field, Notice, Page, Props, Section],
  template: `
    <kt-page heading="Log in a device">
      <kt-section heading="Approve a terminal login" icon="key">
        @if (framed) {
          <p>Open this page directly in your browser.</p>
        } @else {
          @switch (state()) {
            @case ('enter') {
              <form class="kit-form" (ngSubmit)="lookup(code)">
                <kt-field label="Code from your terminal" [error]="fieldError()" required>
                  <input class="code-input kit-mono" name="code" [(ngModel)]="code" autocomplete="off" autocapitalize="characters" spellcheck="false" required />
                </kt-field>
                <button ktAction tone="primary" type="submit" [busy]="busy()">Continue</button>
              </form>
            }
            @case ('confirm') {
              @if (req(); as r) {
                <p class="code kit-mono" data-testid="user-code">{{ r.userCode }}</p>
                <p>Check that your terminal shows exactly this code.</p>
                <kt-props [items]="props()" />
                <kt-notice tone="warn" icon="alert">
                  Only approve if you started this yourself, just now, by running a command in your own terminal. If someone sent you
                  this page, or the code differs from your terminal, deny it.
                </kt-notice>
                @if (problem(); as p) { <kt-notice tone="bad">{{ p }}</kt-notice> }
                <div class="kit-form-actions split" data-testid="decision">
                  <button ktAction type="button" [busy]="busy()" (click)="decide('deny')">Deny</button>
                  <button ktAction tone="primary" type="button" [busy]="busy()" (click)="decide('approve')">Approve</button>
                </div>
              }
            }
            @case ('done') {
              <kt-notice tone="ok" icon="ok">
                {{ approved() ? 'Your terminal is logged in. You can close this page.' : 'Denied. Your terminal will report that the login was refused.' }}
              </kt-notice>
            }
            @case ('problem') {
              <kt-notice tone="bad">{{ problem() }}</kt-notice>
            }
          }
        }
      </kt-section>
    </kt-page>
  `,
  styles: `
    :host { display: contents; }
    .code { font-size: 2.25rem; letter-spacing: 0.2em; margin: 0; }
    /* consent-page: the code is typed as large and monospaced as it is shown. */
    .code-input { height: auto; padding-block: var(--space-2); font-size: var(--font-size-2xl); letter-spacing: 0.2em; text-transform: uppercase; }
  `,
})
export class DevicePage {
  private readonly api = inject(ApiClient);
  private readonly me = inject(Session).me;

  /** `?user_code=` from verification_uri_complete (RFC 8628). */
  readonly userCode = input<string | undefined>(undefined, { alias: 'user_code' });

  protected readonly framed = window.top !== window.self;
  protected readonly state = signal<State>('enter');
  protected readonly req = signal<DeviceAuthorization | null>(null);
  protected readonly busy = signal(false);
  protected readonly approved = signal(false);
  protected readonly problem = signal<string | null>(null);
  protected readonly fieldError = signal<string | null>(null);
  protected code = '';

  protected readonly props = computed(() => {
    const r = this.req();
    if (!r) return [];
    return [
      { label: 'Application', value: r.client.name },
      { label: 'Account', value: '@' + (this.me()?.handle ?? '') },
      { label: 'Access', value: r.scopes.map((s) => s.description).join(' ') },
      { label: 'For', value: r.resourceName },
      { label: 'Requested', value: `${formatRelative(new Date(r.requestedAt), new Date())} (${formatDate(new Date(r.requestedAt), true)})` },
    ];
  });

  constructor() {
    effect(() => {
      const c = this.userCode();
      if (c) {
        this.code = c;
        untracked(() => void this.lookup(c));
      }
    });
  }

  protected async lookup(raw: string): Promise<void> {
    const code = raw.trim();
    if (!code) return;
    this.busy.set(true);
    this.fieldError.set(null);
    this.problem.set(null);
    try {
      const r = await this.api.get<DeviceAuthorization>(this.url(code));
      this.req.set(r);
      if (r.status === 'pending') this.state.set('confirm');
      else this.fail(new ApiError(409, 'already_decided', ''));
    } catch (e) {
      this.fail(e);
    } finally {
      this.busy.set(false);
    }
  }

  protected async decide(what: 'approve' | 'deny'): Promise<void> {
    const r = this.req();
    if (!r) return;
    this.busy.set(true);
    this.problem.set(null);
    try {
      await this.api.post(this.url(r.userCode) + '/' + what, {});
      this.approved.set(what === 'approve');
      this.state.set('done');
      history.replaceState(history.state, '', location.pathname); // a reload must not show a stale request
    } catch (e) {
      this.fail(e);
    } finally {
      this.busy.set(false);
    }
  }

  private url(code: string): string {
    return `/api/v1/auth/device/${encodeURIComponent(code)}`;
  }

  private fail(e: unknown): void {
    if (e instanceof ApiError && e.code === 'invalid_user_code') {
      this.fieldError.set(messageFor(e));
      this.state.set('enter');
    } else {
      this.problem.set(messageFor(e));
      if (this.state() !== 'confirm') this.state.set('problem');
    }
  }
}
