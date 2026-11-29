import { ChangeDetectionStrategy, Component, computed, inject, input } from '@angular/core';
import { ReactiveFormsModule } from '@angular/forms';
import { Events, FilterBar, List, PagedList, Pager, Row, Section, Segmented, Session, Status, Time, ApiClient, type Questionnaire, type QuestionnairePage } from '@katalog/shared';
import { ListFilters } from '../../../lists/list-filters';
import { QUESTIONNAIRE_STATUS } from './status';

type Choice = 'open' | 'submitted' | null;

/**
 * `/<me>/questionnaires`, a tab of the profile (questionnaires design.md Decision 16): the own
 * questionnaires in a section card, newest first, filtered by status, paged with kt-pager (numbered-paging).
 */
@Component({
  selector: 'kt-questionnaires-page',
  imports: [ReactiveFormsModule, FilterBar, List, Pager, Row, Section, Segmented, Status, Time],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kt-section heading="Questionnaires" icon="agent">
      <p class="muted">Questions your agent asks you in the browser when it wants several answers at once.</p>
      <kt-list label="Questionnaires" [state]="list.state()" [error]="list.error()" [busy]="list.busy()"
               noMatchText="No questionnaires match." [count]="list.state() === 'ready' ? list.rows().length : null"
               [filtered]="filters.active()" (retry)="load()" (clear)="filters.clear()">
        <kt-filter-bar band [formGroup]="filters.form" [active]="filters.active()" (clear)="filters.clear()">
          <kt-segmented label="Show" [options]="choices" [value]="choice()" (valueChange)="filters.set('status', $event ?? null)" />
          <kt-pager top [page]="list.page()" [pages]="list.last()" [size]="list.size()" [total]="list.total()" [shown]="list.rows().length" (pageChange)="list.goTo($event)" />
        </kt-filter-bar>
        <span empty>No questionnaires yet. Your agent creates one when it wants to ask you several questions at once.</span>
        @for (q of list.rows(); track q.id) {
          <li ktRow [link]="['/q', q.id]">
            {{ q.title }}
            <span secondary>
              {{ q.client ? 'From ' + q.client : 'From you' }} · {{ q.questions.length }} {{ q.questions.length === 1 ? 'question' : 'questions' }}
              @if (q.kata) { · {{ q.kata }} } @else if (q.workspace) { · workspace {{ q.workspace }} }
            </span>
            <span end>
              <kt-status [value]="q.status" [map]="STATUS" />
              @if (q.status === 'open') { <span class="muted">{{ left(q) }}</span> }
              @else { <kt-time [value]="q.createdAt" /> }
            </span>
          </li>
        }
        <kt-pager foot [page]="list.page()" [pages]="list.last()" [size]="list.size()" [total]="list.total()" [shown]="list.rows().length"
                  [busy]="list.busy()" (pageChange)="list.goTo($event)" />
      </kt-list>
    </kt-section>
  `,
  styles: `
    p { margin: 0; }
  `,
})
export class QuestionnairesPage {
  readonly status = input<string>();
  readonly page = input<string>();
  readonly size = input<string>();
  private readonly api = inject(ApiClient);
  private readonly session = inject(Session);
  protected readonly handle = computed(() => this.session.me()?.handle ?? '');
  protected readonly STATUS = QUESTIONNAIRE_STATUS;

  protected readonly choices: { label: string; value: Choice }[] = [
    { label: 'All', value: null },
    { label: 'Open', value: 'open' },
    { label: 'Submitted', value: 'submitted' },
  ];
  protected readonly choice = () => this.choices.find((c) => c.value === this.status())?.value ?? null;

  // ponytail: ListFilters with only the status key, one fixed order and no facets.
  protected readonly filters = new ListFilters({
    path: () => `/${this.handle()}/questionnaires`,
    form: [] as const,
    inputs: { status: () => (['open', 'submitted'].includes(this.status() ?? '') ? this.status() : undefined) },
    sort: () => undefined,
    orders: [{ value: 'newest', label: 'Newest' }],
    facets: { endpoint: '', q: false },
  });

  protected readonly list = new PagedList<Questionnaire>({
    id: 'questionnaires',
    page: this.page,
    size: this.size,
    watch: () => [this.filters.apiParams(), this.filters.order()],
    fetch: async (offset, limit) => {
      const r = await this.api.get<QuestionnairePage>('/api/v1/questionnaires', { ...this.filters.apiParams(), offset, limit });
      return { rows: r.items, total: r.total ?? 0 };
    },
    url: () => ({ commands: ['/', this.handle(), 'questionnaires'], queryParams: this.filters.query() }),
  });

  constructor() {
    inject(Events).on(
      ['questionnaire.created', 'questionnaire.answered', 'questionnaire.submitted', 'questionnaire.declined', 'questionnaire.cancelled', 'questionnaire.expired'],
      () => true,
      () => this.list.refresh(),
    );
  }

  protected load(): Promise<void> {
    return this.list.reload();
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
