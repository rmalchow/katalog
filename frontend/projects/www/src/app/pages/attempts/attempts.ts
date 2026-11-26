import { ChangeDetectionStrategy, Component, computed, effect, inject, input, signal } from '@angular/core';
import { Router, RouterLink } from '@angular/router';
import { ATTEMPT_STATUS, ApiClient, Events, List, Page, Progress, Row, Segmented, Status, TechIcon, Time, leadTech, Icon, type Attempt, type ListState } from '@katalog/shared';

type Filter = 'open' | 'completed' | null;

/** `/attempts?state=open|completed`: design.md Decision 11. Not paged: the api is not. */
@Component({
  imports: [RouterLink, List, Page, Progress, Row, Segmented, Status, TechIcon, Time, Icon],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    <kt-page heading="Attempts" lede="Every kata you started">
      <kt-list label="Attempts" [state]="listState()" [error]="error()" [count]="attempts()?.length ?? null" (retry)="load(filter())">
        <kt-segmented band label="Show" [options]="options" [value]="filter()" (valueChange)="go($event ?? null)" />
        <span empty>
          @if (filter(); as f) {
            No {{ f }} attempts.
          } @else {
            No attempts yet. <a routerLink="/katas">Find a kata</a>
          }
        </span>
        @for (a of attempts(); track a.id) {
          <li ktRow [link]="['/attempts', a.id]">
            @if (leadTech(a.kata); as t) { <kt-tech-icon media decorative [value]="t" /> } @else { <kt-icon media name="kata" /> }
            {{ a.kata.title }}
            <span secondary>{{ a.kata.owner }}/{{ a.kata.name }} · {{ a.version }}</span>
            <kt-status end [value]="a.status" [map]="ATTEMPT_STATUS" />
            <span end class="kit-num" aria-hidden="true">{{ a.progress.met }}/{{ a.progress.total }}</span>
            <kt-progress end [value]="a.progress.met" [max]="a.progress.total" label="Objectives met" />
            <kt-time end [value]="a.lastActivityAt" />
          </li>
        }
      </kt-list>
    </kt-page>
  `,
  styles: `kt-progress { width: 4rem; }`,
})
export class AttemptsPage {
  /** Query param `state`; anything but open/completed means all. */
  readonly state = input<string>();

  protected readonly leadTech = leadTech;
  private readonly api = inject(ApiClient);
  private readonly router = inject(Router);
  protected readonly ATTEMPT_STATUS = ATTEMPT_STATUS;
  protected readonly options: { label: string; value: Filter }[] = [
    { label: 'All', value: null },
    { label: 'Open', value: 'open' },
    { label: 'Completed', value: 'completed' },
  ];

  protected readonly filter = computed<Filter>(() => {
    const s = this.state();
    return s === 'open' || s === 'completed' ? s : null;
  });
  protected readonly attempts = signal<Attempt[] | null>(null);
  protected readonly error = signal<unknown>(null);
  protected readonly listState = computed<ListState>(() => (this.error() ? 'error' : this.attempts() ? 'ready' : 'loading'));
  private seq = 0;

  constructor() {
    effect(() => void this.load(this.filter()));
    inject(Events).on(
      ['attempt.updated', 'submission.created', 'review.posted'],
      () => true,
      () => this.refresh(),
    );
  }

  /** Live refetch: keeps the list on screen, no loading state, no error on failure. */
  protected async refresh(): Promise<void> {
    const seq = ++this.seq;
    const filter = this.filter();
    try {
      const r = await this.api.get<{ attempts: Attempt[] }>('/api/v1/attempts', filter ? { state: filter } : undefined);
      if (seq === this.seq) this.attempts.set(r.attempts);
    } catch {
      // keep the shown list
    }
  }

  protected async load(filter: Filter): Promise<void> {
    const seq = ++this.seq; // a slower earlier answer must not overwrite the current filter's
    this.attempts.set(null);
    this.error.set(null);
    try {
      const r = await this.api.get<{ attempts: Attempt[] }>('/api/v1/attempts', filter ? { state: filter } : undefined);
      if (seq === this.seq) this.attempts.set(r.attempts);
    } catch (e) {
      if (seq === this.seq) this.error.set(e);
    }
  }

  protected go(state: Filter): void {
    void this.router.navigate(['/attempts'], { queryParams: { state } });
  }
}
