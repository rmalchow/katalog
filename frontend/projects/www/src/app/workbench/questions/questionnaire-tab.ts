import { ChangeDetectionStrategy, Component, computed, effect, inject, input, untracked } from '@angular/core';
import { Router } from '@angular/router';
import { QuestionnaireBadge, QuestionnaireForm, QuestionnaireLine } from '../../pages/questionnaire/questionnaire-form';
import { QuestionnaireState } from '../../pages/questionnaire/questionnaire-state';
import { MachineSession } from '../machine/machine-session';
import { WorkbenchUi, sourceName } from '../workbench-ui';

/**
 * A questionnaire as an editor tab (ux.html § 7, Decision 3): the questionnaire page's form in a tab frame, the step
 * kept in the workbench's address as `q` and `step` (Back between steps stays on the workbench). Answering and
 * submitting use the page's session, so the agent in the machine cannot answer for the learner.
 */
@Component({
  selector: 'kt-questionnaire-tab',
  imports: [QuestionnaireBadge, QuestionnaireForm, QuestionnaireLine],
  providers: [QuestionnaireState],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (s.notFound()) {
      <p class="muted">This questionnaire is gone.</p>
    } @else {
      <header>
        @if (s.q(); as q) {
          @if (q.status === 'open' && q.client) {
            <!-- Not "is waiting": the program may have stopped waiting meanwhile (UAT round 2, finding 7). -->
            <p class="waiting" data-testid="agent-waiting">Asked by {{ waiter(q.client) }}. It gets your answers when you submit.</p>
          }
          <div class="title"><h1>{{ q.title }}</h1><kt-questionnaire-badge /></div>
          <kt-questionnaire-line data-testid="header-line" />
        }
      </header>
      <kt-questionnaire-form />
    }
  `,
  styles: `
    :host { display: flex; flex-direction: column; gap: var(--space-4); padding: var(--space-4) var(--space-5); --stepper-top: 0; }
    header { display: flex; flex-direction: column; gap: var(--space-1); }
    .title { display: flex; align-items: center; gap: var(--space-3); }
    h1 { margin: 0; font-size: var(--font-size-l, 1.25rem); }
    .waiting { margin: 0; font-size: var(--font-size-s); color: var(--color-ember-text, var(--color-text)); font-weight: 600; }
  `,
})
export class QuestionnaireTab {
  readonly id = input.required<string>();
  protected readonly s = inject(QuestionnaireState);
  private readonly ui = inject(WorkbenchUi);
  private readonly router = inject(Router);
  private readonly machine = inject(MachineSession);
  /** "a program in your machine" for the bridged CLI, else the client's name. */
  protected waiter(client: string): string {
    const n = sourceName(client);
    return n === 'your machine' ? 'a program in your machine' : (n ?? client);
  }
  private readonly step = computed(() => this.ui.stepOf(this.id()));

  constructor() {
    this.s.bind({
      id: this.id,
      step: this.step,
      go: (step) => {
        this.ui.rememberStep(this.id(), step);
        const ws = this.machine.workspace()?.name;
        if (ws) void this.router.navigate(['/workbench', ws], { queryParams: { q: this.id(), step }, queryParamsHandling: 'merge' });
      },
      removed: () => this.ui.close(`q:${this.id()}`),
    });
    effect(() => {
      const q = this.s.q();
      // untracked: patch reads the tabs it writes, which would make this effect run for ever (the page froze).
      if (q) untracked(() => this.ui.patch(`q:${q.id}`, { title: q.title }));
    });
  }
}
