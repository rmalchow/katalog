import { Component, computed, inject, signal } from '@angular/core';
import { RouterLink } from '@angular/router';
import { ApiClient, Badge, Card, Notice, Progress, Section, State, Time, type AdminAiOverview } from '@katalog/shared';
import { PROBLEM_TEXT } from './ai';
import { AiAcknowledge } from './ack';
import { ITEM_STATUS, KIND_LABEL, WAIT_REASON, acknowledgeable, detailLink, itemCounts, itemSubject, releasable, usedFor } from './items';
import { onAiActivity } from './live';
import { AiRelease } from './release';

const usd = (n: number) => `$${n.toFixed(2)}`;

/** `/ai`: the AI area's Overview tab (kata-checks design.md Decisions 20, 22). */
@Component({
  selector: 'kt-ai-overview',
  imports: [RouterLink, AiAcknowledge, AiRelease, Badge, Card, Notice, Progress, Section, State, Time],
  host: { class: 'kit-stack' },
  template: `
    @if (error() && !data()) {
      <kt-state kind="error" [error]="error()" (retry)="load()" />
    } @else if (!data()) {
      <kt-state kind="loading" />
    } @else {
      @let d = data()!;
      <div class="kit-cards">
        <kt-card heading="AI status" icon="dashboard">
          <p data-testid="ai-status">
            <kt-badge [tone]="d.status.state === 'ready' ? 'ok' : d.status.state === 'off' ? 'neutral' : 'warn'">{{ d.status.state === 'ready' ? 'Ready' : d.status.state === 'off' ? 'Off' : 'Not ready' }}</kt-badge>
            Circuit breaker {{ d.status.breaker.state }}
            @if (d.status.breaker.state === 'open' && d.status.breaker.openUntil) { until <kt-time [value]="d.status.breaker.openUntil" mode="datetime" /> }
          </p>
          @for (p of d.status.problems; track p) { <kt-notice tone="warn" icon="warn">{{ problemText[p] ?? p }}</kt-notice> }
          <p><a routerLink="/ai/settings">Settings</a></p>
        </kt-card>
        <kt-card heading="Money spent" icon="database">
          <p data-testid="spend-today">Today: <strong class="kit-num">{{ todayText() }}</strong></p>
          @if (d.spend.dailyCapUsd !== null) {
            <kt-progress [value]="d.spend.todayUsd" [max]="d.spend.dailyCapUsd" label="Spend today against the daily cap"
                         [tone]="d.spend.dailyExhausted ? 'bad' : d.spend.dailyWarning ? 'warn' : 'primary'" />
          }
          @if (d.spend.dailyExhausted) {
            <kt-notice tone="bad" icon="alert" data-testid="spend-day-state">Today's budget is used up: new platform reviews are refused and kata checks wait until 00:00 UTC.</kt-notice>
          } @else if (d.spend.dailyWarning) {
            <kt-notice tone="warn" icon="warn" data-testid="spend-day-state">{{ d.spend.warnPercent }} % of today's budget is used.</kt-notice>
          }
          <p data-testid="spend-month">{{ d.spend.month }}: <strong class="kit-num">{{ monthText() }}</strong></p>
          @if (d.spend.capUsd !== null) {
            <kt-progress [value]="d.spend.monthUsd" [max]="d.spend.capUsd" label="Spend this month against the cap"
                         [tone]="d.spend.exhausted ? 'bad' : d.spend.warning ? 'warn' : 'primary'" />
          }
          @if (d.spend.exhausted) {
            <kt-notice tone="bad" icon="alert" data-testid="spend-state">The monthly budget is used up: new platform reviews are refused and kata checks wait.</kt-notice>
          } @else if (d.spend.warning) {
            <kt-notice tone="warn" icon="warn" data-testid="spend-state">{{ d.spend.warnPercent }} % of the monthly budget is used.</kt-notice>
          }
          <p><a routerLink="/ai/usage" data-testid="usage-link">Usage</a></p>
        </kt-card>
      </div>

      <kt-section heading="Checks waiting" icon="clock">
        <p class="muted"><span class="kit-num">{{ d.checksWaiting.total }}</span> {{ d.checksWaiting.total === 1 ? 'version waits' : 'versions wait' }} for a check or {{ d.checksWaiting.total === 1 ? 'is' : 'are' }} held.</p>
        @if (d.checksWaiting.items.length) {
          <ul class="items" data-testid="checks-waiting">
            @for (i of d.checksWaiting.items; track i.kind + i.id) {
              <li>
                <a [routerLink]="detailLink(i)"><strong>{{ subject(i) }}</strong></a>
                <kt-badge [tone]="status[i.status].tone">{{ status[i.status].label }}</kt-badge>
                @if (i.status === 'held') { <span class="muted">{{ counts(i) }}</span> }
                @else if (i.waitReason) { <span class="muted">{{ waitReason[i.waitReason] }}</span> }
                @if (usedFor(i); as u) { <span class="muted" data-testid="used-for">{{ u }}</span> }
                <kt-time [value]="i.createdAt" />
                @if (releasable(i)) {
                  <span class="end">
                    @if (acknowledgeable(i)) { <kt-ai-acknowledge [item]="i" (changed)="load()" /> }
                    <kt-ai-release [item]="i" (released)="load()" />
                  </span>
                }
              </li>
            }
          </ul>
          @if (d.checksWaiting.total > d.checksWaiting.items.length) {
            <p><a routerLink="/ai/submissions" [queryParams]="{ kind: 'kata_check', status: 'pending,held' }">All {{ d.checksWaiting.total }}</a></p>
          }
        }
      </kt-section>

      <kt-section heading="Flagged" icon="warn">
        @if (d.flagged.length) {
          <ul class="items" data-testid="flagged">
            @for (i of d.flagged; track i.kind + i.id) {
              <li>
                <a [routerLink]="detailLink(i)"><strong>{{ subject(i) }}</strong></a>
                <span class="muted">{{ kind[i.kind] }}</span>
                <kt-badge [tone]="status[i.status].tone">{{ status[i.status].label }}</kt-badge>
                <span class="muted">{{ counts(i) }}</span>
                @if (usedFor(i); as u) { <span class="muted" data-testid="used-for">{{ u }}</span> }
                <kt-time [value]="i.createdAt" />
                @if (releasable(i)) {
                  <span class="end">
                    @if (acknowledgeable(i)) { <kt-ai-acknowledge [item]="i" (changed)="load()" /> }
                    <kt-ai-release [item]="i" (released)="load()" />
                  </span>
                }
              </li>
            }
          </ul>
          <p><a routerLink="/ai/submissions" [queryParams]="{ flagged: 'true' }">All flagged</a></p>
        } @else {
          <p class="muted" data-testid="flagged-empty">Nothing flagged.</p>
        }
      </kt-section>
    }
  `,
  styles: `
    p { margin: 0; }
    .muted { color: var(--color-text-muted); }
    .items { display: flex; flex-direction: column; gap: var(--space-2); margin: 0; padding: 0; list-style: none; }
    .items > li { display: flex; flex-wrap: wrap; align-items: center; gap: var(--space-2); padding: var(--space-2) var(--space-3); border: 1px solid var(--color-border); border-radius: var(--radius-m); overflow-wrap: anywhere; }
    .end { margin-left: auto; display: inline-flex; flex-wrap: wrap; gap: var(--space-2); }
  `,
})
export class AiOverview {
  private readonly api = inject(ApiClient);
  protected readonly data = signal<AdminAiOverview | null>(null);
  protected readonly error = signal<unknown>(null);
  protected readonly problemText = PROBLEM_TEXT;
  protected readonly status = ITEM_STATUS;
  protected readonly waitReason = WAIT_REASON;
  protected readonly kind = KIND_LABEL;
  protected readonly subject = itemSubject;
  protected readonly counts = itemCounts;
  protected readonly releasable = releasable;
  protected readonly acknowledgeable = acknowledgeable;
  protected readonly usedFor = usedFor;
  protected readonly detailLink = detailLink;
  protected readonly usd = usd;
  /** ai-usage-limits Decision 12: "$7.40 of $9.00 (82.2 %)" or "$1.40, no daily cap". */
  protected readonly todayText = computed(() => {
    const s = this.data()?.spend;
    if (!s) return '';
    return s.dailyCapUsd === null
      ? `${usd(s.todayUsd)}, no daily cap`
      : `${usd(s.todayUsd)} of ${usd(s.dailyCapUsd)}${s.dailyPercent != null ? ` (${s.dailyPercent.toFixed(1)} %)` : ''}`;
  });
  protected readonly monthText = computed(() => {
    const s = this.data()?.spend;
    if (!s) return '';
    return s.capUsd === null ? `${usd(s.monthUsd)}, no cap` : `${usd(s.monthUsd)} of ${usd(s.capUsd)} (${(s.percent ?? 0).toFixed(1)} %)`;
  });

  constructor() {
    void this.load();
    onAiActivity(() => this.load());
  }

  protected async load(): Promise<void> {
    try {
      this.data.set(await this.api.get<AdminAiOverview>('/api/v1/admin/ai/overview'));
      this.error.set(null);
    } catch (e) {
      this.error.set(e);
    }
  }
}
