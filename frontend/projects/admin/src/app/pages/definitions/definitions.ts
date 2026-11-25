import { Component, computed, effect, inject, input, signal } from '@angular/core';
import { FormControl, ReactiveFormsModule, Validators } from '@angular/forms';
import { ApiClient, CopyCommand, ErrorAlert, type Agent, type Persona, type Repository } from '@katalog/shared';

interface Row {
  name: string;
  title: string | null;
  summary: string | null;
  cloneUrl: string;
}

/** Serves /personas and /agents; `kind` comes from the route's data. */
@Component({
  selector: 'kt-definitions-page',
  imports: [ReactiveFormsModule, CopyCommand, ErrorAlert],
  template: `
    <h1>{{ plural() }}</h1>
    <p class="muted">{{ kind() === 'agent' ? 'Agent definitions: how a workspace configures the learner\\'s AI tool' : 'Teacher personalities offered for workspaces' }}.</p>
    @if (kind() === 'agent') {
      <p role="note">Agent definitions write configuration the learner's AI tool executes. Review every change.</p>
    }
    <kt-error-alert [error]="loadError()" />
    @for (r of rows(); track r.name) {
      <div class="card stack">
        <h2>
          {{ r.title ?? r.name }} <code>katalog/{{ r.name }}</code>
          @if (r.title === null) {
            <span class="muted">not indexed yet: push a valid {{ file() }} to main</span>
          }
        </h2>
        @if (r.summary) {
          <p>{{ r.summary }}</p>
        }
        <kt-copy-command [command]="'git clone ' + r.cloneUrl" />
      </div>
    } @empty {
      @if (loaded()) {
        <p class="muted">No {{ plural().toLowerCase() }} yet.</p>
      }
    }

    <h2>New {{ kind() }} repository</h2>
    <form (submit)="create($event)" class="stack">
      <label>Name <input [formControl]="name" maxlength="100" /></label>
      <kt-error-alert [error]="createError()" />
      <p><button [disabled]="name.invalid || busy()">Create</button></p>
    </form>
    <p class="muted">Then: clone it, add {{ file() }} and {{ kind() === 'agent' ? 'templates/' : 'PERSONA.md' }}, push main.</p>
  `,
})
export class DefinitionsPage {
  private readonly api = inject(ApiClient);
  readonly kind = input.required<'persona' | 'agent'>();
  protected readonly plural = computed(() => (this.kind() === 'agent' ? 'Agents' : 'Personas'));
  protected readonly file = computed(() => `${this.kind()}.yaml`);
  protected readonly rows = signal<Row[]>([]);
  protected readonly loaded = signal(false);
  protected readonly loadError = signal<unknown>(null);
  protected readonly createError = signal<unknown>(null);
  protected readonly busy = signal(false);
  protected readonly name = new FormControl('', { nonNullable: true, validators: [Validators.required] });

  constructor() {
    effect(() => void this.load(this.kind()));
  }

  private async load(kind: 'persona' | 'agent'): Promise<void> {
    this.loaded.set(false);
    this.loadError.set(null);
    try {
      const [indexed, repos] = await Promise.all([
        kind === 'agent'
          ? this.api.get<{ agents: Agent[] }>('/api/v1/agents').then((r) => r.agents)
          : this.api.get<{ personas: Persona[] }>('/api/v1/personas').then((r) => r.personas),
        this.api.get<{ repositories: Repository[] }>('/api/v1/admin/repositories', { kind, owner: 'katalog', limit: 100 }),
      ]);
      if (kind !== this.kind()) return;
      // Join by name: a repository without an indexed definition is "not indexed yet".
      const byName = new Map(indexed.filter((d) => d.owner === 'katalog').map((d) => [d.name, d]));
      this.rows.set(
        repos.repositories.map((r) => ({
          name: r.name,
          title: byName.get(r.name)?.title ?? null,
          summary: byName.get(r.name)?.summary ?? null,
          cloneUrl: r.cloneUrl,
        })),
      );
      this.loaded.set(true);
    } catch (e) {
      this.loadError.set(e);
    }
  }

  protected async create(ev: Event): Promise<void> {
    ev.preventDefault();
    if (this.name.invalid || this.busy()) return;
    this.busy.set(true);
    this.createError.set(null);
    try {
      const r = await this.api.post<Repository>('/api/v1/admin/repositories', {
        owner: 'katalog',
        name: this.name.value.trim(),
        kind: this.kind(),
        visibility: 'signed_in',
      });
      // ponytail: indexed-list join only on load; a fresh repository is by definition not indexed yet.
      this.rows.update((rows) => [...rows, { name: r.name, title: null, summary: null, cloneUrl: r.cloneUrl }]);
      this.name.reset('');
    } catch (e) {
      this.createError.set(e);
    } finally {
      this.busy.set(false);
    }
  }
}
