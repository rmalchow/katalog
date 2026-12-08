import { ChangeDetectionStrategy, Component, inject } from '@angular/core';
import {
  Action,
  Badge,
  ChoiceGroup,
  Confirm,
  ErrorAlert,
  Icon,
  Notice,
  Prose,
  Scale,
  Stepper,
  type ChoiceOption,
  type ChoiceValue,
  type Question,
} from '@katalog/shared';
import { FINAL_NOTICE, QuestionnaireState, STATUS, answerText } from './questionnaire-state';

/**
 * The header line of a questionnaire: quiz, who asked, time left or when it ended, answered count, save state.
 * Reads the host's `QuestionnaireState`.
 */
@Component({
  selector: 'kt-questionnaire-line',
  imports: [Action, Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  styleUrl: './questionnaire-line.scss',
  template: `
    @if (s.quiz(); as z) {
      <span data-testid="quiz-line">Quiz <span class="kit-mono">{{ z.id }}</span>{{ z.of }}</span>
    }
    <span>{{ s.from() }}</span>
    <span>{{ s.when() }}</span>
    <span>{{ s.answeredCount() }} of {{ s.questions().length }} answered</span>
    @if (s.open()) {
      <span class="save" role="status" data-testid="save-state" [class.idle]="s.saveState() === 'idle'">
        @switch (s.saveState()) {
          @case ('saving') { Saving… }
          @case ('saved') { <kt-icon name="ok" class="tone-ok" /> Saved }
          @case ('failed') {
            <span class="tone-bad">Not saved</span> —
            <button ktAction kind="text" type="button" (click)="s.retry()">Retry</button>
          }
        }
      </span>
    }
  `,
})
export class QuestionnaireLine {
  protected readonly s = inject(QuestionnaireState);
}

/** The status badge of a questionnaire, from the host's `QuestionnaireState`. */
@Component({
  selector: 'kt-questionnaire-badge',
  imports: [Badge],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `@if (s.q(); as qn) { <kt-badge [tone]="STATUS[qn.status].tone">{{ STATUS[qn.status].label }}</kt-badge> }`,
  styles: ':host { display: contents; }',
})
export class QuestionnaireBadge {
  protected readonly s = inject(QuestionnaireState);
  protected readonly STATUS = STATUS;
}

/**
 * `kt-questionnaire-form` (workbench-katas-and-questions Decision 3): everything of a questionnaire below its header:
 * the final notice, steps and step navigation, the review step with Submit, the notices on secrets and on who reads
 * the answers, Not now and Delete. The state, and where the step lives, come from the host's `QuestionnaireState`:
 * `/q/<id>` (QuestionnairePage) and the workbench's questionnaire tab. Ctrl+Enter goes to the next step.
 */
@Component({
  selector: 'kt-questionnaire-form',
  imports: [Action, ChoiceGroup, Confirm, ErrorAlert, Icon, Notice, Prose, Scale, Stepper],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './questionnaire-form.html',
  styleUrl: './questionnaire-form.scss',
  host: { '(keydown.control.enter)': 'next($event)' },
})
export class QuestionnaireForm {
  protected readonly s = inject(QuestionnaireState);
  protected readonly FINAL_NOTICE = FINAL_NOTICE;

  protected next(e: Event): void {
    const i = this.s.index();
    if (i >= this.s.reviewIndex()) return;
    e.preventDefault();
    this.s.go(i + 1);
  }

  protected choiceOptions(x: Question): ChoiceOption[] {
    return (x.options ?? []).map((o) => ({ value: o.id, label: o.label }));
  }

  protected choiceValue(x: Question): ChoiceValue {
    const v = this.s.answers()[x.id];
    return v === undefined || typeof v === 'number' ? null : v;
  }

  protected scaleValue(x: Question): number | null {
    const v = this.s.answers()[x.id];
    return typeof v === 'number' ? v : null;
  }

  protected textValue(x: Question): string {
    const v = this.s.answers()[x.id];
    return typeof v === 'string' ? v : '';
  }

  /** Shown from 80 % of `maxLength` on. */
  protected count(x: Question): string | null {
    const max = x.maxLength ?? 2000;
    const len = this.textValue(x).length;
    return len >= max * 0.8 ? `${len} / ${max}` : null;
  }

  /** The answer as text for the review step. */
  protected display(x: Question): string | null {
    return answerText(x, this.s.answers()[x.id]);
  }
}
