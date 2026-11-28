import { Injectable, inject } from '@angular/core';
import { Router } from '@angular/router';
import { ApiClient, Events, Toasts, type Questionnaire } from '@katalog/shared';

/**
 * Toasts for questionnaires created while a tab is open (questionnaires design.md Decision 16): `match`
 * collects the ids (`Events.on` hands the event to `match` only), `refetch` drains them, so two
 * creations inside one 300 ms window give two toasts. Nothing when the tab already shows `/q/<id>`.
 */
@Injectable({ providedIn: 'root' })
export class QuestionnaireToasts {
  private readonly api = inject(ApiClient);
  private readonly router = inject(Router);
  private readonly toasts = inject(Toasts);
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
    if (q.status !== 'open' || this.router.url.split(/[?#]/)[0] === `/q/${q.id}`) return;
    const n = q.questions.length;
    const what = `${n} ${n === 1 ? 'question' : 'questions'}`;
    this.toasts.info(q.client ? `${q.client} has ${what} for you` : `You have ${what}`, { action: { label: 'Answer', link: ['/q', q.id] } });
  }
}
