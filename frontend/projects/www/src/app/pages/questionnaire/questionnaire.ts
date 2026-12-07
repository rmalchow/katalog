import { ChangeDetectionStrategy, Component, computed, effect, inject, input } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { Action, NotFound, Page, Session } from '@katalog/shared';
import { PageTitle } from '../../title-strategy';
import { attemptCrumbs, profileCrumb, refName, workspaceCrumbs } from '../crumbs';
import { QuestionnaireBadge, QuestionnaireForm, QuestionnaireLine } from './questionnaire-form';
import { QuestionnaireState } from './questionnaire-state';

export { SAVE_DELAY_MS, answerText, normalise, type SaveState } from './questionnaire-state';

/**
 * `/q/:id` (questionnaires design.md Decision 15): the page shell around `kt-questionnaire-form`: title,
 * breadcrumb, status badge and header line. The step lives in the page's own `?step=` (`1`…`n`, `review`).
 */
@Component({
  selector: 'kt-questionnaire-page',
  imports: [RouterLink, Action, NotFound, Page, QuestionnaireBadge, QuestionnaireForm, QuestionnaireLine],
  providers: [QuestionnaireState],
  changeDetection: ChangeDetectionStrategy.OnPush,
  templateUrl: './questionnaire.html',
})
export class QuestionnairePage {
  readonly id = input.required<string>();
  /** `?step=`: `1`…`n` or `review`; anything else is the default step. */
  readonly step = input<string | undefined>();

  private readonly router = inject(Router);
  private readonly session = inject(Session);
  private readonly title = inject(PageTitle);
  protected readonly s = inject(QuestionnaireState);

  /**
   * page-breadcrumbs design.md Decision 5: below its attempt (wherever that hangs) or its workspace,
   * otherwise below `@bob / Overview`, where it is listed (profile-crumbs design.md Decision 5); only the
   * owner ever sees the page. While the attempt is read, or when that fails, below `@bob / Attempts`.
   */
  protected readonly crumbs = computed(() => {
    const q = this.s.q();
    const h = this.session.me()?.handle;
    if (!q) return [];
    const title = { label: q.title };
    const a = this.s.linkedAttempt();
    if (!h) return [title];
    if (q.attempt && a?.id === q.attempt) return [...attemptCrumbs(a, h), title];
    if (q.attempt) return [profileCrumb(h), { label: 'Attempts', link: ['/', h, 'attempts'] }, title];
    if (q.workspace && q.workspaceId) return [...workspaceCrumbs(h, { id: q.workspaceId, name: refName(q.workspace) }), title];
    return [profileCrumb(h), { label: 'Overview', link: ['/', h] }, title];
  });

  constructor() {
    this.s.bind({
      id: this.id,
      step: this.step,
      go: (step) => void this.router.navigate([], { queryParams: { step }, queryParamsHandling: 'merge' }),
      // profile-crumbs design.md Decision 9: back to where it was listed.
      removed: async (q) => {
        const h = this.session.me()?.handle;
        if (q?.attempt) await this.router.navigate(['/attempts', q.attempt]);
        else if (q?.workspaceId && h) await this.router.navigate(['/', h, 'workspaces', q.workspaceId]);
        else await this.router.navigate(h ? ['/', h] : ['/dashboard']);
      },
    });
    effect(() => {
      const q = this.s.q();
      if (q) this.title.set(q.title);
    });
  }
}
