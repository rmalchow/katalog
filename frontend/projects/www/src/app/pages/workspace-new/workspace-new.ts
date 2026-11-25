import { Component, inject, input, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { Agent, ApiClient, ApiError, Persona, Workspace } from '@katalog/shared';
import { ErrorAlert } from '../../ui/error-alert';

const ref = (p: Persona) => `${p.owner}/${p.name}`;

@Component({
  selector: 'kt-workspace-new-page',
  imports: [ReactiveFormsModule, RouterLink, ErrorAlert],
  template: `
    <h1>New workspace</h1>
    <kt-error-alert [error]="loadError()" />
    <form [formGroup]="form" (ngSubmit)="submit()" class="stack" novalidate>
      <div>
        <label for="ws-name">Name</label>
        <input id="ws-name" formControlName="name" autocomplete="off"
          [attr.aria-invalid]="nameError() ? 'true' : null" aria-describedby="ws-name-err" />
        <div id="ws-name-err" class="field-error">{{ nameError() }}</div>
      </div>
      <fieldset>
        <legend>Persona</legend>
        @for (p of personas(); track ref(p)) {
          <label><input type="radio" formControlName="persona" [value]="ref(p)" /> {{ p.title }}
            <span class="muted">{{ p.summary }}</span></label>
        }
      </fieldset>
      <fieldset>
        <legend>Agent</legend>
        @for (a of agents(); track ref(a)) {
          <label><input type="radio" formControlName="agent" [value]="ref(a)" /> {{ a.title }}</label>
        }
      </fieldset>
      @if (gitUnavailable()) {
        <p class="alert" role="alert">
          The workspace was created but its files could not be generated yet. Press Regenerate in a moment
          on its page in <a routerLink="/workspaces">your workspaces</a>.
        </p>
      }
      <kt-error-alert [error]="submitError()" />
      <div><button type="submit" [disabled]="busy()">Create workspace</button></div>
    </form>
  `,
})
export class WorkspaceNewPage {
  private readonly api = inject(ApiClient);
  private readonly router = inject(Router);
  protected readonly ref = ref;

  readonly persona = input<string>();
  readonly agent = input<string>();

  readonly personas = signal<Persona[]>([]);
  readonly agents = signal<Agent[]>([]);
  readonly loadError = signal<unknown>(null);
  readonly submitError = signal<unknown>(null);
  readonly nameError = signal('');
  readonly gitUnavailable = signal(false);
  readonly busy = signal(false);

  readonly form = new FormGroup({
    name: new FormControl('my-workspace', {
      nonNullable: true,
      validators: [Validators.required, Validators.maxLength(100), Validators.pattern(/^[a-z0-9]+(-[a-z0-9]+)*$/)],
    }),
    persona: new FormControl('', { nonNullable: true, validators: Validators.required }),
    agent: new FormControl('', { nonNullable: true, validators: Validators.required }),
  });

  constructor() {
    Promise.all([
      this.api.get<{ personas: Persona[] }>('/api/v1/personas'),
      this.api.get<{ agents: Agent[] }>('/api/v1/agents'),
    ]).then(
      ([p, a]) => {
        this.personas.set(p.personas);
        this.agents.set(a.agents);
        const pick = (list: Persona[], want?: string) =>
          (list.find((x) => ref(x) === want) ?? list[0]) && ref(list.find((x) => ref(x) === want) ?? list[0]);
        this.form.patchValue({
          persona: pick(p.personas, this.persona()) ?? '',
          agent: pick(a.agents, this.agent()) ?? '',
        });
      },
      (e) => this.loadError.set(e),
    );
  }

  async submit() {
    this.nameError.set('');
    this.submitError.set(null);
    this.gitUnavailable.set(false);
    const { name, persona, agent } = this.form.getRawValue();
    if (this.form.controls.name.invalid) {
      this.nameError.set('Use lowercase letters, digits and single hyphens, 1 to 100 characters.');
      return;
    }
    if (!persona || !agent) {
      this.submitError.set('Choose a persona and an agent.');
      return;
    }
    this.busy.set(true);
    try {
      const w = await this.api.post<Workspace>('/api/v1/workspaces', { name, persona, agent });
      await this.router.navigate(['/workspaces', w.id]);
    } catch (e) {
      if (e instanceof ApiError && e.code === 'git_unavailable') this.gitUnavailable.set(true);
      else if (e instanceof ApiError && (e.code === 'invalid_repository' || e.code === 'repository_exists'))
        this.nameError.set(e.message);
      else this.submitError.set(e);
    } finally {
      this.busy.set(false);
    }
  }
}
