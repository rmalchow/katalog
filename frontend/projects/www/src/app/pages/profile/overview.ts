import { ChangeDetectionStrategy, Component, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { Action, ApiClient, ApiError, Heatmap, List, Section, Session, Stat, State, type KataSummary, type SharedActivity } from '@katalog/shared';
import { KINDS } from '../dashboard/dashboard';
import { KataRow } from '../../lists/kata-row';
import { QuestionnairesSection } from '../questionnaire/questionnaires-section';
import { ProfileLayout } from './profile';

const plural = (n: number, one: string) => (n === 1 ? one : `${one}s`);

/** `/:handle`, the Overview tab (profile-hub design.md Decision 6): author stats and the three newest katas. */
@Component({
  imports: [Action, Heatmap, KataRow, List, QuestionnairesSection, RouterLink, Section, Stat, State],
  changeDetection: ChangeDetectionStrategy.OnPush,
  template: `
    @if (layout.profile()?.stats; as s) {
      <div class="stats">
        <kt-stat [value]="s.katas" [label]="plural(s.katas, 'kata')" />
        <kt-stat [value]="s.stars" [label]="plural(s.stars, 'star')" />
        <kt-stat [value]="s.attemptsStarted" [label]="plural(s.attemptsStarted, 'attempt')" />
      </div>
    }
    @if (activityState() !== 'hidden') {
      <kt-section heading="Activity" icon="dashboard">
        @if (activity(); as a) {
          <kt-heatmap [from]="a.from" [to]="a.to" [days]="a.days" [kinds]="KINDS" />
          <div class="stats">
            <kt-stat [value]="days(a.streaks.current)" label="Current streak" />
            <kt-stat [value]="days(a.streaks.longest)" label="Longest streak" />
          </div>
          @if (layout.mine() && session.me()?.showActivity === false) {
            <p class="note">Only you can see this. <a [routerLink]="['/', handle, 'settings', 'profile']">Change in settings</a></p>
          }
        } @else {
          <kt-state [kind]="activityState() === 'error' ? 'error' : 'loading'" [error]="activityError()" (retry)="loadActivity()" />
        }
      </kt-section>
    }
    <!-- profile-crumbs design.md Decision 5: the own questionnaires no attempt or workspace holds; absent while none. -->
    @if (layout.mine()) { <kt-questionnaires-section [params]="LEFTOVERS" [showKata]="true" /> }
    <kt-section heading="Newest katas" icon="kata">
      <a ktAction kind="text" actions [routerLink]="['/', handle, 'katas']">All katas</a>
      <kt-list label="Newest katas" [state]="state()" [error]="error()" [count]="state() === 'ready' ? katas().length : null"
               emptyText="No katas yet." (retry)="load()">
        @for (k of katas(); track k.id) {
          <li ktKataRow [owner]="false" [mine]="layout.mine()" [kata]="k"></li>
        }
        <p foot class="list-foot"><span class="muted">Showing {{ katas().length }} of {{ total() ?? katas().length }} {{ (total() ?? katas().length) === 1 ? 'kata' : 'katas' }}</span></p>
      </kt-list>
    </kt-section>
  `,
  styles: `
    :host { display: flex; flex-direction: column; gap: var(--space-5); }
    .list-foot { display: flex; align-items: center; min-height: var(--control-height); margin: 0; }
    .list-foot .muted { color: var(--color-text-muted); }
    .stats { display: grid; grid-template-columns: repeat(auto-fill, minmax(10rem, 1fr)); gap: var(--space-3); }
    .note { color: var(--color-text-muted); }
    kt-heatmap { display: block; margin-bottom: var(--space-3); }
    p { margin: var(--space-3) 0 0; }
  `,
})
export class ProfileOverview {
  protected readonly layout = inject(ProfileLayout);
  private readonly api = inject(ApiClient);
  protected readonly session = inject(Session);
  protected readonly plural = plural;
  protected readonly KINDS = KINDS;
  protected readonly LEFTOVERS = { attempt: 'none', workspace: 'none' };
  protected readonly days = (n: number) => `${n} ${plural(n, 'day')}`;
  protected readonly activity = signal<SharedActivity | null>(null);
  protected readonly activityState = signal<'loading' | 'ready' | 'error' | 'hidden'>('loading');
  protected readonly activityError = signal<unknown>(null);
  protected readonly handle = this.layout.profile()?.handle ?? '';
  protected readonly katas = signal<KataSummary[]>([]);
  protected readonly total = signal<number | null>(null);
  protected readonly state = signal<'loading' | 'ready' | 'error'>('loading');
  protected readonly error = signal<unknown>(null);

  constructor() {
    void this.load();
    void this.loadActivity();
  }

  /** 404 means not shared (or not visible): no section at all. */
  protected async loadActivity(): Promise<void> {
    this.activityState.set('loading');
    const url = `/api/v1/users/${encodeURIComponent(this.handle)}/activity`;
    const tz = Intl.DateTimeFormat().resolvedOptions().timeZone;
    try {
      // Encoded by hand: HttpParams leaves the "/" of "Europe/Berlin" bare.
      this.activity.set(await this.api.get<SharedActivity>(tz ? `${url}?tz=${encodeURIComponent(tz)}` : url));
      this.activityState.set('ready');
    } catch (e) {
      if (e instanceof ApiError && e.status === 404) this.activityState.set('hidden');
      else {
        this.activityError.set(e);
        this.activityState.set('error');
      }
    }
  }

  protected async load(): Promise<void> {
    this.state.set('loading');
    try {
      const r = await this.api.get<{ katas: KataSummary[]; total?: number }>('/api/v1/katas', { owner: this.handle, limit: 3 });
      this.katas.set(r.katas);
      this.total.set(r.total ?? null);
      this.state.set('ready');
    } catch (e) {
      this.error.set(e);
      this.state.set('error');
    }
  }
}
