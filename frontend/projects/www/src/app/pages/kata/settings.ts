import { Component, computed, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { Router } from '@angular/router';
import {
  Action,
  ApiClient,
  ApiError,
  Confirm,
  CopyCommand,
  DangerOp,
  DangerZone,
  ErrorAlert,
  Field,
  Section,
  UnsavedInput,
  type Kata,
} from '@katalog/shared';
import { KataChecks } from './checks';
import { KataPage } from './kata';

/**
 * `/katas/:owner/:name/settings`: the kata's housekeeping, for users who may write it (kata-settings-tab
 * design.md Decision 3): publishing a draft, the kata checks (kata-checks Decision 20), visibility, rename, and for
 * a draft the danger zone.
 */
@Component({
  selector: 'kt-kata-settings',
  imports: [FormsModule, KataChecks, Action, Confirm, CopyCommand, DangerOp, DangerZone, ErrorAlert, Field, Section],
  styles: `
    :host { display: contents; }
    p { margin: 0; }
    .rename { display: flex; flex-wrap: wrap; align-items: flex-end; gap: var(--space-2); }
  `,
  template: `
@if (kata(); as k) {
  @if (mayWrite()) {
    <kt-error-alert [error]="error()" />

    @if (k.draft) {
      <kt-section heading="Publish this draft" icon="branch">
        <p class="muted">Clone the repository, push your files to <code>main</code>, then publish the first version by pushing a tag.</p>
        <kt-copy-command [command]="clone()" />
        <p class="muted" data-testid="check-first">Check it first: <code>katalog kata check</code> sends the pushed <code>main</code> to the instance's automated kata check and lists what to fix.</p>
        <kt-copy-command command="git tag v1.0.0 && git push origin v1.0.0" />
      </kt-section>
    }

    <kt-kata-checks />

    <kt-section heading="General" icon="settings">
      @if (!k.draft) {
        @if (k.visibility === 'private') {
          <kt-danger-op heading="Visibility" text="Private: only you can find and read the kata. Making it readable lets signed-in users find and read it again.">
            <button ktAction type="button" [busy]="busy()" (click)="setVisibility(k, 'signed_in')">Make readable</button>
          </kt-danger-op>
        } @else {
          <kt-danger-op heading="Visibility" text="Signed-in users can find and read the kata. Private: others can no longer find or read it; learners keep their attempts and the version they started from.">
            <kt-confirm label="Make private" [confirmLabel]="'Make ' + k.name + ' private'" [busy]="busy()" (confirmed)="setVisibility(k, 'private')" />
          </kt-danger-op>
        }
      }
      <kt-danger-op heading="Rename" text="Old links and clones keep working through a redirect, until the name is used again.">
        <form class="rename" (submit)="$event.preventDefault(); nameOk() && rename(k)">
          <kt-field label="New name" [error]="nameTaken() ? 'This name is taken.' : newName() && !nameOk() ? 'Lowercase letters, digits and single hyphens.' : null">
            <input type="text" name="newName" autocomplete="off" spellcheck="false" [ngModel]="newName()" (ngModelChange)="newName.set($event)" />
          </kt-field>
          <button ktAction type="submit" [busy]="busy()" [disabled]="!nameOk() || newName() === k.name">Rename</button>
        </form>
      </kt-danger-op>
    </kt-section>

    @if (k.draft) {
      <kt-danger-zone [name]="k.name" entity="kata">
        <kt-danger-op heading="Delete draft" text="Deletes the draft and its repository for good.">
          <kt-confirm label="Delete draft" [confirmLabel]="'Delete ' + k.name" (confirmed)="remove(k)" />
        </kt-danger-op>
      </kt-danger-zone>
    }
  }
}
  `,
})
export class KataSettingsPage {
  private readonly page = inject(KataPage);
  protected readonly kata = this.page.kata;
  protected readonly mayWrite = this.page.mayWrite;
  protected readonly clone = this.page.clone;
  private readonly api = inject(ApiClient);
  private readonly router = inject(Router);
  protected readonly newName = signal('');
  protected readonly busy = signal(false);
  protected readonly error = signal<unknown>(null);
  protected readonly nameTaken = signal(false);
  protected readonly nameOk = computed(() => /^[a-z0-9]+(-[a-z0-9]+)*$/.test(this.newName()));

  constructor() {
    this.page.tab.set('settings');
    // A typed new name is unsaved input (follow-agent design.md Decision 6).
    inject(UnsavedInput).track(() => !!this.newName().trim() && this.newName() !== this.kata()?.name && !this.busy());
  }

  private url(k: Kata): string {
    return `/api/v1/katas/${encodeURIComponent(k.owner)}/${encodeURIComponent(k.name)}`;
  }

  /** Runs one operation: errors stay on the tab and change nothing. */
  private async run(f: () => Promise<void>): Promise<void> {
    this.busy.set(true);
    this.error.set(null);
    this.nameTaken.set(false);
    try {
      await f();
    } catch (e) {
      if (e instanceof ApiError && e.code === 'repository_exists') this.nameTaken.set(true);
      else this.error.set(e);
    } finally {
      this.busy.set(false);
    }
  }

  protected rename(k: Kata): Promise<void> {
    return this.run(async () => {
      const name = this.newName();
      const r = await this.api.patch<Kata>(this.url(k), { name });
      this.newName.set('');
      await this.router.navigate(['/katas', r.owner || k.owner, r.name || name, 'settings'], { replaceUrl: true });
    });
  }

  protected setVisibility(k: Kata, visibility: 'private' | 'signed_in'): Promise<void> {
    return this.run(async () => {
      this.kata.set({ ...k, ...(await this.api.patch<Partial<Kata>>(this.url(k), { visibility })), visibility });
    });
  }

  protected remove(k: Kata): Promise<void> {
    return this.run(async () => {
      await this.api.delete(this.url(k));
      await this.router.navigateByUrl('/katas/mine');
    });
  }
}
