import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal, untracked } from '@angular/core';
import {
  ApiClient,
  CopyCommand,
  Icon,
  Notice,
  Prose,
  Section,
  Status,
  Time,
  type AnswerValue,
  type KataQuiz,
  type KataVersion,
  type Question,
  type QuizProblem,
  type QuizState,
  type QuizStatus,
  type QuizWhen,
  type StatusEntry,
} from '@katalog/shared';
import { renderMarkdown } from '@katalog/shared/markdown';
import { answerText } from '../questionnaire/questionnaire';

/** What <kt-status [map]> reads for a quiz's answer file (questionnaires-in-git Decision 11). */
export const QUIZ_STATE: Readonly<Record<QuizState, StatusEntry>> = {
  missing: { label: 'No answer file', tone: 'warn', icon: 'file' },
  unanswered: { label: 'Unanswered', tone: 'neutral', icon: 'circle' },
  partial: { label: 'Partly answered', tone: 'warn', icon: 'alert' },
  answered: { label: 'Answered', tone: 'ok', icon: 'ok' },
  unknown: { label: 'Not available', tone: 'neutral', icon: 'question' },
};

export const QUIZ_WHEN: Readonly<Record<QuizWhen, string>> = {
  before_work: 'Asked before the work starts',
  before_submit: 'Asked before submitting',
  after_pass: 'Asked after passing',
};

/** One question of a quiz with its answer, ready to show. */
interface ShownAnswer {
  id: string;
  label: string;
  /** Rendered Markdown, or null when the version's quiz is not known (its read failed). */
  prompt: string | null;
  /** Plain text; null when not answered. */
  answer: string | null;
}

/**
 * `kt-attempt-quizzes`: the "Quizzes" section of the attempt page (questionnaires-in-git Decision 11), for
 * every reader. The attempt detail carries each quiz's state and answers but no prompts; those come from the
 * attempted version, read once per version. The answers follow the attempt passed in, so a refetch of the page
 * (`attempt.updated`) shows the new ones.
 */
@Component({
  selector: 'kt-attempt-quizzes',
  imports: [CopyCommand, Icon, Notice, Prose, Section, Status, Time],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './attempt-quizzes.html',
  styles: `
    :host { display: contents; }
    .quizzes { display: flex; flex-direction: column; margin: 0; padding: 0; list-style: none; }
    .quiz { display: flex; flex-direction: column; gap: var(--space-2); padding-block: var(--space-3); }
    .quiz + .quiz { border-top: 1px solid var(--color-border); }
    .quiz-head { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2) var(--space-3); }
    .quiz-head h3 { margin: 0; font-size: var(--font-size-m); }
    .meta { margin: 0; font-size: var(--font-size-s); color: var(--color-text-muted); }
    .answers { display: flex; flex-direction: column; gap: var(--space-3); margin: var(--space-2) 0 0; padding: 0; list-style: none; }
    .answers > li { display: flex; flex-direction: column; gap: var(--space-1); padding-left: var(--space-3); border-left: 3px solid var(--color-border); }
    .q-label { font-weight: 600; overflow-wrap: anywhere; }
    .prompt :first-child { margin-top: 0; }
    .prompt :last-child { margin-bottom: 0; }
    .answer { margin: 0; white-space: pre-wrap; overflow-wrap: anywhere; }
    .problems { margin: 0; padding: 0; list-style: none; }
    .problems li { display: flex; align-items: flex-start; gap: var(--space-1); font-size: var(--font-size-s); color: var(--tone-bad); overflow-wrap: anywhere; }
    .problems kt-icon { flex: none; margin-top: 0.2em; }
    .hint { margin: 0; }
  `,
})
export class AttemptQuizzes {
  readonly quizzes = input.required<QuizStatus[]>();
  readonly kata = input.required<{ owner: string; name: string }>();
  readonly version = input.required<string>();
  /** The viewer is the attempt's learner: unanswered quizzes say how to answer them. */
  readonly learner = input(false);

  private readonly api = inject(ApiClient);

  protected readonly QUIZ_STATE = QUIZ_STATE;
  protected readonly QUIZ_WHEN = QUIZ_WHEN;

  /** The version's quizzes by id; empty until read, and when the read fails (answers then show without prompts). */
  private readonly declared = signal<Map<string, KataQuiz>>(new Map());
  private loadedFor: string | null = null;

  protected readonly unknown = computed(() => this.quizzes().some((q) => q.state === 'unknown'));

  /** Per quiz id what is shown under it: every question of the quiz with its answer, in the quiz's order. */
  protected readonly shown = computed(() => {
    const out = new Map<string, ShownAnswer[]>();
    for (const q of this.quizzes()) {
      if (!q.answers) continue;
      out.set(q.id, this.answersOf(q.answers, this.declared().get(q.id)));
    }
    return out;
  });

  constructor() {
    effect(() => {
      const k = this.kata();
      const v = this.version();
      if (!this.quizzes().length) return;
      const key = `${k.owner}/${k.name}@${v}`;
      if (this.loadedFor === key) return;
      this.loadedFor = key;
      untracked(() => void this.loadVersion(k.owner, k.name, v, key));
    });
  }

  private async loadVersion(owner: string, name: string, version: string, key: string): Promise<void> {
    try {
      const v = await this.api.get<KataVersion>(
        `/api/v1/katas/${encodeURIComponent(owner)}/${encodeURIComponent(name)}/versions/${encodeURIComponent(version)}`,
      );
      if (this.loadedFor === key) this.declared.set(new Map((v.quizzes ?? []).map((q) => [q.id, q])));
    } catch {
      // the answers show without their prompts
    }
  }

  private answersOf(answers: Record<string, AnswerValue>, quiz: KataQuiz | undefined): ShownAnswer[] {
    const show = (x: Question | undefined, id: string, i: number): ShownAnswer => ({
      id,
      label: x?.label || (x ? `Question ${i + 1}` : id),
      prompt: x ? renderMarkdown(x.prompt, { headingLevel: 4 }) : null,
      answer: answerText(x, answers[id]),
    });
    if (!quiz) return Object.keys(answers).map((id, i) => show(undefined, id, i));
    const known = quiz.questions.map((x, i) => show(x, x.id, i));
    // An answer to a question the quiz does not have (a hand-edited file) is still shown; the check names it.
    const ids = new Set(quiz.questions.map((x) => x.id));
    const extra = Object.keys(answers).filter((id) => !ids.has(id)).map((id, i) => show(undefined, id, i));
    return [...known, ...extra];
  }

  /** Not answered yet: the learner is told how to answer. */
  protected open(q: QuizStatus): boolean {
    return q.state === 'unanswered' || q.state === 'partial' || q.state === 'missing';
  }

  protected problemText(p: QuizProblem): string {
    const where = p.line ? `${p.file}:${p.line}` : p.file;
    return p.question ? `${where}: ${p.question}: ${p.message}` : `${where}: ${p.message}`;
  }
}
