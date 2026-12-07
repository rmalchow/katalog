import { ChangeDetectionStrategy, Component, computed, inject } from '@angular/core';
import { Status, Time, type Questionnaire } from '@katalog/shared';
import { QUESTIONNAIRE_STATUS } from '../../pages/questionnaire/status';
import { WorkbenchUi, sourceName } from '../workbench-ui';

/**
 * The Questions view (ux.html § 7, spec "Questionnaire tabs"): the current attempt's questionnaires and the user's
 * open ones with their state; a click opens the questionnaire as a tab (final ones read-only). The activity bar's badge
 * counts the open ones. Refreshed on `questionnaire.*` by WorkbenchUi.
 */
@Component({
  selector: 'kt-questions-view',
  imports: [Status, Time],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <h2 class="head">Questions</h2>
    @if (list().length) {
      <ul>
        @for (q of list(); track q.id) {
          <li>
            <button type="button" [class.active]="ui.active() === 'q:' + q.id" [attr.data-questionnaire]="q.id" [attr.data-status]="q.status" (click)="ui.openQuestionnaire(q.id)">
              <span class="title">{{ q.title }}</span>
              <span class="meta">
                <kt-status [value]="q.status" [map]="STATUS" />
                <span class="muted">{{ kind(q) }}</span>
                <kt-time class="muted" [value]="q.createdAt" />
              </span>
            </button>
          </li>
        }
      </ul>
    } @else {
      <p class="muted none">No questions. When your agent or a kata asks you something, it opens here as a tab.</p>
    }
  `,
  styles: `
    :host { display: block; padding: var(--space-2); font-size: var(--font-size-s); }
    .head { margin: 0 0 var(--space-2); padding: 0 var(--space-2); font-size: var(--font-size-xs); font-weight: 600; text-transform: uppercase; letter-spacing: 0.04em; color: var(--color-text-muted); }
    ul { margin: 0; padding: 0; list-style: none; display: flex; flex-direction: column; }
    button { display: flex; flex-direction: column; align-items: flex-start; gap: 2px; width: 100%; min-height: 0; padding: var(--space-2); text-align: left; background: transparent; border: 0; border-radius: var(--radius-m); color: inherit; }
    button:hover { background: var(--color-surface-hover); }
    button.active { box-shadow: inset 2px 0 0 var(--color-ember); }
    .title { font-weight: 600; }
    .meta { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); font-size: var(--font-size-xs); }
    .none { padding: 0 var(--space-2); }
  `,
})
export class QuestionsView {
  protected readonly ui = inject(WorkbenchUi);
  protected readonly STATUS = QUESTIONNAIRE_STATUS;
  /** Open ones first, then the attempt's others, newest first within each. */
  protected readonly list = computed(() => {
    const qs = this.ui.questionnaires();
    return [...qs.filter((q) => q.status === 'open'), ...qs.filter((q) => q.status !== 'open')];
  });

  protected kind(q: Questionnaire): string {
    if (q.quiz) return 'kata quiz';
    const from = sourceName(q.client);
    return from ? `from ${from}` : 'from you';
  }

}
