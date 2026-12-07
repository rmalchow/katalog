import { Injectable, inject } from '@angular/core';
import { Router } from '@angular/router';
import { ApiClient, Events, Toasts, type Questionnaire, type ToastAction } from '@katalog/shared';
import { MachinePresence, workbenchQuestionnaireLink } from './machine-presence';

/**
 * Toasts for questionnaires created while a tab is open (questionnaires design.md Decision 16): `match`
 * collects the ids (`Events.on` hands the event to `match` only), `refetch` drains them, so two
 * creations inside one 300 ms window give two toasts. Nothing when the tab already shows `/q/<id>`.
 * In a tab running a workbench machine (workbench-katas-and-questions Decision 4) Answer opens the questionnaire as a
 * tab of the workbench instead, and there is no toast while the workbench shows and the questionnaire is (or is
 * about to be) its tab: the arrival there announces it.
 */
@Injectable({ providedIn: 'root' })
export class QuestionnaireToasts {
  private readonly api = inject(ApiClient);
  private readonly router = inject(Router);
  private readonly toasts = inject(Toasts);
  private readonly presence = inject(MachinePresence);
  private readonly pending = new Set<string>();

  constructor() {
    inject(Events).on(
      ['questionnaire.created'],
      (e) => {
        if (e.questionnaire) this.pending.add(e.questionnaire);
        return !!e.questionnaire;
      },
      () => this.drain(),
    );
  }

  private async drain(): Promise<void> {
    const ids = [...this.pending];
    this.pending.clear();
    await Promise.all(ids.map((id) => this.announce(id)));
  }

  private async announce(id: string): Promise<void> {
    let q: Questionnaire;
    try {
      q = await this.api.get<Questionnaire>(`/api/v1/questionnaires/${encodeURIComponent(id)}`);
    } catch {
      return; // gone already, or not ours: the inbox still remembers
    }
    const path = this.router.url.split(/[?#]/)[0];
    if (q.status !== 'open' || path === `/q/${q.id}`) return;
    const ws = this.presence.workspace();
    if (ws && path === `/workbench/${ws}`) return;
    const n = q.questions.length;
    const what = `${n} ${n === 1 ? 'question' : 'questions'}`;
    let link: ToastAction['link'] = ['/q', q.id];
    if (ws) {
      const w = workbenchQuestionnaireLink(ws, q.id);
      link = this.router.createUrlTree(w.path, { queryParams: w.query });
    }
    this.toasts.info(q.client ? `${q.client} has ${what} for you` : `You have ${what}`, { action: { label: 'Answer', link } });
  }
}
