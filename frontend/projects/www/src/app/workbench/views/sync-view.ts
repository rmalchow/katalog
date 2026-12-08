import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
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
          @if (r.changed.length) {
            <button ktAction tone="primary" icon="upload" (click)="openCommit(r)">Commit &amp; push</button>
          } @else {
            <!-- Only commits to push: nothing to commit, so no message to ask for (UAT round 2, finding 6). -->
            <button ktAction tone="primary" icon="upload" data-testid="push-only" [busy]="pushing() === r.path" (click)="push(r)">Push</button>
          }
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
        <p>Commits the files ticked below in <strong>{{ r.name }}</strong> and pushes to Katalog. Submitting a kata stays with your agent.</p>
        <fieldset class="files" data-testid="commit-files">
          <legend>Files to commit</legend>
          @for (c of r.changed; track c.path) {
            <label>
              <input type="checkbox" [checked]="picked().has(c.path)" (change)="toggle(c.path)" [attr.data-path]="c.path" />
              <code>{{ code(c.code) }}</code> <span class="path">{{ c.path }}</span>
              @if (c.code === '??') { <span class="new">new</span> }
            </label>
          }
        </fieldset>
        @if (r.ahead && !picked().size) { <p class="muted">Nothing ticked: only the {{ r.ahead }} commit{{ r.ahead === 1 ? '' : 's' }} already made {{ r.ahead === 1 ? 'is' : 'are' }} pushed.</p> }
        <kt-field label="Message">
          <input [(ngModel)]="message" name="message" autocomplete="off" data-testid="commit-message" />
        </kt-field>
        @if (error(); as e) { <pre class="error">{{ e }}</pre> }
      }
      <div actions>
        <button ktAction kind="text" (click)="committing.set(false)">Cancel</button>
        <button ktAction tone="primary" icon="upload" [busy]="busy()" [disabled]="!canCommit()" (click)="commit()">Commit &amp; push</button>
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
    .files { display: flex; flex-direction: column; gap: 2px; max-height: 14rem; overflow: auto; margin: 0 0 var(--space-3); padding: var(--space-2); border: 1px solid var(--color-border); border-radius: var(--radius-m); }
    .files legend { padding: 0 var(--space-1); font-size: var(--font-size-xs); font-weight: 600; }
    .files label { display: flex; align-items: center; gap: var(--space-1); font-size: var(--font-size-xs); font-family: var(--font-mono, monospace); }
    .files code { min-width: 1.4rem; color: var(--color-ember); }
    .files .path { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
    .files .new { font-family: var(--font-sans, inherit); color: var(--color-text-muted); }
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
  /** The files ticked in the commit dialog (all of them when it opens). */
  protected readonly picked = signal<ReadonlySet<string>>(new Set());
  /** The repository being pushed with Push (only commits, no changes). */
  protected readonly pushing = signal<string | null>(null);
  protected readonly canCommit = computed(() => {
    const r = this.target();
    if (!r) return false;
    return this.picked().size ? !!this.message().trim() : r.ahead > 0;
  });

  /** git's XY code in one or two letters: M, A, D, R, ?. */
  protected code(xy: string): string {
    return xy === '??' ? '?' : xy.replace(/\./g, '').slice(0, 2) || xy;
  }

  protected openCommit(r: RepoState): void {
    this.target.set(r);
    this.message.set(suggestMessage(r));
    this.picked.set(new Set(r.changed.map((c) => c.path)));
    this.error.set(null);
    this.committing.set(true);
  }

  protected toggle(path: string): void {
    this.picked.update((s) => {
      const n = new Set(s);
      if (!n.delete(path)) n.add(path);
      return n;
    });
  }

  protected async push(r: RepoState): Promise<void> {
    this.pushing.set(r.path);
    try {
      await this.machine.commitAndPush(r.path, '', []);
      this.toasts.success(`${r.name} is on Katalog.`);
    } catch (e) {
      this.toasts.error(e instanceof Error ? e.message : String(e));
    } finally {
      this.pushing.set(null);
    }
  }

  protected async commit(): Promise<void> {
    const r = this.target();
    if (!r) return;
    this.busy.set(true);
    this.error.set(null);
    try {
      const picked = this.picked();
      // Everything ticked: `git add -A`, which also takes what changed since the dialog opened.
      const paths = picked.size === r.changed.length ? undefined : [...picked];
      await this.machine.commitAndPush(r.path, this.message().trim(), paths);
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
