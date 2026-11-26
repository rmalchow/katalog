import { Component, computed, effect, inject, input, signal } from '@angular/core';
import { NgTemplateOutlet } from '@angular/common';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { Action, Agent, ApiClient, ApiError, Badge, CopyCommand, ErrorAlert, Events, Field, InstanceInfo, Notice, Page, Persona, Props, Section, Toasts, formatDate, Workspace } from '@katalog/shared';
import { NotFoundPage } from '../not-found/not-found';

const ref = (p: { owner: string; name: string }) => `${p.owner}/${p.name}`;

@Component({
  selector: 'kt-workspace-page',
  imports: [NgTemplateOutlet, ReactiveFormsModule, CopyCommand, ErrorAlert, NotFoundPage, Page, Section, Props, Badge, Field, Action, Notice],
  template: `
    @if (notFound()) {
      <kt-not-found-page />
    } @else {
      <kt-page [heading]="ws()?.name ?? 'Workspace'" [crumbs]="[{ label: 'Workspaces', link: '/workspaces' }, { label: ws()?.name ?? 'Workspace' }]">
        @if (ws()?.outdated) { <kt-badge badges tone="warn">Outdated</kt-badge> }
        <kt-error-alert [error]="error()" />
        @if (ws(); as w) {
          @if (w.outdated) {
            <kt-notice tone="warn" icon="refresh">Newer templates are available. Regenerate to update this workspace.</kt-notice>
          }
          <kt-props [items]="props()" />

          <kt-section heading="Set up on your computer" icon="terminal">
            @if (instance.instance()?.installScript; as script) {
              <p>Run this in a terminal on the computer you code on (Linux, macOS, or WSL on Windows):</p>
              <kt-copy-command [command]="'curl -fsSL ' + script + ' | sh -s -- ' + w.owner + '/' + w.name" />
              <p>Then open the folder {{ w.name }} in {{ w.agent.title }} and say: "start a kata".</p>
              <details>
                <summary>What this does</summary>
                <ol class="steps">
                  <li>Downloads the katalog CLI for your system from this site and checks its checksum.</li>
                  <li>Installs it into ~/.local/bin (no sudo) and offers to add that folder to your PATH.</li>
                  <li>Logs the CLI in: your browser opens a page where you confirm a code shown in the terminal.</li>
                  <li>Lets git use the CLI for this site, so git clone and git push just work.</li>
                  <li>Clones this workspace into ./{{ w.name }}.</li>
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
            } @else {
              <ng-container *ngTemplateOutlet="stepList; context: { w: w }" />
            }
            <ng-template #stepList let-w="w">
              <ol class="steps">
                @if (instance.instance()?.cliInstall; as install) {
                  <li>Install the CLI <kt-copy-command [command]="install" /></li>
                }
                <li>Log in <kt-copy-command [command]="'katalog login --instance ' + origin" /></li>
                <li>Let git use the CLI <kt-copy-command command="katalog setup-git" /></li>
                <li>Clone the workspace <kt-copy-command [command]="'git clone ' + w.cloneUrl" /></li>
                <li>Open the folder in {{ w.agent.title }} and say: "start a kata".</li>
              </ol>
            </ng-template>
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
        }
      </kt-page>
    }
  `,
  styles: `.steps { margin: 0; padding-left: var(--space-5); display: flex; flex-direction: column; gap: var(--space-3); }`,
})
export class WorkspacePage {
  private readonly api = inject(ApiClient);
  private readonly toasts = inject(Toasts);
  protected readonly instance = inject(InstanceInfo);
  protected readonly ref = ref;
  protected readonly origin = location.origin;

  readonly id = input.required<string>();

  readonly ws = signal<Workspace | null>(null);
  readonly personas = signal<Persona[]>([]);
  readonly agents = signal<Agent[]>([]);
  readonly error = signal<unknown>(null);
  readonly notFound = signal(false);
  readonly upToDate = signal(false);
  protected readonly props = computed(() => {
    const w = this.ws();
    if (!w) return [];
    return [
      { label: 'Persona', value: w.persona.title },
      { label: 'Agent', value: w.agent.title },
      { label: 'Generated', value: w.generatedAt ? formatDate(new Date(w.generatedAt), true) : 'not generated yet' },
      { label: 'Commit', value: w.generatedCommit ? w.generatedCommit.slice(0, 7) : '-', mono: true },
    ];
  });
  readonly busy = signal(false);

  readonly form = new FormGroup({
    persona: new FormControl('', { nonNullable: true }),
    agent: new FormControl('', { nonNullable: true }),
  });

  constructor() {
    effect(() => void this.load(this.id()));
    inject(Events).on(['workspace.updated'], (e) => e.workspace === this.id(), () => this.refresh());
    this.api.get<{ personas: Persona[] }>('/api/v1/personas').then((r) => this.personas.set(r.personas), () => {});
    this.api.get<{ agents: Agent[] }>('/api/v1/agents').then((r) => this.agents.set(r.agents), () => {});
  }

  private setWs(w: Workspace) {
    this.ws.set(w);
    this.form.setValue({ persona: ref(w.persona), agent: ref(w.agent) });
  }

  private async load(id: string) {
    try {
      this.setWs(await this.api.get<Workspace>(`/api/v1/workspaces/${id}`));
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) this.notFound.set(true);
      else this.error.set(e);
    }
  }

  /** Live refetch: swaps the workspace only; regenerate choices, outcome message and errors stay. */
  private async refresh() {
    try {
      this.ws.set(await this.api.get<Workspace>(`/api/v1/workspaces/${this.id()}`));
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
}
