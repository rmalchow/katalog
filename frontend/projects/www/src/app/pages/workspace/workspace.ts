import { Component, effect, inject, input, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule } from '@angular/forms';
import { Agent, ApiClient, ApiError, InstanceInfo, Persona, Workspace } from '@katalog/shared';
import { CopyCommand } from '../../ui/copy-command';
import { ErrorAlert } from '../../ui/error-alert';
import { RelativeTime } from '../../ui/relative-time';
import { NotFoundPage } from '../not-found/not-found';

const ref = (p: { owner: string; name: string }) => `${p.owner}/${p.name}`;

@Component({
  selector: 'kt-workspace-page',
  imports: [ReactiveFormsModule, CopyCommand, ErrorAlert, RelativeTime, NotFoundPage],
  template: `
    @if (notFound()) {
      <kt-not-found />
    } @else {
      <h1>{{ ws()?.name ?? 'Workspace' }}</h1>
      <kt-error-alert [error]="error()" />
      @if (ws(); as w) {
        <p>
          Persona: {{ w.persona.title }} · Agent: {{ w.agent.title }}
          @if (w.generatedAt) { · generated <kt-relative-time [value]="w.generatedAt" /> }
          @if (w.generatedCommit) { · <code>{{ w.generatedCommit.slice(0, 7) }}</code> }
          @else { · <span class="badge muted">not generated yet</span> }
        </p>
        @if (w.outdated) {
          <p class="alert" role="status">Newer templates are available. Regenerate to update this workspace.</p>
        }
        @if (message()) { <p class="alert ok" role="status">{{ message() }}</p> }

        <h2>Next steps</h2>
        <ol class="stack">
          <li>Install the CLI <kt-copy-command [command]="instance.instance()?.cliInstall ?? ''" /></li>
          <li>Log in <kt-copy-command [command]="'katalog login --instance ' + origin" /></li>
          <li>Let git use the CLI <kt-copy-command command="katalog setup-git" /></li>
          <li>Clone the workspace <kt-copy-command [command]="'git clone ' + w.cloneUrl" /></li>
          <li>Open the folder in {{ w.agent.title }} and say: "start a kata about Go channels".</li>
        </ol>

        <h2>Change persona or agent</h2>
        <form [formGroup]="form" (ngSubmit)="regenerate()" class="cluster">
          <label>Persona
            <select formControlName="persona">
              @for (p of personas(); track ref(p)) { <option [value]="ref(p)">{{ p.title }}</option> }
            </select>
          </label>
          <label>Agent
            <select formControlName="agent">
              @for (a of agents(); track ref(a)) { <option [value]="ref(a)">{{ a.title }}</option> }
            </select>
          </label>
          <button type="submit" [disabled]="busy()">Regenerate</button>
        </form>
        <p class="muted">Your own files in the workspace are kept; generated files are replaced (git pull to get them).</p>
      }
    }
  `,
})
export class WorkspacePage {
  private readonly api = inject(ApiClient);
  protected readonly instance = inject(InstanceInfo);
  protected readonly ref = ref;
  protected readonly origin = location.origin;

  readonly id = input.required<string>();

  readonly ws = signal<Workspace | null>(null);
  readonly personas = signal<Persona[]>([]);
  readonly agents = signal<Agent[]>([]);
  readonly error = signal<unknown>(null);
  readonly notFound = signal(false);
  readonly message = signal('');
  readonly busy = signal(false);

  readonly form = new FormGroup({
    persona: new FormControl('', { nonNullable: true }),
    agent: new FormControl('', { nonNullable: true }),
  });

  constructor() {
    effect(() => void this.load(this.id()));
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

  async regenerate() {
    const w = this.ws();
    if (!w) return;
    this.error.set(null);
    this.message.set('');
    this.busy.set(true);
    const { persona, agent } = this.form.getRawValue();
    const body: Record<string, string> = {};
    if (persona !== ref(w.persona)) body['persona'] = persona;
    if (agent !== ref(w.agent)) body['agent'] = agent;
    try {
      const r = await this.api.post<Workspace>(`/api/v1/workspaces/${w.id}/regenerate`, body);
      this.setWs(r);
      this.message.set(
        r.changed
          ? 'Regenerated: a new commit is on main. Run git pull in your clone.'
          : 'Already up to date.',
      );
    } catch (e) {
      this.error.set(e);
    } finally {
      this.busy.set(false);
    }
  }
}
