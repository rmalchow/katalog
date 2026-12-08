import { Component, computed, effect, inject, input, signal } from '@angular/core';
import { NgTemplateOutlet } from '@angular/common';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { toSignal } from '@angular/core/rxjs-interop';
import { Router, RouterLink } from '@angular/router';
import {
  Action,
  Agent,
  ApiClient,
  ApiError,
  Badge,
  Confirm,
  CopyCommand,
  DangerOp,
  DangerZone,
  ErrorAlert,
  Events,
  Field,
  InstanceInfo,
  Notice,
  Persona,
  Icon,
  Time,
  Section,
  Session,
  Toasts,
  UnsavedInput,
  Segmented,
  Workspace,
} from '@katalog/shared';
import { BrowserSetupPanel, browserTabFirst } from './browser-setup';
import { NotFoundPage } from '../../not-found/not-found';
import { QuestionnairesSection } from '../../questionnaire/questionnaires-section';
import { useProfileCrumbs } from '../profile-crumbs';

const ref = (p: { owner: string; name: string }) => `${p.owner}/${p.name}`;

@Component({
  selector: 'kt-workspace-page',
  imports: [NgTemplateOutlet, ReactiveFormsModule, RouterLink, Segmented, BrowserSetupPanel, CopyCommand, ErrorAlert, NotFoundPage, Section, Icon, Time, Badge, Field, Action, Notice, Confirm, DangerOp, DangerZone, QuestionnairesSection],
  template: `
    @if (deleted()) {
      <h2>{{ ws()?.name ?? 'Workspace' }}</h2>
      <kt-notice tone="info" icon="info">
        This workspace was deleted. <a [routerLink]="['/', handle(), 'workspaces']">Your workspaces</a>
      </kt-notice>
    } @else if (notFound()) {
      <kt-not-found-page />
    } @else {
      <!-- Summary card like the attempt page's kt-attempt-summary, with a neutral edge instead of a technology accent. -->
      <section class="summary" aria-labelledby="workspace-title" data-testid="workspace-summary">
        <div class="ident">
          <span class="tile" aria-hidden="true"><kt-icon name="workspace" /></span>
          <div class="names">
            <div class="title">
              <h2 id="workspace-title">{{ ws()?.name ?? 'Workspace' }}</h2>
              @if (ws()?.outdated) { <kt-badge tone="warn">Outdated</kt-badge> }
            </div>
            @if (ws(); as w) { <span class="slug kit-mono">{{ w.owner }}/{{ w.name }}</span> }
            @if (ws()?.objective; as o) { <p class="objective">{{ o }}</p> }
          </div>
        </div>
        @if (ws(); as w) {
          <dl class="facts">
            <div class="fact"><dt><kt-icon name="persona" />Persona</dt><dd>{{ w.persona.title }}</dd></div>
            <div class="fact"><dt><kt-icon name="agent" />Agent</dt><dd>{{ w.agent.title }}</dd></div>
            <div class="fact">
              <dt><kt-icon name="clock" />Generated</dt>
              <dd>@if (w.generatedAt) { <kt-time [value]="w.generatedAt" /> } @else { not yet }</dd>
            </div>
            <div class="fact"><dt><kt-icon name="commit" />Commit</dt><dd class="kit-mono">{{ w.generatedCommit ? w.generatedCommit.slice(0, 7) : '-' }}</dd></div>
          </dl>
        }
      </section>
        <kt-error-alert [error]="error()" />
        @if (ws(); as w) {
          @if (w.outdated) {
            <kt-notice tone="warn" icon="refresh">Newer templates are available. Regenerate to update this workspace.</kt-notice>
          }

          <kt-section heading="Set up" icon="terminal">
            <!-- workbench-machine: "In your browser" beside "On your computer" (ux.html § 1). -->
            <kt-segmented class="where" label="Where" [options]="whereOptions" [value]="where()" (valueChange)="where.set($event ?? 'computer')" />
            @if (where() === 'browser') {
              <kt-browser-setup-panel [workspace]="w" [autoSetup]="autoSetup" [then]="then" />
            } @else {
            @if (instance.instance()?.installScript; as script) {
              <p>Run this in a terminal on the computer you code on (Linux, macOS, or WSL on Windows):</p>
              <kt-copy-command [command]="'curl -fsSL ' + script + ' | sh -s -- ' + w.owner + '/' + w.name" />
              <p>It ends in your coding agent, opened in the workspace: say "start a kata". Later, <code>katalog learn</code> takes you back there.</p>
              <details>
                <summary>What this does</summary>
                <ol class="steps">
                  <li>Installs the katalog CLI: downloads it for your system from this site, checks its checksum and puts it into ~/.local/bin (no sudo).</li>
                  <li>Logs the CLI in: your browser opens a page where you confirm a code shown in the terminal.</li>
                  <li>Asks a few questions: where to keep your work (~/Katalog by default), which coding agent and editor you use, and whether to allow the agent the routine commands.</li>
                  <li>Sets this workspace up in your Katalog folder.</li>
                  <li>Starts your coding agent in it.</li>
                </ol>
                <p>Running it again skips what is already done.</p>
                <p>To read the script first:</p>
                <kt-copy-command [command]="'curl -fsSL ' + script + ' -o katalog-install.sh'" />
                <kt-copy-command [command]="'sh katalog-install.sh ' + w.owner + '/' + w.name" />
              </details>
              <details>
                <summary>Set it up step by step instead</summary>
                <ng-container *ngTemplateOutlet="stepList; context: { w: w }" />
              </details>
              @if (uninstall(); as u) {
                <div class="uninstall">
                  <span class="muted">Uninstall the CLI, its login and git settings (your folders stay):</span>
                  <kt-copy-command [command]="u" />
                </div>
              }
            } @else {
              <ng-container *ngTemplateOutlet="stepList; context: { w: w }" />
            }
            <ng-template #stepList let-w="w">
              <ol class="steps">
                @if (instance.instance()?.cliInstall; as install) {
                  <li>Install the CLI <kt-copy-command [command]="install" /></li>
                }
                <li>Log in, set the workspace up and start your coding agent in it <kt-copy-command [command]="'katalog setup --instance ' + origin + ' ' + w.owner + '/' + w.name" /></li>
                <li>Say: "start a kata".</li>
              </ol>
            </ng-template>
            }
          </kt-section>

          <!-- profile-crumbs design.md Decision 5: the questionnaires linked to this workspace; absent while none. -->
          <kt-questionnaires-section [params]="{ workspace: w.id }" />

          <kt-section heading="Objective" icon="edit">
            <form [formGroup]="objectiveForm" (ngSubmit)="saveObjective()" class="kit-form" novalidate>
              <kt-field label="What do you want to achieve?" hint="Optional, one line. Your AI tutor reads it after you regenerate the workspace.">
                <input formControlName="objective" autocomplete="off" maxlength="280" />
              </kt-field>
              <div class="kit-form-actions">
                <button ktAction type="submit" [busy]="savingObjective()" [disabled]="!objectiveChanged()">Save</button>
              </div>
            </form>
          </kt-section>

          <kt-section heading="Regenerate" icon="refresh">
            <form [formGroup]="form" (ngSubmit)="regenerate()" class="kit-form" novalidate>
              <div class="kit-grid">
                <kt-field label="Persona">
                  <select formControlName="persona">
                    @for (p of personas(); track ref(p)) { <option [value]="ref(p)">{{ p.title }}</option> }
                  </select>
                </kt-field>
                <kt-field label="Agent">
                  <select formControlName="agent">
                    @for (a of agents(); track ref(a)) { <option [value]="ref(a)">{{ a.title }}</option> }
                  </select>
                </kt-field>
              </div>
              <p class="muted">Your own files in the workspace are kept; generated files are replaced (git pull to get them).</p>
              @if (upToDate()) { <kt-notice tone="ok" icon="ok">Already up to date.</kt-notice> }
              <div class="kit-form-actions">
                <button ktAction tone="primary" type="submit" icon="refresh" [busy]="busy()">Regenerate</button>
              </div>
            </form>
          </kt-section>

          <kt-danger-zone [name]="w.name" entity="workspace">
            <kt-danger-op heading="Delete workspace"
                          text="Deletes the workspace and its repository for good. Your attempts and katas are kept; clones on your computers are not touched.">
              <kt-confirm label="Delete workspace" [confirmLabel]="'Delete ' + w.name" [busy]="deleting()" (confirmed)="remove(w)" />
            </kt-danger-op>
          </kt-danger-zone>
        }
    }
  `,
  styles: `
    :host { display: flex; flex-direction: column; gap: var(--space-4); }
    .summary {
      container: workspace-summary / inline-size;
      display: flex;
      flex-wrap: wrap;
      align-items: center;
      gap: var(--space-3) var(--space-5);
      padding: var(--space-3) var(--space-4);
      background: var(--color-surface);
      border: 1px solid var(--color-border);
      border-left: 3px solid var(--color-border-strong);
      border-radius: var(--radius-m);
    }
    .ident { flex: 1 1 18rem; display: flex; align-items: flex-start; gap: var(--space-3); min-width: 0; }
    .tile {
      flex: none; display: grid; place-items: center; width: 2.5rem; height: 2.5rem;
      color: var(--color-text-muted); background: var(--color-surface-sunken);
      border: 1px solid var(--color-border); border-radius: var(--radius-m);
    }
    .names { display: flex; flex-direction: column; gap: 0.125rem; min-width: 0; }
    .title { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-1) var(--space-3); }
    h2 { margin: 0; font-size: var(--font-size-m); font-weight: 600; line-height: 1.35; overflow-wrap: anywhere; }
    .slug { font-size: var(--font-size-xs); color: var(--color-text-muted); }
    .objective { margin: var(--space-1) 0 0; font-size: var(--font-size-s); color: var(--color-text-muted); overflow-wrap: anywhere; }
    .facts {
      flex: 0 1 auto; display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-1) var(--space-4);
      margin: 0 0 0 auto; font-size: var(--font-size-xs); color: var(--color-text-muted);
    }
    .fact { display: inline-flex; align-items: center; gap: var(--space-1); white-space: nowrap; }
    dt { display: inline-flex; align-items: center; gap: var(--space-1); }
    dd { margin: 0; font-weight: 600; color: var(--color-text); }
    @container workspace-summary (max-width: 36rem) { .facts { margin: 0; } }
    .where { margin-bottom: var(--space-3); }
    .steps { margin: 0; padding-left: var(--space-5); display: flex; flex-direction: column; gap: var(--space-3); }
    .uninstall { display: flex; flex-direction: column; gap: var(--space-2); margin-top: var(--space-3); font-size: var(--font-size-s); }`,
})
export class WorkspacePage {
  private readonly api = inject(ApiClient);
  private readonly toasts = inject(Toasts);
  private readonly router = inject(Router);
  private readonly session = inject(Session);
  protected readonly handle = computed(() => this.session.me()?.handle ?? '');
  protected readonly instance = inject(InstanceInfo);
  protected readonly ref = ref;
  protected readonly origin = location.origin;
  /** The uninstall command, shown with the one-line setup: the api serves /uninstall.sh next to /install.sh. */
  protected readonly uninstall = computed(() => {
    const i = this.instance.instance();
    return i?.installScript ? `curl -fsSL ${i.urls.public}/uninstall.sh | sh` : null;
  });

  readonly id = input.required<string>();

  readonly ws = signal<Workspace | null>(null);
  /** The set-up tab: the browser first on a capable device, for an agent with a browser build (ux.html § 1). */
  readonly where = signal<'browser' | 'computer'>('computer');
  protected readonly whereOptions: { value: 'browser' | 'computer'; label: string }[] = [
    { value: 'browser', label: 'In your browser' },
    { value: 'computer', label: 'On your computer' },
  ];
  private whereChosen = false;
  /** ?setup=1&start=…|attempt=… (workbench-katas-and-questions Decision 2): straight into the browser setup. */
  protected readonly autoSetup = new URLSearchParams(location.search).get('setup') === '1';
  protected readonly then: Record<string, string> = (() => {
    const p = new URLSearchParams(location.search);
    const out: Record<string, string> = {};
    for (const k of ['start', 'attempt']) {
      const v = p.get(k);
      if (v) out[k] = v;
    }
    return out;
  })();
  readonly personas = signal<Persona[]>([]);
  readonly agents = signal<Agent[]>([]);
  readonly error = signal<unknown>(null);
  readonly notFound = signal(false);
  /** Set by workspace.deleted for this workspace (design.md Decision 6). */
  readonly deleted = signal(false);
  readonly deleting = signal(false);
  readonly savingObjective = signal(false);
  readonly upToDate = signal(false);
  readonly busy = signal(false);

  readonly form = new FormGroup({
    persona: new FormControl('', { nonNullable: true }),
    agent: new FormControl('', { nonNullable: true }),
  });

  readonly objectiveForm = new FormGroup({
    objective: new FormControl('', { nonNullable: true, validators: Validators.maxLength(280) }),
  });
  private readonly objectiveValue = toSignal(this.objectiveForm.controls.objective.valueChanges, { initialValue: '' });
  protected readonly objectiveChanged = computed(() => {
    const w = this.ws();
    return !!w && this.objectiveValue().trim() !== w.objective;
  });

  constructor() {
    // page-breadcrumbs: `@bob / Workspaces / go-practice` in the profile band.
    useProfileCrumbs(() => [{ label: 'Workspaces', link: ['/', this.handle(), 'workspaces'] }, { label: this.ws()?.name ?? 'Workspace' }]);
    effect(() => void this.load(this.id()));
    inject(Events).on(['workspace.updated'], (e) => e.workspace === this.id(), () => this.refresh());
    // on() also runs the callback after every stream reconnect (hello), so confirm with the api instead of
    // trusting the call: only a 404 means the workspace is gone.
    inject(Events).on(['workspace.deleted'], (e) => e.workspace === this.id(), () => this.confirmDeleted());
    // A typed objective is unsaved input (follow-agent design.md Decision 6).
    inject(UnsavedInput).track(() => this.objectiveChanged() && !this.savingObjective() && !this.deleting());
    this.api.get<{ personas: Persona[] }>('/api/v1/personas').then((r) => this.personas.set(r.personas), () => {});
    this.api.get<{ agents: Agent[] }>('/api/v1/agents').then((r) => this.agents.set(r.agents), () => {});
  }

  private setWs(w: Workspace) {
    this.ws.set(w);
    if (!this.whereChosen) {
      this.whereChosen = true;
      const asked = new URLSearchParams(location.search).get('where');
      this.where.set(asked === 'computer' || asked === 'browser' ? asked : browserTabFirst(w) ? 'browser' : 'computer');
    }
    this.form.setValue({ persona: ref(w.persona), agent: ref(w.agent) });
    this.objectiveForm.setValue({ objective: w.objective });
  }

  private async confirmDeleted() {
    try {
      await this.api.get<Workspace>(`/api/v1/workspaces/${this.id()}`);
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) this.deleted.set(true);
    }
  }

  private async load(id: string) {
    try {
      this.setWs(await this.api.get<Workspace>(`/api/v1/workspaces/${id}`));
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) this.notFound.set(true);
      else this.error.set(e);
    }
  }

  /**
   * Live refetch: swaps the workspace only; regenerate choices, outcome message and errors stay. The
   * objective input follows the new value unless the user is typing a change.
   */
  private async refresh() {
    try {
      const typing = this.objectiveChanged();
      const w = await this.api.get<Workspace>(`/api/v1/workspaces/${this.id()}`);
      this.ws.set(w);
      if (!typing) this.objectiveForm.setValue({ objective: w.objective });
    } catch {
      // keep what is shown
    }
  }

  async regenerate() {
    const w = this.ws();
    if (!w) return;
    this.error.set(null);
    this.upToDate.set(false);
    this.busy.set(true);
    const { persona, agent } = this.form.getRawValue();
    const body: Record<string, string> = {};
    if (persona !== ref(w.persona)) body['persona'] = persona;
    if (agent !== ref(w.agent)) body['agent'] = agent;
    try {
      const r = await this.api.post<Workspace>(`/api/v1/workspaces/${w.id}/regenerate`, body);
      this.setWs(r);
      if (r.changed) this.toasts.success('Regenerated: a new commit is on main. Run git pull in your clone.');
      else this.upToDate.set(true);
    } catch (e) {
      this.error.set(e);
    } finally {
      this.busy.set(false);
    }
  }

  async saveObjective() {
    const w = this.ws();
    if (!w || this.objectiveForm.invalid) return;
    this.error.set(null);
    this.savingObjective.set(true);
    try {
      const objective = this.objectiveForm.controls.objective.value.trim();
      const r = await this.api.patch<Workspace>(`/api/v1/workspaces/${w.id}`, { objective });
      this.ws.set(r);
      this.objectiveForm.setValue({ objective: r.objective });
      this.toasts.success(r.outdated ? 'Objective saved. Regenerate to bring it into the workspace.' : 'Objective saved.');
    } catch (e) {
      this.error.set(e);
    } finally {
      this.savingObjective.set(false);
    }
  }

  async remove(w: Workspace) {
    this.error.set(null);
    this.deleting.set(true);
    try {
      await this.api.delete(`/api/v1/workspaces/${w.id}`);
      this.toasts.success(`Deleted ${w.name}.`);
      await this.router.navigate(['/', this.handle(), 'workspaces'], { replaceUrl: true });
    } catch (e) {
      this.error.set(e);
    } finally {
      this.deleting.set(false);
    }
  }
}
