import { Component, inject, input, signal } from '@angular/core';
import { FormControl, FormGroup, ReactiveFormsModule, Validators } from '@angular/forms';
import { Router, RouterLink } from '@angular/router';
import { Action, Agent, ApiClient, ApiError, ErrorAlert, Field, Page, Persona, Section, Workspace } from '@katalog/shared';

const ref = (p: Persona) => `${p.owner}/${p.name}`;

@Component({
  selector: 'kt-workspace-new-page',
  imports: [ReactiveFormsModule, RouterLink, ErrorAlert, Page, Section, Field, Action],
  template: `
    <kt-page heading="New workspace" [crumbs]="[{ label: 'Workspaces', link: '/workspaces' }, { label: 'New workspace' }]">
      <kt-error-alert [error]="loadError()" />
      <form [formGroup]="form" (ngSubmit)="submit()" class="kit-form" novalidate>
        <kt-section heading="Workspace" icon="workspace">
          <div class="kit-form">
            <kt-field label="Name" [error]="nameError()" hint="Lowercase letters, digits and single hyphens.">
              <input formControlName="name" autocomplete="off" />
            </kt-field>
            <fieldset class="kit-choices">
              <legend>Persona</legend>
              @for (p of personas(); track ref(p)) {
                <label><input type="radio" formControlName="persona" [value]="ref(p)" />
                  <span>{{ p.title }}<small>{{ p.summary }}</small></span></label>
              }
            </fieldset>
            <fieldset class="kit-choices">
              <legend>Agent</legend>
              @for (a of agents(); track ref(a)) {
                <label><input type="radio" formControlName="agent" [value]="ref(a)" />
                  <span>{{ a.title }}<small>{{ a.summary }}</small></span></label>
              }
            </fieldset>
          </div>
        </kt-section>
        @if (gitUnavailable()) {
          <p role="alert">
            The workspace was created but its files could not be generated yet. Press Regenerate in a moment
            on its page in <a routerLink="/workspaces">your workspaces</a>.
          </p>
        }
        <kt-error-alert [error]="submitError()" />
        <div class="kit-form-actions">
          <button ktAction tone="primary" type="submit" [busy]="busy()">Create workspace</button>
        </div>
      </form>
    </kt-page>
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
        const pick = (list: Persona[], want?: string) => {
          const hit = list.find((x) => ref(x) === want) ?? list[0];
          return hit && ref(hit);
        };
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
