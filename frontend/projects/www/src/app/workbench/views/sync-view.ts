import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { Action, Dialog, Field, Icon, Toasts } from '@katalog/shared';
import { MachineSession } from '../machine/machine-session';
import { repoSummary, suggestMessage } from '../machine/sync';
import type { RepoState } from '../machine/types';

const PLACE_LABEL: Record<RepoState['place'], string> = { katalog: 'on Katalog', browser: 'not on Katalog', conflict: 'conflict' };

/**
 * The Sync view (ux.html § 6): one card per repository in the machine, workspace first, with its place; Commit & push
 * commits every change with a message and pushes (it does not submit). ⟳ pulls from Katalog.
 */
@Component({
  selector: 'kt-sync-view',
  imports: [Action, Dialog, Field, FormsModule, Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <div class="head">
      <h2>Sync</h2>
      <button type="button" class="icon" aria-label="Pull from Katalog" title="Pull from Katalog" [disabled]="pulling()" (click)="pull()">
        <kt-icon [name]="pulling() ? 'loader' : 'refresh'" />
      </button>
    </div>
    @for (r of machine.repos(); track r.path) {
      <article class="repo" [class]="r.place" [attr.data-repo]="r.name">
        <header>
          <kt-icon [name]="r.kind === 'workspace' ? 'workspace' : 'attempt'" />
          <strong class="name">{{ r.name }}</strong>
          <span class="place">{{ label[r.place] }}</span>
        </header>
        <p class="muted">{{ summary(r) }}</p>
        @if (r.changed.length) {
          <ul class="changed">
            @for (c of r.changed.slice(0, 8); track c.path) { <li><code>{{ code(c.code) }}</code> {{ c.path }}</li> }
            @if (r.changed.length > 8) { <li class="muted">and {{ r.changed.length - 8 }} more</li> }
          </ul>
        }
        @if (r.place === 'conflict') {
          <p class="muted">{{ r.name }} changed on Katalog and here. Ask {{ machine.agentTitle() }} to merge, or open a shell.</p>
          <button ktAction kind="text" (click)="askMerge(r)">Ask {{ machine.agentTitle() }} to merge</button>
        } @else if (r.place === 'browser') {
          <button ktAction tone="primary" icon="upload" (click)="openCommit(r)">Commit &amp; push</button>
        }
      </article>
    } @empty {
      <p class="muted">No repository in the machine yet.</p>
    }
    <section class="local">
      <h3>Only in this browser</h3>
      <p class="muted">{{ machine.agentTitle() }} login, shell history, downloads. Never sent to Katalog.</p>
    </section>

    <kt-dialog [(open)]="committing" heading="Commit &amp; push">
      @if (target(); as r) {
        <p>Commits every change in <strong>{{ r.name }}</strong> and pushes it to Katalog. Submitting a kata stays with your agent.</p>
        <kt-field label="Message">
          <input [(ngModel)]="message" name="message" autocomplete="off" data-testid="commit-message" />
        </kt-field>
        @if (error(); as e) { <pre class="error">{{ e }}</pre> }
      }
      <div actions>
        <button ktAction kind="text" (click)="committing.set(false)">Cancel</button>
        <button ktAction tone="primary" icon="upload" [busy]="busy()" [disabled]="!message().trim()" (click)="commit()">Commit &amp; push</button>
      </div>
    </kt-dialog>
  `,
  styles: `
    :host { display: flex; flex-direction: column; gap: var(--space-2); padding: var(--space-2) var(--space-3); font-size: var(--font-size-s); }
    .head { display: flex; align-items: center; justify-content: space-between; }
    h2 { margin: 0; font-size: var(--font-size-xs); font-weight: 600; text-transform: uppercase; letter-spacing: 0.04em; color: var(--color-text-muted); }
    h3 { margin: 0; font-size: var(--font-size-s); }
    .icon { min-height: 0; width: 1.75rem; height: 1.75rem; padding: 0; background: transparent; border: 0; color: inherit; }
    .repo { display: flex; flex-direction: column; gap: var(--space-1); padding: var(--space-2) var(--space-3); border: 1px solid var(--color-border); border-left-width: 3px; border-radius: var(--radius-m); background: var(--color-surface); }
    .repo.katalog { border-left-color: var(--tone-ok); }
    .repo.browser { border-left-color: var(--color-ember); }
    .repo.conflict { border-left-color: var(--color-danger); }
    .repo header { display: flex; align-items: center; gap: var(--space-1); }
    .name { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; }
    .place { font-size: var(--font-size-xs); font-weight: 600; }
    .browser .place { color: var(--color-ember); }
    .conflict .place { color: var(--color-danger); }
    .katalog .place { color: var(--tone-ok); }
    p { margin: 0; }
    .changed { margin: 0; padding: 0; list-style: none; font-family: var(--font-mono, monospace); font-size: var(--font-size-xs); }
    .changed code { display: inline-block; min-width: 1.6rem; color: var(--color-ember); }
    .local { margin-top: var(--space-2); padding-top: var(--space-2); border-top: 1px solid var(--color-border); }
    .error { white-space: pre-wrap; font-size: var(--font-size-xs); color: var(--color-danger); }
  `,
})
export class SyncView {
  protected readonly machine = inject(MachineSession);
  private readonly toasts = inject(Toasts);
  protected readonly label = PLACE_LABEL;
  protected readonly summary = repoSummary;
  protected readonly pulling = signal(false);
  protected readonly committing = signal(false);
  protected readonly target = signal<RepoState | null>(null);
  protected readonly message = signal('');
  protected readonly busy = signal(false);
  protected readonly error = signal<string | null>(null);

  /** git's XY code in one or two letters: M, A, D, R, ?. */
  protected code(xy: string): string {
    return xy === '??' ? '?' : xy.replace(/\./g, '').slice(0, 2) || xy;
  }

  protected openCommit(r: RepoState): void {
    this.target.set(r);
    this.message.set(suggestMessage(r));
    this.error.set(null);
    this.committing.set(true);
  }

  protected async commit(): Promise<void> {
    const r = this.target();
    if (!r) return;
    this.busy.set(true);
    this.error.set(null);
    try {
      await this.machine.commitAndPush(r.path, this.message().trim());
      this.committing.set(false);
      this.toasts.success(`${r.name} is on Katalog.`);
    } catch (e) {
      this.error.set(e instanceof Error ? e.message : String(e));
    } finally {
      this.busy.set(false);
    }
  }

  protected async pull(): Promise<void> {
    this.pulling.set(true);
    try {
      await this.machine.pull();
    } finally {
      this.pulling.set(false);
    }
  }

  protected askMerge(r: RepoState): void {
    this.machine.typeIntoAgent(`${r.name} changed on Katalog and here. Please pull and merge the changes in ${r.path}.`);
    this.toasts.info(`Press Enter in the ${this.machine.agentTitle()} terminal to send it.`);
  }
}
