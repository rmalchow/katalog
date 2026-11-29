import { ChangeDetectionStrategy, Component, effect, inject, input, signal, untracked } from '@angular/core';
import { ApiClient, Events, List, Row, Section, Status, Time, type Questionnaire, type QuestionnairePage } from '@katalog/shared';
import { QUESTIONNAIRE_STATUS } from './status';

/** The newest this many are shown; more are only counted (profile-crumbs design.md Decision 6). */
export const SECTION_LIMIT = 100;

/**
 * <kt-questionnaires-section [params]="{ workspace: id }">: the own questionnaires one place holds, newest
 * first, as a section that is absent while it lists nothing (profile-crumbs design.md Decision 5). Used by
 * the workspace page (`workspace=<id>`) and the own profile's Overview (`attempt=none&workspace=none`,
 * with `showKata`). Refreshes on every `questionnaire.*` event; a failed request keeps what is shown.
 */
@Component({
  selector: 'kt-questionnaires-section',
  imports: [List, Row, Section, Status, Time],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (rows().length) {
      <kt-section heading="Questionnaires" icon="agent">
        <kt-list label="Questionnaires" [count]="rows().length">
          @for (q of rows(); track q.id) {
            <li ktRow [link]="['/q', q.id]">
              {{ q.title }}
              @if (showKata() && q.kata) { <span secondary>{{ q.kata }}</span> }
              <span end class="end">
                <kt-status [value]="q.status" [map]="STATUS" />
                @if (q.status === 'open') { <span class="muted">{{ left(q) }}</span> } @else { <kt-time [value]="q.createdAt" /> }
              </span>
            </li>
          }
          @if (total() > rows().length) {
            <p foot class="muted">Showing the newest {{ rows().length }} of {{ total() }}</p>
          }
        </kt-list>
      </kt-section>
    }
  `,
  styles: `
    .end { display: inline-flex; align-items: center; gap: var(--space-2); }
    .muted { color: var(--color-text-muted); }
    p { margin: 0; }
  `,
})
export class QuestionnairesSection {
  /** The listing's filter, e.g. `{ workspace: '<id>' }`. */
  readonly params = input.required<Record<string, string>>();
  /** Name the linked kata under the title (the Overview's leftovers). */
  readonly showKata = input(false);

  private readonly api = inject(ApiClient);
  protected readonly STATUS = QUESTIONNAIRE_STATUS;
  protected readonly rows = signal<Questionnaire[]>([]);
  protected readonly total = signal(0);
  private seq = 0;

  constructor() {
    effect(() => {
      const params = this.params();
      untracked(() => void this.load(params));
    });
    inject(Events).on(
      ['questionnaire.created', 'questionnaire.answered', 'questionnaire.submitted', 'questionnaire.declined', 'questionnaire.cancelled', 'questionnaire.expired'],
      () => true,
      () => this.load(this.params()),
    );
  }

  private async load(params: Record<string, string>): Promise<void> {
    const seq = ++this.seq;
    try {
      const r = await this.api.get<QuestionnairePage>('/api/v1/questionnaires', { ...params, limit: SECTION_LIMIT });
      if (seq !== this.seq) return;
      this.rows.set(r.items);
      this.total.set(r.total ?? r.items.length);
    } catch {
      // keep what is shown
    }
  }

  /** "23 h left", "3 d left", "5 min left"; "expiring" at or past the deadline. */
  protected left(q: Questionnaire): string {
    const ms = new Date(q.expiresAt).getTime() - Date.now();
    if (ms <= 0) return 'expiring';
    const min = Math.ceil(ms / 60_000);
    if (min < 60) return `${min} min left`;
    const h = Math.round(min / 60);
    return h < 48 ? `${h} h left` : `${Math.round(h / 24)} d left`;
  }
}
