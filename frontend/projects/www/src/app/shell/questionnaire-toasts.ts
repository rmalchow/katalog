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
  private readonly announced = new Set<string>();
  /** Questionnaires created after this were not missed (ISO time; the catch-up after a reconnect moves it). */
  private since = new Date().toISOString();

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
    if (!ids.length) return this.catchUp();
    await Promise.all(ids.map((id) => this.announce(id)));
  }

  /**
   * A refetch without events is the stream's (re)connect: an event sent while it was down is lost, so the open
   * questionnaires created since the last look are announced (e2e: one created right after a navigation was missed).
   */
  private async catchUp(): Promise<void> {
    const from = this.since;
    this.since = new Date().toISOString();
    let items: Questionnaire[];
    try {
      items = (await this.api.get<{ items: Questionnaire[] }>('/api/v1/questionnaires', { status: 'open', limit: 20 })).items;
    } catch {
      return;
    }
    await Promise.all(items.filter((q) => q.createdAt > from && !this.announced.has(q.id)).map((q) => this.announce(q.id)));
  }

  private async announce(id: string): Promise<void> {
    if (this.announced.has(id)) return;
    this.announced.add(id);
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
